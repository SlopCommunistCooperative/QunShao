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
}

type Bot struct {
	api      API
	cfg      Settings
	self     telegram.User
	engines  map[int64]*guard.Engine
	profiles map[profileKey]profile
}

func New(api API, cfg Settings, score func(string) float64) (*Bot, error) {
	labels, err := guard.OpenLabels(cfg.LabelsPath)
	if err != nil {
		return nil, fmt.Errorf("read labels: %w", err)
	}
	b := &Bot{api: api, cfg: cfg, engines: map[int64]*guard.Engine{}, profiles: map[profileKey]profile{}}
	for id, ml := range cfg.Chats {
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
	slog.Info("bot ready", "name", self.Username, "groups", len(b.engines), "mode", b.cfg.Mode)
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
			m, edited := message(u)
			if m != nil && !superseded(m, updates[i+1:]) {
				if err = b.handle(ctx, m, edited); err != nil {
					slog.Warn("update failed", "chat", m.Chat.ID, "message", m.MessageID, "error", err)
					if pause := telegram.RetryAfter(err); pause > 0 {
						if err = wait(ctx, pause); err != nil {
							return err
						}
					}
				}
			}
			offset = u.UpdateID + 1
		}
	}
	return ctx.Err()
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
	if m.SenderChat != nil {
		if m.SenderChat.ID >= 0 || m.SenderChat.ID == m.Chat.ID || m.SenderChat.Type != "channel" {
			return nil
		}
	} else if m.From == nil || m.From.IsBot || m.From.ID <= 0 || m.From.ID == b.self.ID {
		return nil
	}
	at := m.Date
	if edited {
		at = m.EditDate
	}
	if !fresh(at) {
		return nil
	}
	if m.SenderChat == nil && !edited && strings.HasPrefix(m.Text, "/ad") {
		handled, err := b.command(ctx, m, engine)
		if err != nil || handled {
			return err
		}
	}
	if m.Text == "" && m.Caption == "" && m.Document == nil && m.Sticker == nil && len(m.Photo) == 0 {
		return nil
	}
	ev := b.event(ctx, m, at, edited)
	d := engine.Judge(ev)
	if d.Action == guard.Allow {
		return nil
	}
	slog.Info("decision", "chat", ev.ChatID, "message", ev.ID, "action", d.Action, "score", fmt.Sprintf("%.3f", d.Score), "reasons", d.Reasons)
	if b.cfg.Mode == "observe" || d.Action == guard.Review || !fresh(at) {
		return nil
	}
	return b.enforce(ctx, ev, m.Chat.Type, d, engine)
}

func fresh(at int64) bool {
	age := time.Now().Unix() - at
	return age >= -30 && age <= 120
}
