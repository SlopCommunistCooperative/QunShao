package bot

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"adguardbot/internal/guard"
	"adguardbot/internal/media"
	"adguardbot/internal/telegram"
)

type profile struct {
	bio     string
	expires time.Time
}

type profileKey struct{ chat, actor int64 }

func (b *Bot) bio(ctx context.Context, chat, id int64) string {
	if !b.cfg.ScanBio {
		return ""
	}
	now := time.Now()
	key := profileKey{chat, id}
	if p, ok := b.profiles[key]; ok && now.Before(p.expires) {
		return p.bio
	}
	if len(b.profiles) >= 1024 {
		clear(b.profiles)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	c, err := b.api.Chat(ctx, id)
	p := profile{expires: now.Add(time.Minute)}
	if err == nil && c.ID == id {
		p.bio = strings.TrimSpace(c.Bio + " " + c.Description)
		p.expires = now.Add(10 * time.Minute)
	}
	b.profiles[key] = p
	return p.bio
}

func imageID(m *telegram.Message) string {
	if doc := m.Document; doc != nil && doc.FileSize <= media.MaxBytes && (doc.MimeType == "image/jpeg" || doc.MimeType == "image/png") {
		return doc.FileID
	}
	best := telegram.PhotoSize{}
	for _, p := range m.Photo {
		if p.Width <= 0 || p.Height <= 0 || max(p.Width, p.Height) > 4096 || p.Width*p.Height > 4_000_000 || p.FileSize > media.MaxBytes {
			continue
		}
		edge, prior := max(p.Width, p.Height), max(best.Width, best.Height)
		if prior == 0 || (prior > 1280 && edge < prior) || (edge <= 1280 && edge > prior) {
			best = p
		}
	}
	return best.FileID
}

func (b *Bot) event(ctx context.Context, m *telegram.Message, at int64, edited bool) guard.Event {
	ev := guard.Event{
		ChatID: m.Chat.ID, ID: m.MessageID, Time: at, Edited: edited,
		Text: strings.TrimSpace(m.Text + " " + m.Caption), Links: m.EntityLinks(),
	}
	if c := m.SenderChat; c != nil {
		ev.Actor, ev.Profile, ev.Username = c.ID, c.Title, c.Username
	} else {
		ev.Actor, ev.Profile, ev.Username = m.From.ID, strings.TrimSpace(m.From.FirstName+" "+m.From.LastName), m.From.Username
		if m.From.IsBot {
			ev.BotID = m.From.ID
		}
	}
	ev.Bio = b.bio(ctx, ev.ChatID, ev.Actor)
	switch {
	case m.Document != nil:
		ev.MediaKey = m.Document.FileID
	case m.Sticker != nil:
		ev.MediaKey = m.Sticker.FileID
	case len(m.Photo) > 0:
		ev.MediaKey = m.Photo[len(m.Photo)-1].FileID
	}
	if f := m.ForwardOrigin; f != nil {
		switch {
		case f.Chat != nil:
			ev.Forward = f.Chat.Title + " " + f.Chat.Username
		case f.SenderChat != nil:
			ev.Forward = f.SenderChat.Title + " " + f.SenderChat.Username
		case f.SenderUser != nil:
			ev.Forward = f.SenderUser.FirstName + " " + f.SenderUser.LastName + " " + f.SenderUser.Username
		default:
			ev.Forward = f.SenderUserName
		}
	}
	trustKeyboard := false
	if ev.BotID == 0 && m.ViaBot != nil && m.ViaBot.IsBot && m.ViaBot.ID > 0 {
		ev.BotID = m.ViaBot.ID
		trustKeyboard = m.SenderChat == nil && b.cfg.BotAllowlist[ev.BotID]
		if !trustKeyboard {
			ev.Forward += " " + m.ViaBot.Username
		}
	}
	if m.ReplyMarkup != nil && !trustKeyboard {
		for _, row := range m.ReplyMarkup.InlineKeyboard {
			for _, button := range row {
				ev.Buttons = append(ev.Buttons, guard.Button{Text: button.Text, URL: button.TargetURL()})
			}
		}
	}
	if id := imageID(m); id != "" && b.cfg.ScanImages {
		data, err := b.api.Download(ctx, id)
		if err != nil {
			slog.Warn("media unavailable", "message", ev.ID, "error", err)
			return ev
		}
		var lang string
		if b.cfg.Chats[ev.ChatID] {
			lang = b.cfg.OCRLang
		}
		result, err := media.Scan(ctx, data, lang)
		if err != nil {
			slog.Warn("media incomplete", "message", ev.ID, "error", err)
		}
		ev.OCR, ev.QR = result.Text, result.QR
	}
	return ev
}
