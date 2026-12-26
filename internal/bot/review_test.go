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

	"adguardbot/internal/guard"
	"adguardbot/internal/telegram"
)

type reviewAPI struct {
	fake
	card, original, thread, deleted   int64
	retired                           int64
	buttons                           [][]telegram.InlineButton
	text                              string
	answers                           []string
	target, admin                     telegram.Member
	sendFails, editFails, unmuteFails bool
}

func (f *reviewAPI) Member(ctx context.Context, chat, id int64) (telegram.Member, error) {
	if id == 5 && f.target.Status != "" {
		return f.target, nil
	}
	if id == 1 && f.admin.Status != "" {
		return f.admin, nil
	}
	return f.fake.Member(ctx, chat, id)
}

func (f *reviewAPI) SendReview(_ context.Context, chat, original, thread int64, text string, buttons [][]telegram.InlineButton) (int64, error) {
	if f.sendFails || chat != -100 {
		return 0, errors.New("cannot send")
	}
	f.original, f.thread, f.text, f.buttons = original, thread, text, buttons
	f.card++
	return f.card, nil
}

func (f *reviewAPI) EditReview(_ context.Context, chat, id int64, text string, buttons [][]telegram.InlineButton) error {
	if !f.editFails && chat == -100 && id == f.card-1 && len(buttons) == 0 {
		f.retired = id
		return nil
	}
	if f.editFails || chat != -100 || id != f.card {
		return errors.New("cannot edit")
	}
	f.text, f.buttons = text, buttons
	return nil
}

func (f *reviewAPI) Answer(_ context.Context, query, text string) error {
	f.answers = append(f.answers, query+" "+text)
	return nil
}

func (f *reviewAPI) Delete(ctx context.Context, chat, id int64) error {
	f.deleted = id
	return f.fake.Delete(ctx, chat, id)
}

func (f *reviewAPI) Mute(ctx context.Context, chat, id, until int64) error {
	if chat != -100 || id != 5 {
		return errors.New("wrong mute")
	}
	f.target = telegram.Member{User: telegram.User{ID: id}, Status: "restricted", IsMember: true, UntilDate: until}
	f.actions = append(f.actions, "mute")
	return nil
}

func (f *reviewAPI) Unmute(_ context.Context, chat, id int64) error {
	if f.unmuteFails || chat != -100 || id != 5 {
		return errors.New("cannot unmute")
	}
	f.target = telegram.Member{}
	f.actions = append(f.actions, "unmute")
	return nil
}

func newReviewer(t *testing.T, mode, reviewMode string) (*Bot, *reviewAPI, *telegram.Message) {
	t.Helper()
	f := &reviewAPI{card: 100}
	b, err := New(f, Settings{Mode: mode, ReviewMode: reviewMode, LabelsPath: filepath.Join(t.TempDir(), "labels.json"), Chats: map[int64]bool{-100: false, -200: false}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.self, _ = f.Me(context.Background())
	m := example(37)
	m.MessageThreadID, m.Text = 9, "兼职日结"
	return b, f, m
}

func (f *reviewAPI) click(action string) telegram.Update {
	card := example(f.card)
	card.From = &telegram.User{ID: 90, IsBot: true}
	return telegram.Update{CallbackQuery: &telegram.CallbackQuery{ID: "query", From: telegram.User{ID: 1}, Message: card, Data: action}}
}

func TestReviewPollingMuteAndRelease(t *testing.T) {
	b, f, m := newReviewer(t, "mute", "buttons")
	// Model Telegram's known next message ID in a batch of updates.
	f.card++
	mute, allow, spam := f.click(reviewMute), f.click(reviewAllow), f.click(reviewSpam)
	f.card--
	f.updates = []telegram.Update{{Message: m}, mute, mute, allow, spam}
	for i := range f.updates {
		f.updates[i].UpdateID = int64(i + 1)
	}
	var apiErr *telegram.APIError
	if err := b.Run(context.Background()); !errors.As(err, &apiErr) || apiErr.Code != 409 {
		t.Fatal(err)
	}
	if f.original != 37 || f.thread != 9 || !slices.Equal(f.offsets, []int64{0, 6}) ||
		!slices.Equal(f.actions, []string{"mute", "unmute"}) || len(f.answers) != 4 || len(f.buttons) != 0 ||
		!strings.Contains(f.text, "已放行") || len(b.reviews[-100]) != 0 {
		t.Fatal(f)
	}
	restarted, err := New(f, b.cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.MessageID++
	if err := restarted.handle(context.Background(), m, false); err != nil || f.card != 101 {
		t.Fatal(err, f)
	}
	if d, _ := restarted.engines[-100].Lookup(m.MessageID); d.Action != guard.Allow {
		t.Fatal(d)
	}
}

func TestReviewButtonsAndSpam(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "delete", "buttons")
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	if len(f.buttons) != 1 || len(f.buttons[0]) != 2 || strings.Contains(f.text, m.Text) || !strings.Contains(f.text, "推广话术") {
		t.Fatal(f)
	}
	if err := b.process(ctx, f.click(reviewMute), nil); err != nil || len(f.actions) > 0 {
		t.Fatal(err, f)
	}
	spam := f.click(f.buttons[0][1].Data)
	f.deleteFails = true
	if err := b.process(ctx, spam, nil); err == nil || len(f.buttons) == 0 {
		t.Fatal(err, f)
	}
	if d, _ := b.engines[-100].Lookup(37); d.Action != guard.Review {
		t.Fatal(d)
	}
	f.deleteFails = false
	if err := b.process(ctx, spam, nil); err != nil || f.deleted != 37 || len(f.buttons) != 0 {
		t.Fatal(err, f)
	}
	if err := b.process(ctx, spam, nil); err != nil || len(f.actions) != 2 {
		t.Fatal(err, f)
	}
	m.MessageID++
	if err := b.handle(ctx, m, false); err != nil || f.deleted != 38 || len(f.actions) != 3 {
		t.Fatal(err, f)
	}
}

func TestReviewModeLimits(t *testing.T) {
	for _, tc := range []struct {
		name, mode, review string
		rows               int
	}{
		{"observe", "observe", "hold", 0}, {"off", "ban", "off", 0}, {"normal", "mute", "buttons", 2},
		{"delete", "delete", "hold", 1}, {"group", "ban", "hold", 1}, {"channel", "ban", "hold", 1},
		{"no restrict", "ban", "hold", 1}, {"no delete", "ban", "hold", 0}, {"administrator", "ban", "hold", 0},
		{"already restricted", "ban", "hold", 0}, {"cannot send", "ban", "hold", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, f, m := newReviewer(t, tc.mode, tc.review)
			switch tc.name {
			case "group":
				m.Chat.Type = "group"
			case "channel":
				m.SenderChat = &telegram.Chat{ID: -10, Type: "channel"}
			case "no restrict":
				f.noRestrict = true
			case "no delete":
				f.noDelete = true
			case "administrator":
				f.fake.admin = true
			case "already restricted":
				f.target = telegram.Member{User: *m.From, Status: "restricted", IsMember: true}
			case "cannot send":
				f.sendFails = true
			}
			err := b.handle(context.Background(), m, false)
			if (err != nil) != (f.sendFails || f.noDelete) || len(f.buttons) != tc.rows || len(f.actions) > 0 {
				t.Fatal(err, f)
			}
			if tc.rows <= 1 {
				if err := b.process(context.Background(), f.click(reviewMute), nil); err != nil || len(f.actions) > 0 {
					t.Fatal(err, f)
				}
			}
		})
	}
}

func TestReviewRejectsUntrustedCallbacks(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "ban", "buttons")
	if err := b.handle(ctx, m, false); err != nil {
		t.Fatal(err)
	}
	for i, bad := range []func(*telegram.CallbackQuery){
		func(q *telegram.CallbackQuery) { q.From.ID = 55 },
		func(q *telegram.CallbackQuery) { q.From.IsBot = true },
		func(q *telegram.CallbackQuery) { q.Message = nil },
		func(q *telegram.CallbackQuery) { q.Message.Date = 0 },
		func(q *telegram.CallbackQuery) { q.Message.Chat.ID = -200 },
		func(q *telegram.CallbackQuery) { q.Message.Chat.ID = -999 },
		func(q *telegram.CallbackQuery) { q.Message.MessageID++ },
		func(q *telegram.CallbackQuery) { q.Message.From.ID++ },
		func(q *telegram.CallbackQuery) { q.Data = "review:spam:38" },
	} {
		u := f.click(reviewSpam)
		bad(u.CallbackQuery)
		if err := b.process(ctx, u, nil); err != nil || len(f.answers) != i+1 || len(f.actions) > 0 {
			t.Fatal(i, err, f)
		}
	}
	f.admin = telegram.Member{User: telegram.User{ID: 1}, Status: "administrator", CanDeleteMessages: true}
	if err := b.process(ctx, f.click(reviewMute), nil); err != nil || len(f.actions) > 0 {
		t.Fatal(err, f)
	}
	f.admin.CanDeleteMessages = false
	if err := b.process(ctx, f.click(reviewSpam), nil); err != nil || len(f.actions) > 0 {
		t.Fatal(err, f)
	}
	f.admin.Status = "creator"
	f.target = telegram.Member{User: *m.From, Status: "administrator"}
	if err := b.process(ctx, f.click(reviewSpam), nil); err != nil || len(f.actions) > 0 {
		t.Fatal(err, f)
	}
	f.target = telegram.Member{}
	if err := b.process(ctx, f.click(reviewMute), nil); err != nil || !slices.Equal(f.actions, []string{"mute"}) {
		t.Fatal(err, f)
	}
}

func TestReviewHoldAndChanges(t *testing.T) {
	for _, name := range []string{"allow", "spam", "other restriction", "lost rights", "unmute failed", "expired", "edited", "edited later", "command", "label only"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			b, f, m := newReviewer(t, "ban", "hold")
			if err := b.handle(ctx, m, false); err != nil || len(f.buttons) != 1 || !slices.Equal(f.actions, []string{"mute"}) {
				t.Fatal(err, f)
			}
			u := f.click(reviewAllow)
			var tail []telegram.Update
			want := []string{"mute"}
			switch name {
			case "allow":
				want = append(want, "unmute")
			case "spam":
				u = f.click(reviewSpam)
				want = append(want, "delete")
			case "other restriction":
				f.target.UntilDate++
			case "lost rights":
				f.noRestrict = true
			case "unmute failed":
				f.unmuteFails = true
			case "expired":
				b.reviews[-100][37].expires = time.Now().Unix() - 1
			case "edited", "edited later":
				m.EditDate = time.Now().Unix()
				m.Text = "晚安"
				edit := telegram.Update{EditedMessage: m}
				if name == "edited" {
					if err := b.process(ctx, edit, nil); err != nil {
						t.Fatal(err)
					}
				} else {
					tail = []telegram.Update{edit}
				}
				u = f.click(reviewSpam)
			case "command", "label only":
				cmd := example(45)
				cmd.From.ID, cmd.Text = 1, "/adham 37"
				if name == "label only" {
					cmd.Text = "/adspam 37"
				}
				u = telegram.Update{Message: cmd}
			}
			err := b.process(ctx, u, tail)
			if (err != nil) != f.unmuteFails {
				t.Fatal(err)
			}
			if name == "expired" {
				b.expireReviews(ctx, time.Now().Unix())
				if len(f.buttons) != 0 {
					t.Fatal(f)
				}
			}
			if name == "command" || name == "label only" {
				if len(f.buttons) > 0 || !strings.HasPrefix(f.actions[len(f.actions)-1], "已") {
					t.Fatal(f)
				}
				f.actions = f.actions[:len(f.actions)-1]
				if name == "command" {
					want = append(want, "unmute")
				}
			}
			if !slices.Equal(f.actions, want) {
				t.Fatal(f.actions, want)
			}
		})
	}
}

func TestReviewSettings(t *testing.T) {
	for _, v := range []string{"", "buttons", "hold", "off", "always"} {
		cfg, err := ParseSettings(func(k string) string { return map[string]string{"CHAT_IDS": "-100", "REVIEW_MODE": v}[k] })
		if (err != nil) != (v == "always") || (v == "" && cfg.ReviewMode != "hold") || (v != "" && cfg.ReviewMode != v) {
			t.Fatal(cfg, err)
		}
	}
}

func TestReviewPartialFailureDoesNotRepeatDeletion(t *testing.T) {
	for _, failEdit := range []bool{true, false} {
		ctx := context.Background()
		b, f, m := newReviewer(t, "mute", "buttons")
		if err := b.handle(ctx, m, false); err != nil {
			t.Fatal(err)
		}
		f.editFails = failEdit
		if !failEdit {
			if err := os.Mkdir(b.cfg.LabelsPath, 0700); err != nil {
				t.Fatal(err)
			}
		}
		u := f.click(reviewSpam)
		if err := b.process(ctx, u, nil); err == nil || len(f.answers) != 1 || !strings.Contains(f.answers[0], "已确认广告") {
			t.Fatal(err, f)
		}
		if !failEdit && !strings.Contains(f.text, "纠错未保存") {
			t.Fatal(f.text)
		}
		if err := b.process(ctx, u, nil); err != nil || !slices.Equal(f.actions, []string{"delete"}) {
			t.Fatal(err, f)
		}
	}
}

func TestReviewBoundedAndEvicted(t *testing.T) {
	ctx := context.Background()
	b, f, m := newReviewer(t, "mute", "buttons")
	for i := range 2 {
		m.MessageID = 37 + int64(i)
		if err := b.handle(ctx, m, false); err != nil {
			t.Fatal(err)
		}
	}
	if f.card != 101 || f.original != 37 {
		t.Fatal(f)
	}
	for i := range maxReviews + 1 {
		m.From.ID = int64(110 + i)
		m.MessageID = int64(39 + i)
		if err := b.handle(ctx, m, false); err != nil {
			t.Fatal(err)
		}
	}
	if f.card != 100+maxReviews || len(b.reviews[-100]) != maxReviews {
		t.Fatal(f)
	}
	b.engines[-100].Expire(time.Now().Unix() + 1900)
	u := f.click(reviewSpam)
	if err := b.process(ctx, u, nil); err != nil || len(f.actions) != 0 || len(f.buttons) != 0 {
		t.Fatal(err, f)
	}
}

func TestReviewEditCannotLiftOrExtendRestriction(t *testing.T) {
	ctx := context.Background()
	for _, text := range []string{"兼职日结！", "刷单返利 @seller"} {
		b, f, m := newReviewer(t, "ban", "hold")
		if err := b.handle(ctx, m, false); err != nil {
			t.Fatal(err)
		}
		until := f.target.UntilDate
		old := f.click(reviewAllow)
		m.EditDate, m.Text = time.Now().Unix(), text
		if err := b.handle(ctx, m, true); err != nil {
			t.Fatal(err)
		}
		if err := b.process(ctx, old, nil); err != nil || f.target.UntilDate != until {
			t.Fatal(err, f)
		}
		if text == "刷单返利 @seller" {
			if !slices.Equal(f.actions, []string{"mute", "delete"}) || f.deleted != m.MessageID {
				t.Fatal(f)
			}
			continue
		}
		if f.card != 102 || f.retired != 101 || len(f.buttons) != 1 || !slices.Equal(f.actions, []string{"mute"}) {
			t.Fatal(f)
		}
		if err := b.process(ctx, f.click(reviewAllow), nil); err != nil || !slices.Equal(f.actions, []string{"mute", "unmute"}) {
			t.Fatal(err, f)
		}
	}
}
