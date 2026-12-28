package bot

import (
	"context"
	"slices"
	"strings"
	"testing"

	"adguardbot/internal/guard"
	"adguardbot/internal/telegram"
)

func directAd(t *testing.T, mode, policy string) (*Bot, *reviewAPI, *telegram.Message) {
	t.Helper()
	b, api, m := newReviewer(t, mode, policy)
	m.From.IsBot = true
	m.From.Username = "lookupbot"
	api.target = telegram.Member{User: *m.From, Status: "member"}
	m.Text = "刷单返利 @private_seller"
	return b, api, m
}

func TestDirectBotIdentity(t *testing.T) {
	for _, test := range []string{"plain", "allowed", "same name", "self", "admin", "no rights", "mismatch", "command", "forward", "channel", "edit"} {
		t.Run(test, func(t *testing.T) {
			b, f, m := directAd(t, "ban", "hold")
			b.cfg.ScanBio = true
			b.cfg.BotAllowlist = map[int64]bool{33: true}
			switch test {
			case "allowed":
				m.From.ID = 33
			case "same name":
				m.From.FirstName = "受信机器人"
			case "self":
				m.From.ID = b.self.ID
			case "admin":
				f.target.Status = "administrator"
			case "no rights":
				f.noDelete = true
			case "mismatch":
				f.target.User.IsBot = false
			case "command":
				m.Text = "/adstatus"
			case "forward":
				m.ForwardOrigin = &telegram.Origin{SenderUser: &telegram.User{ID: 33, IsBot: true}}
			case "channel":
				m.From.ID = 33
				m.SenderChat = &telegram.Chat{ID: -42, Type: "channel"}
			case "edit":
				original := *m
				original.Text = "查询完成"
				if err := b.handle(context.Background(), &original, false); err != nil {
					t.Fatal(err)
				}
				m.EditDate = m.Date
			}
			err := b.handle(context.Background(), m, m.EditDate != 0)
			if (err != nil) != (test == "mismatch" || test == "no rights") {
				t.Fatal(err)
			}
			if test == "allowed" || test == "self" {
				if _, ok := b.engines[-100].Lookup(m.MessageID); ok || f.chats != 0 {
					t.Fatal("bypassed source reached detection")
				}
			}
			switch test {
			case "plain", "same name", "forward", "channel", "edit":
				if !slices.Equal(f.actions, []string{"delete"}) {
					t.Fatal(f.actions)
				}
			default:
				if len(f.actions) > 0 || f.card != 100 {
					t.Fatal(f.actions, f.text)
				}
			}
			if len(b.violations[-100]) != 0 || len(f.notices) > 0 {
				t.Fatal("bot hit member penalty")
			}
		})
	}
}

func TestDirectBotReview(t *testing.T) {
	for _, policy := range []string{"hold", "buttons"} {
		for _, action := range []string{reviewAllow, reviewSpam, "identity changed", "admin command"} {
			t.Run(policy+"/"+action, func(t *testing.T) {
				ctx := context.Background()
				b, f, m := directAd(t, "ban", policy)
				m.Text = "折扣，欢迎咨询 @seller"
				if err := b.handle(ctx, m, false); err != nil {
					t.Fatal(err)
				}
				if f.card != 101 || len(f.buttons) != 1 || len(f.actions) != 0 || b.reviews[-100][37].Until != 0 {
					t.Fatal(f)
				}
				if action == "identity changed" {
					f.target.User.IsBot = false
					if err := b.process(ctx, f.click(reviewSpam), nil); err == nil || len(f.actions) > 0 {
						t.Fatal(err, f)
					}
					return
				}
				if action == "admin command" {
					cmd := example(82)
					cmd.From.ID, cmd.Text = 1, "/adspam 37"
					if err := b.handle(ctx, cmd, false); err != nil || len(f.actions) != 1 || !strings.Contains(f.actions[0], "已标记广告") {
						t.Fatal(err, f)
					}
				} else if err := b.process(ctx, f.click(action), nil); err != nil {
					t.Fatal(err)
				}
				if (f.deleted == 37) != (action == reviewSpam) || len(f.notices) != 0 || len(b.violations[-100]) != 0 || len(b.reviews[-100]) != 0 {
					t.Fatal(f)
				}
				m.MessageID++
				if err := b.handle(ctx, m, false); err != nil {
					t.Fatal(err)
				}
				d, ok := b.engines[-100].Lookup(m.MessageID)
				if !ok || d.BotID != 5 || d.CanEscalate || (d.Action == guard.Delete) != (action != reviewAllow) || len(f.notices) > 0 {
					t.Fatal(d, f)
				}
			})
		}
	}
}

func TestDirectBotDebug(t *testing.T) {
	ctx := context.Background()
	b, f, m := directAd(t, "debug", "hold")
	for i := range int64(4) {
		m.MessageID = 37 + i
		if i == 0 {
			m.ReplyToMessage = &telegram.Message{From: &b.self}
		} else {
			m.ReplyToMessage = nil
		}
		if err := b.handle(ctx, m, false); err != nil {
			t.Fatal(err)
		}
		d, ok := b.engines[-100].Lookup(m.MessageID)
		if !ok || d.Action != guard.Delete || d.CanEscalate {
			t.Fatal(d)
		}
	}
	if len(f.actions) != 0 || f.card != 101 || f.original != 38 || strings.Contains(f.text, "警告") || !strings.Contains(f.text, "机器人 ID：5") {
		t.Fatal(f)
	}
}
