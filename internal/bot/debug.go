package bot

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"adguardbot/internal/guard"
	"adguardbot/internal/telegram"
)

func (b *Bot) debugDecision(ctx context.Context, m *telegram.Message, ev guard.Event, d guard.Decision) error {
	// Log only known decision labels and input metadata, never the event itself.
	slog.Info("debug decision", "chat", ev.ChatID, "message", ev.ID, "action", d.Action,
		"bot_id", ev.BotID, "direct_bot", ev.SentByBot(), "buttons", len(ev.Buttons),
		"model_enabled", b.cfg.Chats[ev.ChatID], "score", d.Score, "reasons", d.Reasons,
		"review_confidence", d.Confidence, "can_escalate", d.CanEscalate,
		"edited", ev.Edited, "links", len(ev.Links), "forwarded", ev.Forward != "",
		"bio", ev.Bio != "", "media", ev.MediaKey != "", "ocr", ev.OCR != "", "qr", len(ev.QR))
	if d.Action == guard.Allow || (d.Action == guard.Review && b.cfg.ReviewMode == "off") || !fresh(ev.Time) {
		return nil
	}
	if ev.SentByBot() {
		// A reply can trigger another bot. Bound previews even for unthreaded responses.
		now := time.Now()
		if b.replyToSelf(m) || now.Sub(b.botNotice[m.Chat.ID]) < 20*time.Second {
			return nil
		}
		b.botNotice[m.Chat.ID] = now
	}
	_, err := b.api.SendReview(ctx, ev.ChatID, ev.ID, m.MessageThreadID, b.debugExplanation(m.Chat, ev.ID, d), nil)
	if err == nil && d.CanEscalate && m.Chat.Type == "supergroup" {
		// Use the replay engine's in-memory history, never the live penalty store.
		b.engines[ev.ChatID].ConfirmDeletion(ev.ID)
	}
	return err
}

func (b *Bot) debugExplanation(chat telegram.Chat, id int64, d guard.Decision) string {
	reasons := strings.Join(d.Reasons, "、")
	if reasons == "" {
		reasons = "未命中风险规则"
	}
	model := "未启用"
	if b.cfg.Chats[chat.ID] {
		model = fmt.Sprintf("%.3f", d.Score)
	}
	text := fmt.Sprintf("调试 · 消息 %d · %s\n模型分数：%s\n判定依据：%s", id, d.Action, model, reasons)
	if d.BotID > 0 {
		text += fmt.Sprintf("\n机器人 ID：%d", d.BotID)
	}
	switch d.Action {
	case guard.Review:
		level, hold := reviewPolicy(d.Confidence)
		actor, _, _ := b.engines[chat.ID].Subject(id)
		text += "\n广告置信度：" + level
		switch {
		case b.cfg.ReviewMode == "off":
			text += "（仅记录）"
		case b.cfg.ReviewMode == "hold" && hold > 0 && actor > 0 && actor != d.BotID && chat.Type == "supergroup":
			text += fmt.Sprintf("（模拟临时禁言 %d 分钟）", hold/time.Minute)
		default:
			text += "（仅发复核卡）"
		}
	case guard.Delete:
		text += "\n模拟删除消息"
		if d.CanEscalate {
			text += "并警告"
		}
	case guard.Mute:
		text += fmt.Sprintf("\n模拟删除消息并禁言 %d 分钟", repeatMute/time.Minute)
	case guard.Ban:
		text += "\n模拟删除消息并永久封禁"
	case guard.Allow:
		text += "\n建议放行"
	}
	return text + "\n仅供调试，未执行处置。"
}
