package bot

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"adguardbot/internal/guard"
	"adguardbot/internal/telegram"
)

func TestReviewDays(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  int
	}{{"", 30}, {"1", 1}, {"7", 7}, {"365", 365}, {"0", 0}, {"-1", 0}, {"366", 0}, {"7h", 0}} {
		cfg, err := ParseSettings(func(k string) string { return map[string]string{"CHAT_IDS": "-100", "REVIEW_MUTE_DAYS": tc.value}[k] })
		if (err != nil) != (tc.want == 0) || (err == nil && (cfg.ReviewDays != tc.want || cfg.ReviewMode != "hold")) {
			t.Fatal(tc, cfg, err)
		}
	}
}

func TestReviewDurableHold(t *testing.T) {
	for _, mode := range []string{"hold", "buttons"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			b, f, m := newReviewer(t, "mute", mode)
			want := int64(30 * 60)
			if mode == "buttons" {
				want = 7 * 86400
				b.cfg.ReviewDays = 7
			}
			if err := b.handle(ctx, m, false); err != nil {
				t.Fatal(err)
			}
			if mode == "buttons" {
				if len(f.actions) != 0 || f.buttons[1][0].Text != "禁言 7 天" {
					t.Fatal(f)
				}
				if err := b.process(ctx, f.click(reviewMute), nil); err != nil {
					t.Fatal(err)
				}
			}
			until := f.target.UntilDate
			if left := until - time.Now().Unix(); left < want-5 || left > want {
				t.Fatal(left)
			}
			if !strings.Contains(f.text, time.Unix(until, 0).UTC().Format("2006-01-02")) {
				t.Fatal(f.text)
			}
			data, err := os.ReadFile(b.holdPath(-100))
			if err != nil || strings.Contains(string(data), m.Text) || !strings.Contains(string(data), "Signature") {
				t.Fatal(err, string(data))
			}
			info, err := os.Stat(b.holdPath(-100))
			if err != nil || info.Mode().Perm()&0077 != 0 {
				t.Fatal(info, err)
			}
			b.expireReviews(ctx, until-1)
			if b.reviews[-100][37] == nil {
				t.Fatal("card expired before restriction")
			}

			restarted, err := New(f, b.cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			click := f.click(reviewAllow)
			if mode == "buttons" {
				cmd := example(40)
				cmd.From.ID, cmd.Text = 1, "/adham 37"
				click = telegram.Update{Message: cmd}
			}
			click.UpdateID = 42
			f.updates = []telegram.Update{click}
			var e *telegram.APIError
			if err = restarted.Run(ctx); !errors.As(err, &e) || e.Code != 409 {
				t.Fatal(err)
			}
			if len(f.actions) < 2 || !slices.Equal(f.actions[:2], []string{"mute", "unmute"}) || len(f.buttons) != 0 {
				t.Fatal(f)
			}
			next, err := New(f, b.cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			next.self = b.self
			if err := next.restoreHolds(); err != nil || len(next.reviews[-100]) > 0 {
				t.Fatal(err, next.reviews)
			}
			m.MessageID++
			if err := next.handle(ctx, m, false); err != nil {
				t.Fatal(err)
			}
			if d, _ := next.engines[-100].Lookup(m.MessageID); d.Action != guard.Allow {
				t.Fatal(d)
			}
		})
	}
}

func TestReviewOldMessage(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "ban", "hold")
	m.EditDate = m.Date
	m.Date -= 48 * 60 * 60
	if err := b.handle(ctx, m, true); err != nil {
		t.Fatal(err)
	}
	b.engines[-100].Expire(time.Now().Unix() + 3600)
	if err := b.process(ctx, f.click(reviewSpam), nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.text, "48 小时") || !slices.Equal(f.actions, []string{"mute", "unmute"}) || len(f.buttons) != 0 {
		t.Fatal(f)
	}
	m.Date, m.MessageID = time.Now().Unix(), 38
	if d := b.engines[-100].Judge(b.event(ctx, m, m.Date, false)); d.Action != guard.Delete {
		t.Fatal(d)
	}
}

func TestReviewHoldStorageRequired(t *testing.T) {
	b, f, m := newReviewer(t, "mute", "hold")
	if err := os.Mkdir(b.holdPath(m.Chat.ID), 0700); err != nil {
		t.Fatal(err)
	}
	if err := b.handle(context.Background(), m, false); err == nil || len(f.actions) != 0 {
		t.Fatal(err, f.actions)
	}
}

func TestReviewEditedHoldReleaseOnly(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "mute", "hold")
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	old := f.click(reviewSpam)
	m.Text, m.EditDate = "晚安", time.Now().Unix()
	if err := b.handle(ctx, m, true); err != nil {
		t.Fatal(err)
	}
	if err := b.process(ctx, old, nil); err != nil || f.deleted != 0 {
		t.Fatal(err, f)
	}
	if len(f.buttons) != 2 || len(f.buttons[0]) != 1 || f.buttons[1][0].Text != "申诉" {
		t.Fatal(f.buttons)
	}
	if err := b.process(ctx, f.click(f.buttons[0][0].Data), nil); err != nil || !slices.Equal(f.actions, []string{"mute", "unmute"}) {
		t.Fatal(err, f)
	}
	if _, err := os.Stat(b.cfg.LabelsPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale correction", err)
	}
}

type failingMute struct {
	*reviewAPI
	err error
}

func (f failingMute) Mute(ctx context.Context, chat, actor, until int64) error {
	if errors.Is(f.err, context.DeadlineExceeded) {
		if err := f.reviewAPI.Mute(ctx, chat, actor, until); err != nil {
			return err
		}
	}
	return f.err
}

func TestReviewHoldUncertainResponse(t *testing.T) {
	ctx := context.Background()
	for _, failure := range []error{context.DeadlineExceeded, &telegram.APIError{Code: 403}} {
		b, f, m := newReviewer(t, "mute", "hold")
		b.api = failingMute{f, failure}
		if err := b.handle(ctx, m, false); !errors.Is(err, failure) {
			t.Fatal(err)
		}
		restarted, err := New(f, b.cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		restarted.self = b.self
		if err := restarted.restoreHolds(); err != nil {
			t.Fatal(err)
		}
		if err := restarted.process(ctx, f.click(reviewAllow), nil); err != nil {
			t.Fatal(err)
		}
		if errors.Is(failure, context.DeadlineExceeded) {
			if !slices.Equal(f.actions, []string{"mute", "unmute"}) {
				t.Fatal(f)
			}
		} else if len(f.actions) != 0 || len(restarted.reviews[-100]) != 0 {
			t.Fatal(f)
		}
	}
}

func TestReviewHoldScopeAndExpiry(t *testing.T) {
	b, f, m := newReviewer(t, "mute", "hold")
	ctx := context.Background()
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"other bot", "observe", "disabled", "expired"} {
		next, err := New(f, b.cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		next.self = b.self
		switch kind {
		case "other bot":
			next.self.ID++
		case "observe":
			next.cfg.Mode = "observe"
		case "disabled":
			next.cfg.ReviewMode = "off"
		case "expired":
			b.expireReviews(ctx, f.target.UntilDate)
		}
		if err := next.restoreHolds(); err != nil || len(next.reviews[-100]) > 0 {
			t.Fatal(kind, err)
		}
		if err := next.process(ctx, f.click(reviewSpam), nil); err != nil || !slices.Equal(f.actions, []string{"mute"}) {
			t.Fatal(kind, err, f)
		}
	}
}
