package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

type WebhookRequest struct {
	Room    string `json:"room"`
	Message string `json:"message"`
}

func newWebhookServer(cli *mautrix.Client, names *roomNames, addr string) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/webhook", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req WebhookRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request: invalid JSON", http.StatusBadRequest)
			return
		}
		ctx := r.Context()
		roomID, err := names.lookup(ctx, req.Room)
		if err != nil {
			http.Error(w, fmt.Sprintf("room not found: %v", err), http.StatusNotFound)
			return
		}
		if _, err := cli.SendText(ctx, roomID, req.Message); err != nil {
			http.Error(w, fmt.Sprintf("send failed: %v", err), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}
}

// roomNames caches room name -> room ID for webhook lookups. Sync events keep it fresh; a miss
// rescans the joined rooms, because a restart resumes sync without resending room names.
type roomNames struct {
	cli    *mautrix.Client
	mu     sync.Mutex
	byRoom map[id.RoomID]string
}

func newRoomNames(cli *mautrix.Client) *roomNames {
	return &roomNames{cli: cli, byRoom: make(map[id.RoomID]string)}
}

// onName handles m.room.name events.
func (rn *roomNames) onName(_ context.Context, evt *event.Event) {
	rn.mu.Lock()
	rn.byRoom[evt.RoomID] = evt.Content.AsRoomName().Name
	rn.mu.Unlock()
}

// onMember forgets rooms the bot left or was removed from.
func (rn *roomNames) onMember(_ context.Context, evt *event.Event) {
	if evt.GetStateKey() != rn.cli.UserID.String() {
		return
	}
	if m := evt.Content.AsMember().Membership; m == event.MembershipLeave || m == event.MembershipBan {
		rn.mu.Lock()
		delete(rn.byRoom, evt.RoomID)
		rn.mu.Unlock()
	}
}

func (rn *roomNames) find(name string) (id.RoomID, bool) {
	rn.mu.Lock()
	defer rn.mu.Unlock()
	for rid, n := range rn.byRoom {
		if n == name {
			return rid, true
		}
	}
	return "", false
}

func (rn *roomNames) lookup(ctx context.Context, name string) (id.RoomID, error) {
	if rid, ok := rn.find(name); ok {
		return rid, nil
	}
	jr, err := rn.cli.JoinedRooms(ctx)
	if err != nil {
		return "", err
	}
	fresh := make(map[id.RoomID]string, len(jr.JoinedRooms))
	for _, rid := range jr.JoinedRooms {
		var ev event.RoomNameEventContent
		if err := rn.cli.StateEvent(ctx, rid, event.StateRoomName, "", &ev); err == nil {
			fresh[rid] = ev.Name
		}
	}
	rn.mu.Lock()
	rn.byRoom = fresh
	rn.mu.Unlock()
	if rid, ok := rn.find(name); ok {
		return rid, nil
	}
	return "", fmt.Errorf("no joined room with name '%s'", name)
}
