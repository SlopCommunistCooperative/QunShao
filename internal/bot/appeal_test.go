package bot

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"adguardbot/internal/telegram"
)

func clickAs(f *reviewAPI, action string, actor int64) telegram.Update {
	u := f.click(action)
	u.CallbackQuery.From.ID = actor
	return u
}

func TestReviewMuteAppeal(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "mute", "hold")
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	if len(f.buttons) != 2 || f.buttons[1][0].Text != "申诉" {
		t.Fatal(f.buttons)
	}
	action := f.buttons[1][0].Data
	if err := b.process(ctx, clickAs(f, action, 6), nil); err != nil || len(f.buttons) != 2 {
		t.Fatal(err, f)
	}
	if err := b.process(ctx, clickAs(f, action, m.From.ID), nil); err != nil || !strings.Contains(f.text, "已申诉") || len(f.buttons) != 1 {
		t.Fatal(err, f)
	}
	if err := b.process(ctx, clickAs(f, action, m.From.ID), nil); err != nil || !slices.Equal(f.actions, []string{"mute"}) {
		t.Fatal(err, f)
	}
	if err := b.process(ctx, f.click(reviewAllow), nil); err != nil || !slices.Equal(f.actions, []string{"mute", "unmute"}) {
		t.Fatal(err, f)
	}
}

func TestConfirmedReviewPenalties(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "ban", "hold")
	for i, text := range []string{"兼职日结", "高薪招聘", "刷单"} {
		m.Text, m.MessageID = text, int64(i+37)
		f.target = telegram.Member{}
		if err := b.handle(ctx, m, false); err != nil {
			t.Fatal(err)
		}
		spam := f.click(reviewSpam)
		for range 2 {
			if err := b.process(ctx, spam, nil); err != nil {
				t.Fatal(err)
			}
		}
		if i == 0 {
			if len(f.notices) != 1 || !strings.Contains(f.notices[0].text, "警告") || f.notices[0].buttons[0][0].Text != "申诉" {
				t.Fatalf("expected appealable warning, got %v", f.notices)
			}
			next, err := New(f, b.cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			next.self = b.self
			if err := next.restoreViolations(); err != nil {
				t.Fatal(err)
			}
			b = next
		}
	}
	if !slices.Equal(f.actions, []string{"delete", "delete", "mute", "delete", "ban"}) || len(f.notices) != 2 {
		t.Fatal(f.actions, f.notices)
	}
}

func TestPenaltyAppeals(t *testing.T) {
	for _, outcome := range []string{"allow", "deny", "changed restriction", "no permission", "release failed"} {
		t.Run(outcome, func(t *testing.T) {
			ctx := context.Background()
			b, f, m := newReviewer(t, "ban", "buttons")
			for i, text := range []string{"刷单返利 @seller", "博彩 @seller"} {
				m.Text, m.MessageID = text, int64(37+i)
				if err := b.handle(ctx, m, false); err != nil {
					t.Fatal(err)
				}
			}
			if len(f.notices) != 2 || b.strikes(-100, 5) != 2 || f.target.UntilDate == 0 {
				t.Fatal(f)
			}
			n := f.notices[1]
			if n.actor != 5 || n.thread != 9 || n.buttons[0][0].Text != "申诉" {
				t.Fatal(n)
			}
			click := func(actor int64, action string) telegram.Update {
				u := clickAs(f, action, actor)
				u.CallbackQuery.Message.MessageID = n.id
				return u
			}
			for _, u := range []telegram.Update{click(6, appealOpen), click(1, appealAllow), click(1, appealDeny)} {
				if err := b.process(ctx, u, nil); err != nil || b.violations[-100][38].Appeal != "" {
					t.Fatal(err, b.violations)
				}
			}
			u := click(5, appealOpen)
			u.CallbackQuery.Message.Chat.ID = -200
			if err := b.process(ctx, u, nil); err != nil || b.violations[-100][38].Appeal != "" {
				t.Fatal(err, b.violations)
			}
			for _, u := range []telegram.Update{click(5, n.buttons[0][0].Data), click(5, appealOpen), click(5, appealAllow), click(3, appealDeny)} {
				if err := b.process(ctx, u, nil); err != nil || b.violations[-100][38].Appeal != "pending" {
					t.Fatal(err, b.violations)
				}
			}
			next, err := New(f, b.cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			next.self = b.self
			if err := next.restoreViolations(); err != nil {
				t.Fatal(err)
			}
			b = next
			action := appealAllow
			wantCount, wantRelease := 1, true
			switch outcome {
			case "deny":
				action, wantCount, wantRelease = appealDeny, 2, false
			case "changed restriction":
				f.target.UntilDate++
				wantRelease = false
			case "no permission":
				f.admin = telegram.Member{User: telegram.User{ID: 1}, Status: "administrator", CanDeleteMessages: true}
				wantCount, wantRelease = 2, false
			case "release failed":
				f.unmuteFails = true
				wantCount, wantRelease = 2, false
			}
			for range 2 {
				if err := b.process(ctx, click(1, action), nil); (err != nil) != f.unmuteFails {
					t.Fatal(err)
				}
			}
			want := []string{"delete", "delete", "mute"}
			if wantRelease {
				want = append(want, "unmute")
			}
			if !slices.Equal(f.actions, want) || b.strikes(-100, 5) != wantCount || b.strikes(-200, 5) != 0 {
				t.Fatal(f.actions, b.violations)
			}
		})
	}
}

func TestWarningAppealResetsPenalty(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "ban", "buttons")
	m.Text = "兼职日结"
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	if err := b.process(ctx, f.click(reviewSpam), nil); err != nil {
		t.Fatal(err)
	}
	for _, op := range []struct {
		actor  int64
		action string
	}{{5, appealOpen}, {1, appealAllow}} {
		u := clickAs(f, op.action, op.actor)
		u.CallbackQuery.Message.MessageID = f.notices[0].id
		if err := b.process(ctx, u, nil); err != nil {
			t.Fatal(err)
		}
	}
	if b.strikes(-100, 5) != 0 || len(f.notices[0].buttons) != 0 {
		t.Fatal(f.notices)
	}
	m.MessageID++
	m.Text = "刷单返利 @seller"
	if err := b.handle(ctx, m, false); err != nil || len(f.notices) != 2 || !strings.Contains(f.notices[1].text, "警告") {
		t.Fatal(err, f)
	}
}

func TestManualConfirmationOncePerMessage(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "ban", "off")
	m.Text = "广告样本"
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	for i, text := range []string{"/adspam 37", "/adspam 37", "/adham 37", "/adspam 37"} {
		cmd := example(int64(50 + i))
		cmd.From.ID, cmd.Text = 1, text
		if err := b.handle(ctx, cmd, false); err != nil {
			t.Fatal(err)
		}
		if got := b.strikes(-100, 5); got != []int{1, 1, 0, 0}[i] {
			t.Fatal(text, got)
		}
	}
	if len(f.notices) != 1 {
		t.Fatal(f.notices)
	}
}

func TestNoPenaltyWithoutNoticeOrStorage(t *testing.T) {
	for _, test := range []string{"send", "storage"} {
		t.Run(test, func(t *testing.T) {
			ctx := context.Background()
			b, f, m := newReviewer(t, "ban", "buttons")
			m.Text = "刷单返利 @seller"
			if err := b.handle(ctx, m, false); err != nil {
				t.Fatal(err)
			}
			if test == "send" {
				f.noticeFails = true
			} else {
				if err := os.Remove(b.violationPath(-100)); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(b.violationPath(-100), 0700); err != nil {
					t.Fatal(err)
				}
			}
			m.MessageID++
			if err := b.handle(ctx, m, false); err == nil || b.strikes(-100, 5) != 1 || !slices.Equal(f.actions, []string{"delete", "delete"}) {
				t.Fatal(err, b.violations, f.actions)
			}
		})
	}
}

func TestReviewConfirmationPreservesReleaseOnFailure(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "ban", "hold")
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	f.unmuteFails = true
	if err := b.process(ctx, f.click(reviewSpam), nil); err == nil {
		t.Fatal("missing unmute failure")
	}
	f.unmuteFails = false
	if err := b.process(ctx, f.click(reviewRelease), nil); err != nil || !slices.Equal(f.actions, []string{"mute", "delete", "unmute"}) {
		t.Fatal(err, f.actions)
	}
}

func TestViolationFileIsolation(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "ban", "buttons")
	m.Text = "刷单返利 @seller"
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	path := b.violationPath(-100)
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "seller") {
		t.Fatal(err, string(data))
	}
	stat, err := os.Stat(path)
	if err != nil || stat.Mode().Perm()&0077 != 0 {
		t.Fatal(err, stat)
	}
	next, err := New(f, b.cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	next.self = b.self
	next.self.ID++
	if err := next.restoreViolations(); err != nil || next.strikes(-100, 5) != 0 {
		t.Fatal(err, next.violations)
	}
	next.self = b.self
	if err := os.WriteFile(path, []byte(`{"37":{"Actor":5,"Card":0,"Action":"warn"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := next.restoreViolations(); err == nil {
		t.Fatal("invalid violation accepted")
	}
}

func TestLegacyHoldCanBeConfirmed(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "ban", "hold")
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	r := b.reviews[-100][37]
	r.Thread = 0
	if err := b.saveHolds(-100); err != nil {
		t.Fatal(err)
	}
	next, err := New(f, b.cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	next.self = b.self
	if err := next.restoreHolds(); err != nil {
		t.Fatal(err)
	}
	u := f.click(reviewSpam)
	u.CallbackQuery.Message.MessageThreadID = 9
	if err := next.process(ctx, u, nil); err != nil || len(f.notices) != 1 || f.notices[0].thread != 9 || !slices.Equal(f.actions, []string{"mute", "delete", "unmute"}) {
		t.Fatal(err, f)
	}
}
