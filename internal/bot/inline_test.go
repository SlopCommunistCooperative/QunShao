package bot

import (
	"context"
	"strings"
	"testing"

	"adguardbot/internal/guard"
	"adguardbot/internal/telegram"
)

func TestInlineBotAllowlist(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   guard.Action
	}{
		{"trusted", guard.Allow}, {"by name only", guard.Review}, {"false identity", guard.Review},
		{"user body", guard.Delete}, {"entity", guard.Delete}, {"caption", guard.Delete},
		{"other bot", guard.Review}, {"direct via trusted", guard.Review}, {"forward", guard.Review},
		{"keyboard only", guard.Review}, {"self as inline", guard.Review},
	} {
		t.Run(tc.source, func(t *testing.T) {
			b, f, m := newReviewer(t, "debug", "hold")
			b.cfg.BotAllowlist = map[int64]bool{555: true}
			m.ViaBot = &telegram.User{ID: 555, IsBot: true, Username: "examplebot"}
			m.Text = "查询成功"
			m.ReplyMarkup = &telegram.Markup{InlineKeyboard: [][]telegram.Button{{{Text: "查看详情", URL: "https://t.me/+PrivateInvite"}}}}
			switch tc.source {
			case "by name only":
				m.ViaBot.ID = 556
			case "false identity":
				m.ViaBot.IsBot = false
			case "user body":
				m.Text = "刷单返利 @seller"
			case "caption":
				m.Text = ""
				m.Caption = "刷单返利 @seller"
			case "entity":
				m.Text = "刷单返利"
				m.Entities = []telegram.Entity{{Type: "text_link", URL: "https://t.me/another_group"}}
			case "other bot":
				m.ViaBot = nil
			case "direct via trusted":
				m.From.IsBot = true
			case "forward":
				m.ForwardOrigin = &telegram.Origin{SenderUser: m.ViaBot}
				m.ViaBot = nil
			case "keyboard only":
				m.Text = ""
				m.ViaBot = nil
			case "self as inline":
				m.ViaBot.ID = b.self.ID
			}
			if err := b.handle(context.Background(), m, false); err != nil {
				t.Fatal(err)
			}
			d, ok := b.engines[-100].Lookup(m.MessageID)
			if !ok || d.Action != tc.want || len(f.actions) != 0 || strings.Contains(f.text, "PrivateInvite") {
				t.Fatal(d, f)
			}
			if tc.source == "direct via trusted" && d.BotID != m.From.ID {
				t.Fatal(d)
			}
		})
	}
}

func TestInlineBotEditedKeyboard(t *testing.T) {
	b, f, m := newReviewer(t, "debug", "hold")
	m.Text = "已准备好"
	m.ViaBot = &telegram.User{ID: 555, IsBot: true}
	m.ReplyMarkup = &telegram.Markup{InlineKeyboard: [][]telegram.Button{{{Text: "下载文件", URL: "https://example.org/doc"}}}}
	if err := b.handle(context.Background(), m, false); err != nil || f.card != 100 {
		t.Fatal(err, f)
	}
	m.EditDate = m.Date
	m.ReplyMarkup.InlineKeyboard[0][0] = telegram.Button{Text: "下载文件", WebApp: &telegram.Link{URL: "https://t.me/+PrivateInvite"}}
	if err := b.handle(context.Background(), m, true); err != nil || f.card != 101 || !strings.Contains(f.text, "群邀请") || !strings.Contains(f.text, "机器人 ID：555") {
		t.Fatal(err, f.text)
	}
}
