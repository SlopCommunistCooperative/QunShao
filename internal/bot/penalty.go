package bot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"adguardbot/internal/telegram"
)

const repeatMute = 30 * time.Minute

func (b *Bot) penalty(chat, actor int64, kind string, me telegram.Member) string {
	count := b.strikes(chat, actor)
	if count == 0 || kind != "supergroup" || !me.CanRestrictMembers {
		return "warn"
	}
	if b.cfg.Mode == "ban" && count >= 2 {
		return "ban"
	}
	if b.cfg.Mode == "mute" || b.cfg.Mode == "ban" {
		return "mute"
	}
	return "warn"
}

func canRestrict(admin telegram.Member) bool {
	return admin.Status == "creator" || admin.CanRestrictMembers
}

// Confirmations share the same message key across automatic and manual paths.
func (b *Bot) penalize(ctx context.Context, r *review, action string, held bool) (string, error) {
	if r.Actor <= 0 || b.cfg.Mode == "observe" {
		return "", nil
	}
	if _, exists := b.violations[r.chat][r.Original]; exists {
		return "该消息已处理。", nil
	}
	v := violation{Actor: r.Actor, Signature: r.Signature, Action: action}
	if action != "ban" {
		text := fmt.Sprintf("消息 %d 已确认为广告，本次给予警告。", r.Original)
		if action == "mute" {
			v.Until = time.Now().Add(repeatMute).Unix()
			text = fmt.Sprintf("消息 %d 已确认为广告，本次禁言 %d 分钟，至 %s。", r.Original, repeatMute/time.Minute, deadline(v.Until))
		}
		card, err := b.api.SendNotice(ctx, r.chat, r.Thread, r.Actor, text, appealButtons())
		if err != nil || card <= 0 {
			return "处罚提醒发送失败，本次未计入。", errors.Join(errors.New("missing penalty notice"), err)
		}
		v.Card = card
	}
	if err := b.saveViolation(r.chat, r.Original, v); err != nil {
		if v.Card != 0 {
			err = errors.Join(err, b.api.EditReview(ctx, r.chat, v.Card, "处罚记录未能保存，本次未计入。", nil))
		}
		return "处罚记录保存失败，本次未计入。", err
	}
	if action != "warn" || held {
		me, target, err := b.moderationMembers(ctx, r.chat, r.Actor)
		if err != nil || !me.CanRestrictMembers || (target.Status != "member" && !r.matchesMute(target)) {
			status := "成员身份或权限已变化，未调整限制。"
			if action == "mute" {
				err = errors.Join(err, b.api.EditReview(ctx, r.chat, v.Card, status, appealButtons()))
			}
			return status, errors.Join(errors.New("cannot verify penalty target"), err)
		}
		if action == "warn" && r.matchesMute(target) {
			if err := b.api.Unmute(ctx, r.chat, r.Actor); err != nil {
				return "已发出警告，解除临时禁言失败，请核实成员状态。", err
			}
		}
	}
	switch action {
	case "ban":
		if err := b.api.Ban(ctx, r.chat, r.Actor); err != nil {
			return "封禁未确认，请检查成员状态。", err
		}
		return "已封禁该成员。", nil
	case "mute":
		if err := b.api.Mute(ctx, r.chat, r.Actor, v.Until); err != nil {
			status := "禁言未确认，请管理员核实成员状态。"
			return status, errors.Join(err, b.api.EditReview(ctx, r.chat, v.Card, status, appealButtons()))
		}
		return fmt.Sprintf("已禁言 %d 分钟。", repeatMute/time.Minute), nil
	default:
		return "已发出警告。", nil
	}
}

func deadline(until int64) string {
	return time.Unix(until, 0).UTC().Format("2006-01-02 15:04:05 UTC")
}
