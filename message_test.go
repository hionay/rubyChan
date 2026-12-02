package main

import (
	"context"
	"slices"
	"sync"
	"testing"

	"maunium.net/go/mautrix/id"
)

func TestRoomQueues(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	r := &roomQueues{ctx: ctx, qs: make(map[id.RoomID]chan func()), wg: &wg}

	// Block room A's worker so its queue fills up behind it.
	release, started := make(chan struct{}), make(chan struct{})
	r.submit("!a", func() { close(started); <-release })
	<-started // the blocker has left the queue, so all roomQueueSize slots are free

	var got []int // only room A's single worker writes it
	last := make(chan struct{})
	for i := range roomQueueSize {
		ok := r.submit("!a", func() {
			got = append(got, i)
			if i == roomQueueSize-1 {
				close(last)
			}
		})
		if !ok {
			t.Fatalf("job %d rejected before the queue was full", i)
		}
	}
	if r.submit("!a", func() {}) {
		t.Fatal("full queue accepted a job")
	}

	// Room B runs while room A is blocked; this deadlocks if rooms share a worker.
	bDone := make(chan struct{})
	r.submit("!b", func() { close(bDone) })
	<-bDone

	close(release)
	<-last
	if !slices.IsSorted(got) || len(got) != roomQueueSize {
		t.Fatalf("room A ran %v, want 0..%d in order", got, roomQueueSize-1)
	}

	cancel()
	wg.Wait() // workers exit on cancel
}
