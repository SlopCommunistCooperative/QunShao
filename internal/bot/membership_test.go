package bot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"adguardbot/internal/telegram"
)

type joinAPI struct {
	*reviewAPI
	deletions, lookups []int64
	reviewChats        []int64
	status             map[int64]string
}

func (f *joinAPI) SendReview(_ context.Context, chat, original, thread int64, text string, buttons [][]telegram.InlineButton) (int64, error) {
	f.reviewChats = append(f.reviewChats, chat)
	f.card++
	f.original, f.thread, f.text, f.buttons = original, thread, text, buttons
	return f.card, nil
}

func (f *joinAPI) Delete(ctx context.Context, chat, id int64) error {
	f.deletions = append(f.deletions, id)
	return f.reviewAPI.Delete(ctx, chat, id)
}

func (f *joinAPI) Member(ctx context.Context, chat, id int64) (telegram.Member, error) {
	f.lookups = append(f.lookups, id)
	m, err := f.reviewAPI.Member(ctx, chat, id)
	if status := f.status[id]; status != "" {
		m.Status = status
	}
	return m, err
}

func joinBot(t *testing.T, mode string) (*Bot, *joinAPI) {
	t.Helper()
	b, f, _ := newReviewer(t, mode, "hold")
	api := &joinAPI{reviewAPI: f, status: map[int64]string{}}
	b.api = api
	return b, api
}

func newcomer(id int64, name string) telegram.User { return telegram.User{ID: id, FirstName: name} }

func arrivalMessage(id, at int64, users ...telegram.User) *telegram.Message {
	return &telegram.Message{MessageID: id, Date: at, Chat: telegram.Chat{ID: -100, Type: "supergroup"}, From: &telegram.User{ID: 70}, NewChatMembers: users}
}

func departureMessage(id, at int64, user telegram.User) *telegram.Message {
	m := arrivalMessage(id, at)
	m.From, m.LeftChatMember = &user, &user
	return m
}

func handleMembership(t *testing.T, b *Bot, m *telegram.Message) {
	t.Helper()
	if err := b.process(context.Background(), telegram.Update{Message: m}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestMembershipTargetsActualNewcomer(t *testing.T) {
	for _, mode := range []string{"observe", "debug", "delete", "mute", "ban"} {
		t.Run(mode, func(t *testing.T) {
			b, f := joinBot(t, mode)
			at := time.Now().Unix()
			member := newcomer(99, "日赚千元 私聊 @private_seller")
			m := arrivalMessage(50, at, member)
			handleMembership(t, b, m)
			handleMembership(t, b, m)
			if slices.Contains(f.lookups, 70) || len(f.notices) > 0 || len(b.violations[-100]) > 0 || len(b.reviews[-100]) > 0 {
				t.Fatal(f.lookups, f.notices)
			}
			if _, _, found := b.engines[-100].Subject(50); found {
				t.Fatal("service message treated as user post")
			}
			if mode == "debug" {
				if f.card != 101 || f.original != 50 || len(f.buttons) != 0 || !strings.Contains(f.text, "模拟清理") || strings.Contains(f.text, "private_seller") {
					t.Fatal(f)
				}
			}
			if mode == "observe" || mode == "debug" {
				if len(f.actions) != 0 || len(f.lookups) != 0 {
					t.Fatal(f)
				}
				if files, err := os.ReadDir(filepath.Dir(b.cfg.LabelsPath)); err != nil || len(files) != 0 {
					t.Fatal(err, files)
				}
			} else if !slices.Equal(f.deletions, []int64{50}) || !slices.Equal(f.actions, []string{"delete"}) || !slices.Contains(f.lookups, 99) {
				t.Fatal(f)
			}
		})
	}
}

func TestMembershipGuards(t *testing.T) {
	for _, tc := range []string{"inviter ad", "bot", "self", "old", "foreign group", "edited", "admin", "no delete", "group owner", "kicked", "mixed", "malformed", "no permissions", "bio only"} {
		t.Run(tc, func(t *testing.T) {
			b, f := joinBot(t, "ban")
			m := arrivalMessage(56, time.Now().Unix(), newcomer(42, "刷单返利 @test_user"))
			switch tc {
			case "inviter ad":
				m.From.FirstName = m.NewChatMembers[0].FirstName
				m.NewChatMembers[0].FirstName = "小林"
			case "bot":
				m.NewChatMembers[0].IsBot = true
			case "self":
				m.NewChatMembers[0].ID = b.self.ID
			case "old":
				m.Date -= 150
			case "foreign group":
				m.Chat.ID = -300
			case "edited":
				m.EditDate = m.Date
			case "admin":
				f.status[42] = "administrator"
			case "group owner":
				f.status[42] = "creator"
			case "kicked":
				f.status[42] = "kicked"
			case "mixed":
				m.NewChatMembers = append(m.NewChatMembers, newcomer(43, "小王"))
			case "malformed":
				m.LeftChatMember = m.From
			case "no permissions":
				f.lookupFails = true
			case "no delete":
				f.noDelete = true
			case "bio only":
				b.cfg.ScanBio = true
				f.bio = m.NewChatMembers[0].FirstName
				m.NewChatMembers[0].FirstName = "小林"
			}
			err := b.handle(context.Background(), m, m.EditDate != 0)
			if (err != nil) != f.lookupFails || len(f.actions) > 0 || len(f.deletions) > 0 || len(f.notices) != 0 {
				t.Fatal(tc, err, f)
			}
			if (tc == "mixed" || tc == "bio only") && f.card != 101 {
				t.Fatal(f)
			}
		})
	}
}

func TestMembershipQuickExit(t *testing.T) {
	for _, tc := range []struct {
		name string
		age  int64
		want []int64
	}{
		{"quick", 0, []int64{11, 12}}, {"boundary", 30, []int64{11, 12}}, {"late", 31, nil}, {"kicked", 5, nil}, {"elsewhere", 2, nil}, {"earlier", -1, nil}, {"normal", 4, nil}, {"already cleaned", 3, []int64{11, 12}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, f := joinBot(t, "ban")
			at := time.Now().Unix() - 40
			u := newcomer(55, "兼职日结")
			if tc.name == "normal" {
				u.FirstName = "普通用户"
			}
			if tc.name == "already cleaned" {
				u.FirstName = "刷单返利 @seller"
			}
			handleMembership(t, b, arrivalMessage(11, at, u))
			left := departureMessage(12, at+tc.age, u)
			if tc.name == "kicked" {
				left.From = &telegram.User{ID: 1}
			}
			if tc.name == "elsewhere" {
				left.Chat.ID = -200
			}
			f.status[u.ID] = "left"
			handleMembership(t, b, left)
			handleMembership(t, b, left)
			if !slices.Equal(f.deletions, tc.want) || len(f.notices) != 0 || len(f.actions) != len(tc.want) {
				t.Fatal(tc.name, f)
			}
		})
	}
}

func TestMembershipBatchEvidence(t *testing.T) {
	at := time.Now().Unix() - 70
	for _, tc := range []string{"same template", "same target", "combined", "rejoin", "different groups", "too old", "ordinary", "bio only"} {
		t.Run(tc, func(t *testing.T) {
			b, f := joinBot(t, "ban")
			members := []telegram.User{newcomer(8, "兼职日结A1"), newcomer(9, "兼职日结B2"), newcomer(10, "兼职日结C3")}
			if tc == "same target" {
				members = []telegram.User{newcomer(8, "折扣 @seller"), newcomer(9, "资源群 t.me/seller"), newcomer(10, "贷款 @Seller")}
			}
			if tc == "ordinary" || tc == "bio only" {
				for i := range members {
					members[i].FirstName = "北大学生"
				}
				if tc == "bio only" {
					b.cfg.ScanBio = true
					f.bio = "刷单返利 @seller"
				}
			}
			if tc == "combined" {
				handleMembership(t, b, arrivalMessage(12, at, members...))
				if !slices.Equal(f.deletions, []int64{12}) {
					t.Fatal(f)
				}
				return
			}
			for i, u := range members {
				if tc == "rejoin" {
					u.ID = 8
				}
				m := arrivalMessage(12+int64(i), at+int64(i), u)
				if tc == "different groups" && i == 2 {
					m.Chat.ID = -200
				}
				if tc == "too old" && i == 2 {
					m.Date = at + 61
				}
				handleMembership(t, b, m)
				if i < 2 && len(f.actions) != 0 {
					t.Fatal("premature deletion", f)
				}
			}
			if tc == "different groups" && !slices.Equal(f.reviewChats, []int64{-100, -200}) {
				t.Fatal(f.reviewChats)
			}
			if tc == "same template" || tc == "same target" {
				if !slices.Equal(f.deletions, []int64{12, 13, 14}) || len(f.actions) != 3 {
					t.Fatal(f)
				}
			} else if len(f.actions) != 0 {
				t.Fatal(f)
			}
		})
	}
}

func TestMembershipDebugBatch(t *testing.T) {
	at := time.Now().Unix() - 10
	b, f := joinBot(t, "debug")
	b.cfg.ScanBio = true
	for i := range int64(12) {
		handleMembership(t, b, arrivalMessage(10+i, at, newcomer(100+i, "普通用户")))
	}
	if f.card != 101 || !strings.Contains(f.text, "多账号批量入群") || !strings.Contains(f.text, "不认定为广告") || f.chats != 4 {
		t.Fatal(f)
	}
	for i := range int64(4) {
		handleMembership(t, b, departureMessage(40+i, at+4, newcomer(100+i, "普通用户")))
	}
	if !strings.Contains(f.text, "多个账号入群秒退") || len(f.actions) > 0 || len(f.buttons) > 0 {
		t.Fatal(f)
	}
	b.joins[-100].expire(at + 121)
	if len(b.joins[-100].people) != 0 {
		t.Fatal("stale membership history")
	}
}

func transition(u telegram.User, at int64, in bool) telegram.Update {
	member := telegram.Member{User: u, Status: "member"}
	left := telegram.Member{User: u, Status: "left"}
	if in {
		member, left = left, member
	}
	return telegram.Update{ChatMember: &telegram.ChatMemberUpdated{Chat: telegram.Chat{ID: -100, Type: "supergroup"}, From: u, Date: at, OldChatMember: member, NewChatMember: left}}
}

func TestMembershipDuplicateSources(t *testing.T) {
	for _, mode := range []string{"debug", "ban"} {
		b, f := joinBot(t, mode)
		at := time.Now().Unix() - 10
		u := newcomer(77, "兼职日结")
		for _, up := range []telegram.Update{transition(u, at, true), {Message: arrivalMessage(25, at, u)}, transition(u, at+3, false), {Message: departureMessage(27, at+3, u)}} {
			if err := b.process(context.Background(), up, nil); err != nil {
				t.Fatal(err)
			}
		}
		if mode == "debug" {
			if len(f.actions) != 2 || f.card != 100 || !strings.Contains(f.actions[1], "入群秒退") {
				t.Fatal(f.actions, f.card)
			}
		} else if !slices.Equal(f.deletions, []int64{25, 27}) {
			t.Fatal(f)
		}
	}
}

func TestMembershipDeletionFailure(t *testing.T) {
	b, f := joinBot(t, "mute")
	f.deleteFails = true
	u := newcomer(77, "日赚千元 私聊 @seller")
	if err := b.handle(context.Background(), arrivalMessage(51, time.Now().Unix(), u), false); err == nil || errors.Is(err, context.Canceled) || len(f.notices) != 0 || len(b.violations[-100]) != 0 {
		t.Fatal(err, f)
	}
}
