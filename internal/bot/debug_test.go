package bot

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"adguardbot/internal/guard"
	"adguardbot/internal/telegram"
)

func TestDebugMode(t *testing.T) {
	cfg, err := ParseSettings(func(k string) string {
		return map[string]string{"CHAT_IDS": "-100", "MODE": "debug"}[k]
	})
	if err != nil || cfg.Mode != "debug" {
		t.Fatal(cfg, err)
	}
	ctx := context.Background()
	b, f, m := newReviewer(t, cfg.Mode, "hold")
	var logs bytes.Buffer
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	m.From.FirstName = "PrivateName"
	m.Entities = []telegram.Entity{{Type: "text_link", URL: "https://private.example.test/"}}
	for i, text := range []string{"早上好", "折扣，欢迎咨询 @private_seller", "刷单返利 @private_seller"} {
		m.MessageID, m.Text = int64(37+i), text
		if i > 0 {
			m.Entities = nil
		}
		if err := b.handle(ctx, m, false); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.actions) != 0 || len(f.notices) != 0 || f.card != 102 || len(b.reviews[-100]) != 0 {
		t.Fatal(f)
	}
	for _, want := range []string{`"action":"allow"`, `"action":"review"`, `"action":"delete"`, `"review_confidence":"high"`, `"model_enabled":false`, `"can_escalate":true`, `"links":1`} {
		if !strings.Contains(logs.String(), want) {
			t.Fatalf("missing %s in %s", want, logs.String())
		}
	}
	for _, private := range []string{"早上好", "PrivateName", "private.example", "private_seller", "刷单返利"} {
		if strings.Contains(logs.String(), private) || strings.Contains(f.text, private) {
			t.Fatalf("private data in logs: %s", logs.String())
		}
	}
}

func TestDebugReadOnly(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "debug", "hold")
	m.Text = "今天好热"
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	if f.card != 100 || len(f.actions) != 0 {
		t.Fatal("allowed messages must stay silent", f)
	}
	for i, tc := range []struct{ command, want string }{
		{"/adstatus", "debug"}, {"/adwhy 37", "allow"}, {"/adspam 37", "只读"}, {"/adham 37", "只读"},
	} {
		cmd := example(int64(40 + i))
		cmd.From.ID, cmd.Text = 1, tc.command
		if err := b.handle(ctx, cmd, false); err != nil || len(f.actions) != i+1 || !strings.Contains(f.actions[i], tc.want) {
			t.Fatal(tc, err, f.actions)
		}
	}
	b.violations[-100][42] = violation{Actor: 5, Card: f.card, Action: "warn"}
	u := f.click(appealOpen)
	u.CallbackQuery.From.ID = 5
	if err := b.process(ctx, u, nil); err != nil || b.violations[-100][42].Appeal != "" {
		t.Fatal(err, b.violations)
	}
	if entries, err := os.ReadDir(filepath.Dir(b.cfg.LabelsPath)); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	if d, ok := b.engines[-100].Lookup(37); !ok || d.Action != guard.Allow || len(d.Reasons) != 0 {
		t.Fatal(d)
	}
}

func TestDebugExplainsReview(t *testing.T) {
	for _, tc := range []struct {
		text, want string
	}{
		{"兼职日结", "仅发复核卡"},
		{"折扣 @seller", "5 分钟"},
		{"折扣，欢迎咨询 @seller", "30 分钟"},
	} {
		b, f, m := newReviewer(t, "debug", "hold")
		m.Text = tc.text
		if err := b.handle(context.Background(), m, false); err != nil {
			t.Fatal(err)
		}
		cmd := example(38)
		cmd.From.ID, cmd.Text, cmd.ReplyToMessage = 1, "/adwhy", m
		if err := b.handle(context.Background(), cmd, false); err != nil || len(f.actions) != 1 {
			t.Fatal(err, f.actions)
		}
		if f.original != m.MessageID || f.thread != m.MessageThreadID || len(f.buttons) != 0 || f.text != f.actions[0] {
			t.Fatal(f)
		}
		for _, want := range []string{tc.want, "未启用", "未执行处置"} {
			if !strings.Contains(f.actions[0], want) {
				t.Fatal(f.actions)
			}
		}
	}
}

func TestDebugModelScope(t *testing.T) {
	b, f, m := newReviewer(t, "debug", "hold")
	b.cfg.Chats[-100] = true
	b.engines[-100] = guard.New(func(string) float64 { return .9123 }, nil)
	m.Text = "兼职日结"
	if err := b.handle(context.Background(), m, false); err != nil {
		t.Fatal(err)
	}
	cmd := example(38)
	cmd.From.ID, cmd.Text = 1, "/adwhy 37"
	if err := b.handle(context.Background(), cmd, false); err != nil || len(f.actions) != 1 ||
		!strings.Contains(f.actions[0], "0.912") || !strings.Contains(f.actions[0], "广告置信度：中") {
		t.Fatal(err, f.actions)
	}
}

func TestDebugSimulatesPenalties(t *testing.T) {
	b, f, m := newReviewer(t, "debug", "off")
	ctx := context.Background()
	m.Text = "刷单返利 @seller"
	for i, want := range []string{"警告", "禁言 30 分钟", "封禁"} {
		m.MessageID = int64(37 + i)
		if err := b.handle(ctx, m, false); err != nil {
			t.Fatal(err)
		}
		if f.original != m.MessageID || f.thread != 9 || len(f.buttons) != 0 ||
			!strings.Contains(f.text, want) || !strings.Contains(f.text, "未执行处置") {
			t.Fatal(want, f)
		}
	}
	if len(f.actions) != 0 || len(f.notices) != 0 || len(b.violations[-100]) != 0 || len(b.reviews[-100]) != 0 {
		t.Fatal(f, b.violations, b.reviews)
	}
	if entries, err := os.ReadDir(filepath.Dir(b.cfg.LabelsPath)); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestDebugReviewOff(t *testing.T) {
	b, f, m := newReviewer(t, "debug", "off")
	if err := b.handle(context.Background(), m, false); err != nil || f.card != 100 || len(f.actions) != 0 {
		t.Fatal(err, f)
	}
}

func TestDebugChannelOnlyReviews(t *testing.T) {
	b, f, m := newReviewer(t, "debug", "hold")
	m.SenderChat = &telegram.Chat{ID: -31, Type: "channel"}
	if err := b.handle(context.Background(), m, false); err != nil || !strings.Contains(f.text, "仅发复核卡") {
		t.Fatal(err, f.text)
	}
}

func TestDebugRepeatedLabel(t *testing.T) {
	b, f, m := newReviewer(t, "debug", "hold")
	ev := b.event(context.Background(), m, m.Date, false)
	if err := b.engines[-100].CorrectSignature(guard.Signature(ev), true); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"警告", "禁言 30 分钟", "封禁"} {
		m.MessageID = int64(37 + i)
		if err := b.handle(context.Background(), m, false); err != nil || !strings.Contains(f.text, want) {
			t.Fatal(err, f.text)
		}
	}
}
