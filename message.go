package main

import (
	"context"
	"log"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"

	"github.com/hionay/rubyChan/command"
	"github.com/hionay/rubyChan/history"
)

const cmdPrefix = "!"

// roomQueueSize caps pending commands per room; a spammed room drops extras instead of piling up goroutines.
const roomQueueSize = 16

// roomQueues runs commands one at a time per room, in arrival order, with rooms running in parallel.
// A slow command then only delays its own room instead of the sync loop for every room.
type roomQueues struct {
	ctx context.Context // workers exit when it's canceled
	mu  sync.Mutex      // the decrypt-retry path can dispatch outside the sync goroutine
	qs  map[id.RoomID]chan func()
	wg  *sync.WaitGroup
}

// submit queues job for room and reports false if the room's queue is full.
func (r *roomQueues) submit(room id.RoomID, job func()) bool {
	r.mu.Lock()
	q, ok := r.qs[room]
	if !ok {
		q = make(chan func(), roomQueueSize)
		r.qs[room] = q
		r.wg.Go(func() {
			for {
				select {
				case <-r.ctx.Done():
					return
				case f := <-q:
					f()
				}
			}
		})
	}
	r.mu.Unlock()
	select {
	case q <- job:
		return true
	default:
		return false
	}
}

// Commands go through per-room queues (workers tracked by wg). Message handlers stay inline:
// typerace needs answers judged in arrival order.
func parseMessage(ctx context.Context, cli *mautrix.Client, store *history.HistoryStore, wg *sync.WaitGroup) func(context.Context, *event.Event) {
	st := time.Now()
	queues := &roomQueues{ctx: ctx, qs: make(map[id.RoomID]chan func()), wg: wg}
	return func(ctx context.Context, evt *event.Event) {
		raw := strings.TrimSpace(evt.Content.AsMessage().Body)
		nick := evt.Sender.Localpart()
		store.Add(evt.RoomID, history.HistoryMessage{
			EventID: evt.ID,
			Sender:  nick,
			Body:    raw,
		})

		// Ignore commands from the history
		ts := time.UnixMilli(evt.Timestamp)
		if ts.Before(st) || evt.Sender == cli.UserID {
			return
		}

		body, ok := strings.CutPrefix(raw, cmdPrefix)
		if !ok {
			for _, h := range command.MessageHandlers() {
				h.HandleMessage(ctx, cli, evt)
			}
			return
		}
		fields := strings.Fields(body)
		if len(fields) == 0 {
			return
		}

		name, args := fields[0], fields[1:]
		for _, cmd := range command.Registry {
			if name == cmd.Name() || slices.Contains(cmd.Aliases(), name) {
				ok := queues.submit(evt.RoomID, func() {
					// The syncer recovers handler panics; a worker goroutine must do it itself.
					defer func() {
						if r := recover(); r != nil {
							log.Printf("command %s panicked: %v\n%s", name, r, debug.Stack())
						}
					}()
					cmd.Execute(ctx, cli, evt, args)
				})
				if !ok {
					log.Printf("room %s command queue full, dropping !%s", evt.RoomID, name)
				}
				return
			}
		}
	}
}
