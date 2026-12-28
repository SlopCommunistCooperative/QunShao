package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"time"

	"adguardbot/internal/guard"
	"adguardbot/internal/telegram"
)

type API interface {
	Me(context.Context) (telegram.User, error)
	Updates(context.Context, int64) ([]telegram.Update, error)
	Chat(context.Context, int64) (telegram.Chat, error)
	Member(context.Context, int64, int64) (telegram.Member, error)
	Download(context.Context, string) ([]byte, error)
	Delete(context.Context, int64, int64) error
	Mute(context.Context, int64, int64, int64) error
	Ban(context.Context, int64, int64) error
	Send(context.Context, int64, string) error
	SendNotice(context.Context, int64, int64, int64, string, [][]telegram.InlineButton) (int64, error)
	SendReview(context.Context, int64, int64, int64, string, [][]telegram.InlineButton) (int64, error)
	EditReview(context.Context, int64, int64, string, [][]telegram.InlineButton) error
	Answer(context.Context, string, string) error
	Unmute(context.Context, int64, int64) error
}

type Bot struct {
	api        API
	cfg        Settings
	self       telegram.User
	engines    map[int64]*guard.Engine
	profiles   map[profileKey]profile
	reviews    map[int64]map[int64]*review
	violations map[int64]map[int64]violation
	joins      map[int64]*joinWindow
	botNotice  map[int64]time.Time
}

func New(api API, cfg Settings, score func(string) float64) (*Bot, error) {
	if cfg.ReviewDays == 0 {
		cfg.ReviewDays = defaultReviewDays
	}
	labels, err := guard.OpenLabels(cfg.LabelsPath)
	if err != nil {
		return nil, fmt.Errorf("read labels: %w", err)
	}
	b := &Bot{api: api, cfg: cfg, engines: map[int64]*guard.Engine{}, profiles: map[profileKey]profile{}}
	b.reviews = make(map[int64]map[int64]*review)
	b.violations = make(map[int64]map[int64]violation)
	b.joins = make(map[int64]*joinWindow)
	b.botNotice = make(map[int64]time.Time)
	for id, ml := range cfg.Chats {
		b.joins[id] = &joinWindow{people: make(map[int64]*arrival)}
		b.violations[id] = make(map[int64]violation)
		b.reviews[id] = make(map[int64]*review)
		if ml {
			b.engines[id] = guard.New(score, labels)
		} else {
			b.engines[id] = guard.New(nil, labels)
		}
	}
	return b, nil
}

func wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (b *Bot) Run(ctx context.Context) error {
	self, err := b.api.Me(ctx)
	if err != nil {
		return fmt.Errorf("getMe: %w", err)
	}
	if self.ID <= 0 || !self.IsBot {
		return errors.New("invalid bot identity")
	}
	b.self = self
	if err := b.restoreViolations(); err != nil {
		return fmt.Errorf("restore violations: %w", err)
	}
	if err := b.restoreHolds(); err != nil {
		return fmt.Errorf("restore review holds: %w", err)
	}
	slog.Info("bot ready", "name", self.Username, "groups", len(b.engines), "mode", b.cfg.Mode, "review", b.cfg.ReviewMode)
	var offset int64
	var cleanup time.Time
	delay := time.Second
	for ctx.Err() == nil {
		updates, err := b.api.Updates(ctx, offset)
		if now := time.Now(); now.After(cleanup) {
			maps.DeleteFunc(b.profiles, func(_ profileKey, p profile) bool { return now.After(p.expires) })
			for _, e := range b.engines {
				e.Expire(now.Unix())
			}
			for _, w := range b.joins {
				w.expire(now.Unix())
			}
			b.expireReviews(ctx, now.Unix())
			cleanup = now.Add(time.Minute)
		}
		if err != nil {
			var apiErr *telegram.APIError
			if errors.As(err, &apiErr) && (apiErr.Code == 401 || apiErr.Code == 409) {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			pause := max(delay, telegram.RetryAfter(err))
			slog.Warn("poll failed", "error", err, "retry", pause)
			if err = wait(ctx, pause); err != nil {
				return err
			}
			delay = min(30*time.Second, delay*2)
			continue
		}
		delay = time.Second
		for i, u := range updates {
			if u.UpdateID < offset || ctx.Err() != nil {
				continue
			}
			if err = b.process(ctx, u, updates[i+1:]); err != nil {
				slog.Warn("update failed", "update", u.UpdateID, "error", err)
				if pause := telegram.RetryAfter(err); pause > 0 {
					if err = wait(ctx, pause); err != nil {
						return err
					}
				}
			}
			offset = u.UpdateID + 1
		}
	}
	return ctx.Err()
}

func (b *Bot) process(ctx context.Context, u telegram.Update, tail []telegram.Update) error {
	if change := u.ChatMember; change != nil {
		user, joined, ok := change.Transition()
		if !ok || change.From.ID <= 0 {
			return nil
		}
		return b.membership(ctx, change.Chat, change.Date, 0, []telegram.User{user}, joined)
	}
	if q := u.CallbackQuery; q != nil {
		text, err := b.callback(ctx, q, tail)
		return errors.Join(err, b.api.Answer(ctx, q.ID, text))
	}
	m, edited := message(u)
	if m == nil || superseded(m, tail) {
		return nil
	}
	return b.handle(ctx, m, edited)
}

func message(u telegram.Update) (*telegram.Message, bool) {
	if u.EditedMessage != nil {
		return u.EditedMessage, true
	}
	return u.Message, false
}

func superseded(m *telegram.Message, tail []telegram.Update) bool {
	for _, u := range tail {
		later, _ := message(u)
		if later != nil && later.Chat.ID == m.Chat.ID && later.MessageID == m.MessageID {
			return true
		}
	}
	return false
}

func (b *Bot) handle(ctx context.Context, m *telegram.Message, edited bool) error {
	engine, ok := b.engines[m.Chat.ID]
	if !ok || (m.Chat.Type != "group" && m.Chat.Type != "supergroup") || m.IsAutomaticForward || m.MessageID <= 0 {
		return nil
	}
	if len(m.NewChatMembers) != 0 || m.LeftChatMember != nil {
		if edited || m.SenderChat != nil || m.LeftChatMember != nil && len(m.NewChatMembers) != 0 {
			return nil
		}
		if left := m.LeftChatMember; left != nil {
			if m.From == nil || m.From.ID != left.ID || m.From.IsBot {
				return nil
			}
			return b.membership(ctx, m.Chat, m.Date, m.MessageID, []telegram.User{*left}, false)
		}
		return b.membership(ctx, m.Chat, m.Date, m.MessageID, m.NewChatMembers, true)
	}
	if _, handled := b.violations[m.Chat.ID][m.MessageID]; handled && !edited {
		return nil
	}
	previous := b.reviews[m.Chat.ID][m.MessageID]
	if previous != nil {
		if !edited {
			return nil
		}
		var err error
		if previous.Until > time.Now().Unix() {
			previous.Signature = ""
			previous.expires = previous.Until
			err = errors.Join(b.saveHolds(previous.chat), b.api.EditReview(ctx, previous.chat, previous.Card,
				"原消息已编辑，旧判断失效。管理员可单独解除本次禁言。", previous.buttons(b.cfg.ReviewDays)))
		} else {
			err = b.closeReview(ctx, previous, "原消息已编辑，旧卡失效。")
		}
		if err != nil {
			slog.Warn("cancel review", "chat", m.Chat.ID, "message", m.MessageID, "error", err)
		}
	}
	if m.SenderChat != nil {
		if m.SenderChat.ID >= 0 || m.SenderChat.ID == m.Chat.ID || m.SenderChat.Type != "channel" {
			return nil
		}
	} else if m.From == nil || m.From.ID <= 0 || m.From.ID == b.self.ID {
		return nil
	} else if m.From.IsBot && b.cfg.BotAllowlist[m.From.ID] {
		return nil
	}
	at := m.Date
	if edited {
		at = m.EditDate
	}
	if !fresh(at) {
		return nil
	}
	if m.SenderChat == nil && !m.From.IsBot && m.ViaBot == nil && !edited && strings.HasPrefix(m.Text, "/ad") {
		handled, err := b.command(ctx, m, engine)
		if err != nil || handled {
			return err
		}
	}
	if m.Text == "" && m.Caption == "" && m.Document == nil && m.Sticker == nil && len(m.Photo) == 0 && m.ReplyMarkup == nil {
		return nil
	}
	ev := b.event(ctx, m, at, edited)
	d := engine.Judge(ev)
	if b.cfg.Mode == "debug" {
		return b.debugDecision(ctx, m, ev, d)
	}
	if d.Action == guard.Allow {
		return nil
	}
	slog.Info("decision", "chat", ev.ChatID, "message", ev.ID, "action", d.Action, "review_confidence", d.Confidence, "score", fmt.Sprintf("%.3f", d.Score), "reasons", d.Reasons)
	if !b.cfg.canModerate() || !fresh(at) {
		return nil
	}
	if d.Action == guard.Review {
		if ev.SentByBot() && b.replyToSelf(m) {
			return nil
		}
		return b.openReview(ctx, m, ev, d, previous)
	}
	return b.enforce(ctx, ev, m, d, previous)
}

func (b *Bot) replyToSelf(m *telegram.Message) bool {
	parent := m.ReplyToMessage
	return parent != nil && parent.From != nil && parent.From.ID == b.self.ID
}

func fresh(at int64) bool {
	age := time.Now().Unix() - at
	return age >= -30 && age <= 120
}
