package telegram

import (
	"context"
	"io"
	"net/http"
	"slices"
	"testing"
)

func TestMembershipUpdates(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bot"+testToken+"/getUpdates" {
			t.Errorf("unexpected operation %s", r.URL.Path)
		}
		io.WriteString(w, `{"ok":true,"result":[
			{"update_id":10,"message":{"message_id":15,"date":100,"chat":{"id":-91,"type":"supergroup"},"from":{"id":12},
				"new_chat_members":[{"id":50,"first_name":"新人","username":"example_user"},{"id":51,"is_bot":true}]}},
			{"update_id":11,"chat_member":{"chat":{"id":-91,"type":"supergroup"},"from":{"id":12},"date":100,
				"old_chat_member":{"status":"left","user":{"id":50}},
				"new_chat_member":{"status":"restricted","is_member":true,"user":{"id":50,"first_name":"新人","username":"example_user"}}}},
			{"update_id":12,"message":{"message_id":16,"date":101,"chat":{"id":-91,"type":"supergroup"},"from":{"id":50},
				"left_chat_member":{"id":50,"first_name":"新人","username":"example_user"}}}
		]}`)
	})
	updates, err := client.Updates(context.Background(), 10)
	if err != nil || len(updates) != 3 {
		t.Fatalf("updates: %+v, %v", updates, err)
	}
	want := User{ID: 50, FirstName: "新人", Username: "example_user"}
	if m := updates[0].Message; m == nil || m.From == nil || m.From.ID != 12 ||
		!slices.Equal(m.NewChatMembers, []User{want, {ID: 51, IsBot: true}}) {
		t.Fatalf("join: %+v", m)
	}
	event := updates[1].ChatMember
	if event == nil || event.Chat.ID != -91 || event.Date != 100 || event.From.ID != 12 {
		t.Fatalf("membership: %+v", event)
	}
	if user, joined, ok := event.Transition(); !ok || !joined || user != want {
		t.Fatalf("transition: %+v, joined=%t, ok=%t", user, joined, ok)
	}
	if m := updates[2].Message; m == nil || m.LeftChatMember == nil || *m.LeftChatMember != want {
		t.Fatalf("left: %+v", m)
	}
}

func TestMembershipTransition(t *testing.T) {
	newcomer := User{ID: 50, FirstName: "新人"}
	state := func(status string) Member { return Member{User: newcomer, Status: status} }
	member, restricted, absent := state("member"), state("restricted"), state("restricted")
	restricted.IsMember = true
	left, kicked := state("left"), state("kicked")
	admin, owner := state("administrator"), state("creator")
	other := User{ID: 12}
	bot := User{ID: 50, IsBot: true}
	for _, tc := range []struct {
		name      string
		old, next Member
		from      User
		want      string
	}{
		{"self join", left, member, newcomer, "join"},
		{"invited", left, member, other, "join"},
		{"return", kicked, member, newcomer, "join"},
		{"return under restriction", absent, restricted, newcomer, "join"},
		{"leave", member, left, newcomer, "leave"},
		{"leave under restriction", restricted, left, newcomer, "leave"},
		{"removed", member, left, other, ""},
		{"banned", member, kicked, newcomer, ""},
		{"restricted", member, restricted, newcomer, ""},
		{"restriction lifted", restricted, member, newcomer, ""},
		{"not entering", left, absent, newcomer, ""},
		{"admin joined", left, admin, newcomer, ""},
		{"owner left", owner, left, newcomer, ""},
		{"demotion", admin, member, other, ""},
		{"missing status", state(""), member, newcomer, ""},
		{"unknown status", state("unknown"), member, newcomer, ""},
		{"different subject", Member{Status: "left", User: other}, member, other, ""},
		{"missing id", Member{Status: "left"}, Member{Status: "member"}, other, ""},
		{"bot before", Member{Status: "left", User: bot}, member, other, ""},
		{"bot after", left, Member{Status: "member", User: bot}, other, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := ChatMemberUpdated{From: tc.from, OldChatMember: tc.old, NewChatMember: tc.next}
			user, joined, ok := u.Transition()
			if ok != (tc.want != "") || ok && (joined != (tc.want == "join") || user != newcomer) {
				t.Fatalf("got %+v joined=%t ok=%t, want %q", user, joined, ok, tc.want)
			}
		})
	}
}
