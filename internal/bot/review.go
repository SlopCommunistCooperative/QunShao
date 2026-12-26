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
	reviewAllow = "review:allow"
	reviewSpam  = "review:spam"
	reviewMute  = "review:mute"
	maxReviews  = 16
)

// The poll loop owns all reviews. Callback data never identifies a target.
type review struct {
	chat, original, actor, card int64
	expires, until              int64
	canMute                     bool
}

func (r *review) buttons() [][]telegram.InlineButton {
	rows := [][]telegram.InlineButton{{
		{Text: "✅ 放行", Data: reviewAllow},
		{Text: "确认广告并删除", Data: reviewSpam},
	}}
	if r.canMute && r.until == 0 {
		rows = append(rows, []telegram.InlineButton{{Text: "禁言 5 分钟", Data: reviewMute}})
	}
	return rows
}

func (r *review) matchesMute(m telegram.Member) bool {
	return r != nil && r.actor == m.User.ID && r.until > time.Now().Unix() && m.Status == "restricted" &&
		m.IsMember && !m.CanSendMessages && m.UntilDate == r.until
}

func (b *Bot) openReview(ctx context.Context, m *telegram.Message, ev guard.Event, d guard.Decision, previous *review) error {
	pending := b.reviews[ev.ChatID]
	if (b.cfg.ReviewMode != "buttons" && b.cfg.ReviewMode != "hold") || len(pending) >= maxReviews {
		return nil
	}
	for _, r := range pending {
		if r.actor == ev.Actor {
			return nil
		}
	}
	me, target, err := b.moderationMembers(ctx, ev.ChatID, ev.Actor)
	if err != nil || (ev.Actor > 0 && target.Status != "member" && !previous.matchesMute(target)) || !fresh(ev.Time) {
		return err
	}
	r := &review{
		chat: ev.ChatID, original: ev.ID, actor: ev.Actor,
		canMute: ev.Actor > 0 && m.Chat.Type == "supergroup" && me.CanRestrictMembers &&
			(b.cfg.Mode == "mute" || b.cfg.Mode == "ban"),
	}
	if previous.matchesMute(target) {
		r.until = previous.until
	} else if previous != nil && previous.until != 0 {
		r.canMute = false
	}
	r.card, err = b.api.SendReview(ctx, r.chat, r.original, m.MessageThreadID, r.prompt(d), r.buttons())
	if err != nil {
		return err
	}
	if r.card <= 0 {
		return errors.New("missing review card")
	}
	r.expires = time.Now().Add(10 * time.Minute).Unix()
	pending[r.original] = r
	if b.cfg.ReviewMode == "hold" && r.canMute && r.until == 0 {
		// Sending the card can take several seconds. Check again before restricting.
		me, target, err = b.moderationMembers(ctx, r.chat, r.actor)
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
	text := fmt.Sprintf("请管理员复核这条消息 · 10 分钟内有效\n依据：%s", reasons)
	if r.until > time.Now().Unix() {
		text += "\n临时禁言至 " + time.Unix(r.until, 0).UTC().Format("15:04:05 UTC") + "，放行可提前解除。"
	}
	return text
}

func (b *Bot) muteForReview(ctx context.Context, r *review, d guard.Decision) (string, error) {
	until := time.Now().Add(5 * time.Minute).Unix()
	if err := b.api.Mute(ctx, r.chat, r.actor, until); err != nil {
		return "禁言未确认，请检查成员状态。", err
	}
	r.until = until
	r.expires = time.Now().Add(10 * time.Minute).Unix()
	slog.Info("review mute", "chat", r.chat, "message", r.original, "until", until)
	status := "已禁言 5 分钟，放行可提前解除。"
	return status, b.api.EditReview(ctx, r.chat, r.card, r.prompt(d), r.buttons())
}

func (b *Bot) closeReview(ctx context.Context, r *review, status string) error {
	delete(b.reviews[r.chat], r.original)
	return b.api.EditReview(ctx, r.chat, r.card, status, nil)
}

func (b *Bot) expireReviews(ctx context.Context, now int64) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for _, pending := range b.reviews {
		for _, r := range pending {
			if now >= r.expires {
				if err := b.closeReview(ctx, r, "复核已过期，未作判定。"); err != nil {
					slog.Warn("review expiry", "chat", r.chat, "message", r.original, "error", err)
				}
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
		if r.card == m.MessageID {
			return r
		}
	}
	return nil
}

func (b *Bot) callback(ctx context.Context, q *telegram.CallbackQuery, tail []telegram.Update) (string, error) {
	r := b.findReview(q)
	if r == nil || time.Now().Unix() >= r.expires || superseded(&telegram.Message{Chat: q.Message.Chat, MessageID: r.original}, tail) {
		return "复核已结束或失效。", nil
	}
	switch q.Data {
	case reviewAllow, reviewSpam:
	case reviewMute:
		if !r.canMute || r.until != 0 {
			return "这张卡片不能再次禁言。", nil
		}
	default:
		return "无效操作。", nil
	}
	admin, err := b.api.Member(ctx, r.chat, q.From.ID)
	if err != nil || !canReview(admin, q.From.ID) {
		return "仅群主或有删除权限的管理员可复核。", err
	}
	return b.decideReview(ctx, r, admin, q.Data)
}

func (b *Bot) decideReview(ctx context.Context, r *review, admin telegram.Member, action string) (string, error) {
	engine := b.engines[r.chat]
	d, ok := engine.Lookup(r.original)
	if !ok || d.Action != guard.Review {
		return "复核记录已失效。", b.closeReview(ctx, r, "复核记录已失效。")
	}
	me, target, err := b.moderationMembers(ctx, r.chat, r.actor)
	if err != nil {
		return "无法核实权限或成员身份，请稍后重试。", err
	}
	held := r.matchesMute(target)
	if r.actor > 0 && target.Status != "member" && !held {
		return "成员身份或限制已变化，未执行操作。", nil
	}
	if time.Now().Unix() >= r.expires {
		return "复核已过期。", nil
	}
	if action == reviewMute || (action == reviewAllow && held) {
		if !me.CanRestrictMembers || !(admin.Status == "creator" || admin.CanRestrictMembers) {
			return "管理员和机器人都需要限制成员权限。", nil
		}
	}

	status := "已放行。"
	switch action {
	case reviewMute:
		return b.muteForReview(ctx, r, d)
	case reviewAllow:
		if held {
			if err := b.api.Unmute(ctx, r.chat, r.actor); err != nil {
				return "解除禁言未确认，请检查成员状态。", err
			}
			status = "已放行并解除本次禁言。"
		}
	case reviewSpam:
		if err := b.api.Delete(ctx, r.chat, r.original); err != nil {
			return "删除未确认，请检查原消息。", err
		}
		status = "已确认广告并删除原消息。"
	case "/adspam":
		status = "已标记广告，原消息保留。"
	default:
		return "无效操作。", nil
	}
	if held && action != reviewAllow {
		status += "本次禁言到期自动解除。"
	}
	slog.Info("review decision", "chat", r.chat, "message", r.original, "action", action)
	err = engine.Correct(r.original, action != reviewAllow)
	if err != nil {
		status += "纠错未保存，请检查存储。"
	}
	return status, errors.Join(err, b.closeReview(ctx, r, status))
}
