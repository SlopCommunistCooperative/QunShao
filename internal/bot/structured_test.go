package bot

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"adguardbot/internal/guard"
	"adguardbot/internal/model"
	"adguardbot/internal/telegram"
)

func TestDebugStructuredMessages(t *testing.T) {
	ml, err := model.Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"github", "x"} {
		t.Run(source, func(t *testing.T) {
			b, api, msg := newReviewer(t, "debug", "hold")
			b.cfg.Chats[msg.Chat.ID] = true
			engine := guard.New(ml.Score, nil)
			b.engines[msg.Chat.ID] = engine
			if source == "github" {
				msg.From.IsBot = true
				msg.From.Username = "updates_bot"
				const root = "https://github.com/example/notes-app/"
				msg.Text = "🔨 13 new commits to notes-app:main:"
				msg.Entities = []telegram.Entity{{Type: "text_link", URL: root + "compare/abc0001...abc000d"}}
				for i := 1; i <= 13; i++ {
					id := fmt.Sprintf("abc%04x", i)
					msg.Text += "\n\n" + id + ": fix(ui): update settings panel by dev"
					msg.Entities = append(msg.Entities, telegram.Entity{Type: "text_link", URL: root + "commit/" + id + strings.Repeat("0", 33)})
				}
				msg.Entities = append(msg.Entities, telegram.Entity{Type: "text_link", URL: root + "issues/42"})
			} else {
				msg.Text = "https://x.com/news_demo/status/1900000000000000012"
				msg.Entities = []telegram.Entity{{Type: "url", Length: len(msg.Text)}}
			}
			if err := b.handle(context.Background(), msg, false); err != nil {
				t.Fatal(err)
			}
			if d, ok := engine.Lookup(msg.MessageID); !ok || d.Action != guard.Allow || api.card != 100 {
				t.Fatalf("ordinary notification: %+v, card=%d", d, api.card)
			}
			msg.EditDate = msg.Date
			msg.Entities[0] = telegram.Entity{Type: "text_link", URL: "https://t.me/+PrivateFixture"}
			if err := b.handle(context.Background(), msg, true); err != nil {
				t.Fatal(err)
			}
			d, ok := engine.Lookup(msg.MessageID)
			if !ok || d.Action != guard.Review || d.Confidence != guard.ReviewLow || !strings.Contains(api.text, "链接目标") || strings.Contains(api.text, "PrivateFixture") || len(api.actions) != 0 {
				t.Fatalf("changed destination: %+v, response=%q", d, api.text)
			}
		})
	}
}
