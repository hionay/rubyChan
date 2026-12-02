package history

import (
	"slices"
	"testing"

	"maunium.net/go/mautrix/id"
)

func TestGetBefore(t *testing.T) {
	const room = id.RoomID("!r")
	hs := NewHistoryStore(5)
	for _, e := range []id.EventID{"a", "b", "c", "d", "e", "f"} { // "a" is evicted by the limit
		hs.Add(room, HistoryMessage{EventID: e, Body: string(e)})
	}
	tests := []struct {
		at   id.EventID
		n    int
		want []string
	}{
		{"e", 2, []string{"c", "d"}},  // newer "f" (arrived before the async command ran) is excluded
		{"d", 10, []string{"b", "c"}}, // n larger than what's available
		{"b", 1, nil},                 // nothing before the oldest kept message
		{"a", 1, nil},                 // evicted anchor
		{"zz", 1, nil},                // unknown anchor
	}
	for _, tt := range tests {
		var got []string
		for _, m := range hs.GetBefore(room, tt.at, tt.n) {
			got = append(got, m.Body)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("GetBefore(%s, %d) = %v, want %v", tt.at, tt.n, got, tt.want)
		}
	}
}
