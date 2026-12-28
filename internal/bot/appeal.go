package bot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"adguardbot/internal/telegram"
)

const (
	appealOpen  = "appeal:open"
	appealAllow = "appeal:allow"
	appealDeny  = "appeal:deny"
)

func appealButtons() [][]telegram.InlineButton {
	return [][]telegram.InlineButton{{{Text: "申诉", Data: appealOpen}}}
}

func (b *Bot) appeal(ctx context.Context, q *telegram.CallbackQuery) (string, error) {
	chat := q.Message.Chat.ID
	for id, v := range b.violations[chat] {
		if v.Card == 0 || v.Card != q.Message.MessageID {
			continue
		}
		if q.Data == appealOpen {
			if q.From.ID != v.Actor || v.Appeal != "" {
				return "仅限当事人申诉一次。", nil
			}
			v.Appeal = "pending"
			if err := b.saveViolation(chat, id, v); err != nil {
				return "申诉未保存，请重试。", err
			}
			action := "警告"
			if v.Action == "mute" {
				action = "禁言"
			}
			text := fmt.Sprintf("成员 %d 已对消息 %d 的%s提出申诉，请管理员复核。", v.Actor, id, action)
			buttons := [][]telegram.InlineButton{{{Text: "通过申诉", Data: appealAllow}, {Text: "驳回申诉", Data: appealDeny}}}
			if err := b.api.EditReview(ctx, chat, v.Card, text, buttons); err != nil {
				v.Appeal = ""
				return "申诉提交失败，请重试。", errors.Join(err, b.saveViolation(chat, id, v))
			}
			return "申诉已提交，等待管理员复核。", nil
		}
		if v.Appeal != "pending" || q.From.ID == v.Actor {
			return "没有可处理的申诉。", nil
		}
		admin, err := b.api.Member(ctx, chat, q.From.ID)
		if err != nil || !canReview(admin, q.From.ID) {
			return "仅群主或有删除权限的管理员可复核。", err
		}
		if q.Data == appealAllow {
			return b.revoke(ctx, chat, id, v, admin)
		}
		if q.Data == appealDeny {
			v.Appeal = "denied"
			if err := b.saveViolation(chat, id, v); err != nil {
				return "处理结果未保存，请重试。", err
			}
			status := fmt.Sprintf("消息 %d 的申诉已驳回，维持原处罚。", id)
			return status, b.api.EditReview(ctx, chat, v.Card, status, nil)
		}
	}
	return "申诉记录已失效。", nil
}

func (b *Bot) revoke(ctx context.Context, chat, id int64, v violation, admin telegram.Member) (string, error) {
	if v.Appeal == "revoked" || admin.User.ID == v.Actor {
		return "该记录无法撤销。", nil
	}
	status := fmt.Sprintf("已撤销消息 %d 的违规记录。", id)
	if v.Until > time.Now().Unix() {
		me, target, err := b.moderationMembers(ctx, chat, v.Actor)
		if err != nil {
			return "无法核实成员状态，请稍后重试。", err
		}
		if matchesMute(v.Actor, v.Until, target) {
			if !me.CanRestrictMembers || !canRestrict(admin) {
				return "管理员和机器人都需要限制成员权限。", nil
			}
			if err := b.api.Unmute(ctx, chat, v.Actor); err != nil {
				return "解除禁言未确认，请核实后重试。", err
			}
			status += "已解除本次禁言。"
		} else if target.Status != "member" {
			status += "成员限制已变化，未修改当前限制。"
		}
	}
	if v.Action == "ban" {
		status += "请管理员手动核实封禁状态。"
	}
	v.Appeal = "revoked"
	if err := b.saveViolation(chat, id, v); err != nil {
		return "撤销记录未保存，请重试。", err
	}
	err := b.engines[chat].CorrectSignature(v.Signature, false)
	if err != nil {
		status += "纠错未保存，请检查存储。"
	}
	if v.Card != 0 {
		err = errors.Join(err, b.api.EditReview(ctx, chat, v.Card, status, nil))
	}
	return status, err
}
