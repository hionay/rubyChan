package main

import (
	"context"
	"testing"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

func TestRoomNamesFromSync(t *testing.T) {
	const bot = id.UserID("@bot:x")
	rn := newRoomNames(&mautrix.Client{UserID: bot})
	ctx := context.Background()
	name := func(room id.RoomID, n string) {
		rn.onName(ctx, &event.Event{RoomID: room, Content: event.Content{Parsed: &event.RoomNameEventContent{Name: n}}})
	}
	member := func(room id.RoomID, who id.UserID, m event.Membership) {
		sk := who.String()
		rn.onMember(ctx, &event.Event{RoomID: room, StateKey: &sk, Content: event.Content{Parsed: &event.MemberEventContent{Membership: m}}})
	}

	name("!a", "ops")
	name("!b", "dev")
	if rid, ok := rn.find("ops"); !ok || rid != "!a" {
		t.Fatalf("find(ops) = %q, %v", rid, ok)
	}

	name("!a", "ops-renamed") // a rename must drop the old name
	if _, ok := rn.find("ops"); ok {
		t.Error("old name still resolves after rename")
	}
	if rid, _ := rn.find("ops-renamed"); rid != "!a" {
		t.Errorf("find(ops-renamed) = %q", rid)
	}

	member("!b", "@someone:x", event.MembershipLeave) // someone else leaving changes nothing
	if _, ok := rn.find("dev"); !ok {
		t.Error("room forgotten when another user left")
	}
	member("!b", bot, event.MembershipLeave)
	if _, ok := rn.find("dev"); ok {
		t.Error("room still cached after the bot left")
	}
}
