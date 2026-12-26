package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"adguardbot/internal/guard"
	"adguardbot/internal/telegram"
)

const (
	reviewAllow   = "review:allow"
	reviewSpam    = "review:spam"
	reviewMute    = "review:mute"
	reviewRelease = "review:release"
	maxReviews    = 16
)

// The poll loop owns all reviews. Callback data never identifies a target.
type review struct {
	Original, Actor, Card int64
	Sent, Edited, Until   int64
	Signature             string
	chat, expires         int64
	canMute               bool
}

func (r *review) buttons(days int) [][]telegram.InlineButton {
	if r.Signature == "" {
		return [][]telegram.InlineButton{{{Text: "解除本次禁言", Data: reviewRelease}}}
	}
	rows := [][]telegram.InlineButton{{
		{Text: "✅ 放行", Data: reviewAllow},
		{Text: "确认广告并尝试删除", Data: reviewSpam},
	}}
	if r.canMute && r.Until == 0 {
		rows = append(rows, []telegram.InlineButton{{Text: fmt.Sprintf("禁言 %d 天", days), Data: reviewMute}})
	}
	return rows
}

func (r *review) matchesMute(m telegram.Member) bool {
	return r != nil && r.Actor == m.User.ID && r.Until > time.Now().Unix() && m.Status == "restricted" &&
		m.IsMember && !m.CanSendMessages && m.UntilDate == r.Until
}

func (b *Bot) openReview(ctx context.Context, m *telegram.Message, ev guard.Event, d guard.Decision, previous *review) error {
	pending := b.reviews[ev.ChatID]
	if b.cfg.ReviewMode != "buttons" && b.cfg.ReviewMode != "hold" {
		return nil
	}
	short := 0
	for _, r := range pending {
		if r == previous {
			continue
		}
		if r.Actor == ev.Actor {
			return nil
		}
		if r.Until == 0 {
			short++
		}
	}
	if short >= maxReviews && previous == nil {
		return nil
	}
	me, target, err := b.moderationMembers(ctx, ev.ChatID, ev.Actor)
	if err != nil || (ev.Actor > 0 && target.Status != "member" && !previous.matchesMute(target)) || !fresh(ev.Time) {
		return err
	}
	r := &review{
		chat: ev.ChatID, Original: ev.ID, Actor: ev.Actor,
		Sent: m.Date, Edited: m.EditDate, Signature: guard.Signature(ev),
		canMute: ev.Actor > 0 && m.Chat.Type == "supergroup" && me.CanRestrictMembers &&
			(b.cfg.Mode == "mute" || b.cfg.Mode == "ban"),
	}
	if previous.matchesMute(target) {
		r.Until = previous.Until
	} else if previous != nil && previous.Until != 0 {
		r.canMute = false
	}
	autoHold := b.cfg.ReviewMode == "hold" && r.canMute && r.Until == 0
	r.canMute = r.canMute && b.cfg.ReviewMode == "buttons"
	r.Card, err = b.api.SendReview(ctx, r.chat, r.Original, m.MessageThreadID, r.prompt(d), r.buttons(b.cfg.ReviewDays))
	if err != nil {
		return err
	}
	if r.Card <= 0 {
		return errors.New("missing review card")
	}
	r.expires = time.Now().Add(10 * time.Minute).Unix()
	pending[r.Original] = r
	if previous != nil && previous.Until != 0 {
		if r.Until != 0 {
			r.expires = r.Until
		}
		if err := b.saveHolds(r.chat); err != nil {
			pending[r.Original] = previous
			return err
		}
		return b.api.EditReview(ctx, previous.chat, previous.Card, "原消息已编辑，请使用新卡片。", nil)
	}
	if autoHold {
		// Sending the card can take several seconds. Check again before restricting.
		me, target, err = b.moderationMembers(ctx, r.chat, r.Actor)
		if err != nil || !me.CanRestrictMembers || target.Status != "member" || !fresh(ev.Time) {
			return err
		}
		_, err = b.muteForReview(ctx, r, d)
	}
	return err
}

func (r *review) prompt(d guard.Decision) string {
	reasons := strings.Join(d.Reasons, "、")
	if reasons == "" {
		reasons = "可疑内容"
	}
	text := fmt.Sprintf("请管理员复核消息 %d\n依据：%s", r.Original, reasons)
	if r.Until > time.Now().Unix() {
		text += "\n挂起至 " + time.Unix(r.Until, 0).UTC().Format("2006-01-02 15:04 UTC") + "，放行可提前解除。"
	} else {
		text += "\n未禁言的卡片 10 分钟内有效。"
	}
	return text
}

func (b *Bot) muteForReview(ctx context.Context, r *review, d guard.Decision) (string, error) {
	if r.Sent <= 0 {
		return "无法核实原消息时间，未禁言。", errors.New("missing original message date")
	}
	until := time.Now().Add(time.Duration(b.cfg.ReviewDays) * 24 * time.Hour).Unix()
	// Record the deadline before asking Telegram to impose a long restriction.
	r.Until = until
	if err := b.saveHolds(r.chat); err != nil {
		r.Until = 0
		return "无法保存挂起记录，未禁言。", err
	}
	if err := b.api.Mute(ctx, r.chat, r.Actor, until); err != nil {
		var apiErr *telegram.APIError
		if !errors.As(err, &apiErr) || apiErr.Code >= 500 {
			// A lost response may hide a successful restriction. Keep the release path.
			r.expires = until
			status := "禁言结果未知，请检查成员状态。"
			return status, errors.Join(err, b.api.EditReview(ctx, r.chat, r.Card, status, r.buttons(b.cfg.ReviewDays)))
		}
		r.Until = 0
		return "禁言未确认，请检查成员状态。", errors.Join(err, b.saveHolds(r.chat))
	}
	r.expires = until
	slog.Info("review mute", "chat", r.chat, "message", r.Original, "until", until)
	status := fmt.Sprintf("已禁言 %d 天，放行可提前解除。", b.cfg.ReviewDays)
	return status, b.api.EditReview(ctx, r.chat, r.Card, r.prompt(d), r.buttons(b.cfg.ReviewDays))
}

func (b *Bot) closeReview(ctx context.Context, r *review, status string) error {
	delete(b.reviews[r.chat], r.Original)
	var err error
	if r.Until != 0 {
		err = b.saveHolds(r.chat)
	}
	return errors.Join(err, b.api.EditReview(ctx, r.chat, r.Card, status, nil))
}

func (b *Bot) expireReviews(ctx context.Context, now int64) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for chat, pending := range b.reviews {
		changed := false
		for id, r := range pending {
			if now < r.expires {
				continue
			}
			delete(pending, id)
			changed = changed || r.Until != 0
			if err := b.api.EditReview(ctx, chat, r.Card, "复核已过期，未作判定。", nil); err != nil {
				slog.Warn("review expiry", "chat", chat, "message", id, "error", err)
			}
		}
		if changed {
			if err := b.saveHolds(chat); err != nil {
				slog.Warn("review cleanup", "chat", chat, "error", err)
			}
		}
	}
}

func (b *Bot) findReview(q *telegram.CallbackQuery) *review {
	m := q.Message
	if m == nil || m.Date <= 0 || m.From == nil || m.From.ID != b.self.ID || !m.From.IsBot ||
		(m.Chat.Type != "supergroup" && m.Chat.Type != "group") || q.From.IsBot || q.From.ID <= 0 || q.ID == "" {
		return nil
	}
	for _, r := range b.reviews[m.Chat.ID] {
		if r.Card == m.MessageID {
			return r
		}
	}
	return nil
}

func (b *Bot) callback(ctx context.Context, q *telegram.CallbackQuery, tail []telegram.Update) (string, error) {
	r := b.findReview(q)
	if r == nil || time.Now().Unix() >= r.expires || superseded(&telegram.Message{Chat: q.Message.Chat, MessageID: r.Original}, tail) {
		return "复核已结束或失效。", nil
	}
	switch q.Data {
	case reviewAllow, reviewSpam, reviewRelease:
	case reviewMute:
		if !r.canMute || r.Until != 0 {
			return "这张卡片不能再次禁言。", nil
		}
	default:
		return "无效操作。", nil
	}
	admin, err := b.api.Member(ctx, r.chat, q.From.ID)
	if err != nil || !canReview(admin, q.From.ID) {
		return "仅群主或有删除权限的管理员可复核。", err
	}
	if original := q.Message.ReplyToMessage; original != nil && r.Signature != "" &&
		(original.Chat.ID != r.chat || original.MessageID != r.Original || original.EditDate != r.Edited) {
		return "原消息已变化，请核实后使用管理命令。", nil
	}
	return b.decideReview(ctx, r, admin, q.Data)
}

func (b *Bot) decideReview(ctx context.Context, r *review, admin telegram.Member, action string) (string, error) {
	engine := b.engines[r.chat]
	d, ok := engine.Lookup(r.Original)
	if r.Until == 0 && (!ok || d.Action != guard.Review) {
		return "复核记录已失效。", b.closeReview(ctx, r, "复核记录已失效。")
	}
	if (r.Signature == "") != (action == reviewRelease) {
		return "原消息已变化，旧按钮失效。", nil
	}
	me, target, err := b.moderationMembers(ctx, r.chat, r.Actor)
	if err != nil {
		return "无法核实权限或成员身份，请稍后重试。", err
	}
	held := r.matchesMute(target)
	if r.Actor > 0 && target.Status != "member" && !held {
		return "成员身份或限制已变化，未执行操作。", nil
	}
	if time.Now().Unix() >= r.expires {
		return "复核已过期。", nil
	}
	if action == reviewMute || ((action == reviewAllow || action == reviewRelease) && held) {
		if !me.CanRestrictMembers || !(admin.Status == "creator" || admin.CanRestrictMembers) {
			return "管理员和机器人都需要限制成员权限。", nil
		}
	}

	status := "已放行。"
	switch action {
	case reviewMute:
		return b.muteForReview(ctx, r, d)
	case reviewAllow, reviewRelease:
		if held {
			if err := b.api.Unmute(ctx, r.chat, r.Actor); err != nil {
				return "解除禁言未确认，请检查成员状态。", err
			}
			status = "已放行并解除本次禁言。"
		}
		if action == reviewRelease {
			return status, b.closeReview(ctx, r, status)
		}
	case reviewSpam:
		if time.Now().Unix()-r.Sent >= 48*60*60 {
			status = "已确认广告，原消息已过 48 小时，请管理员手动删除。"
		} else if err := b.api.Delete(ctx, r.chat, r.Original); err != nil {
			return "删除未确认，请检查原消息。", err
		} else {
			status = "已确认广告并删除原消息。"
		}
	case "/adspam":
		status = "已标记广告，原消息保留。"
	default:
		return "无效操作。", nil
	}
	if held && action != reviewAllow {
		status += "本次禁言到期自动解除。"
	}
	slog.Info("review decision", "chat", r.chat, "message", r.Original, "action", action)
	err = engine.CorrectSignature(r.Signature, action != reviewAllow)
	if err != nil {
		status += "纠错未保存，请检查存储。"
	}
	return status, errors.Join(err, b.closeReview(ctx, r, status))
}
