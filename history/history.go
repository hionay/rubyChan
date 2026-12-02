package history

import (
	"slices"
	"sync"

	"maunium.net/go/mautrix/id"
)

type HistoryMessage struct {
	EventID id.EventID
	Sender  string
	Body    string
}

type HistoryStore struct {
	mu    sync.Mutex
	data  map[id.RoomID][]HistoryMessage
	limit int
}

func NewHistoryStore(limit int) *HistoryStore {
	return &HistoryStore{
		data:  make(map[id.RoomID][]HistoryMessage),
		limit: limit,
	}
}

func (hs *HistoryStore) Add(roomID id.RoomID, msg HistoryMessage) {
	hs.mu.Lock()
	defer hs.mu.Unlock()

	hist := hs.data[roomID]
	hist = append(hist, msg)
	if len(hist) > hs.limit {
		hist = hist[len(hist)-hs.limit:]
	}
	hs.data[roomID] = hist
}

// GetBefore returns up to n messages that came right before eventID, oldest first.
// It returns nil if eventID is not in the room's history.
func (hs *HistoryStore) GetBefore(roomID id.RoomID, eventID id.EventID, n int) []HistoryMessage {
	hs.mu.Lock()
	defer hs.mu.Unlock()

	hist := hs.data[roomID]
	end := slices.IndexFunc(hist, func(m HistoryMessage) bool { return m.EventID == eventID })
	if end < 0 {
		return nil
	}
	return slices.Clone(hist[max(0, end-n):end])
}
