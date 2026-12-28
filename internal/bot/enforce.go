package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"adguardbot/internal/guard"
	"adguardbot/internal/telegram"
)

func (b *Bot) moderationMembers(ctx context.Context, chat, actor int64) (me, target telegram.Member, err error) {
	return b.messageMembers(ctx, chat, actor, false)
}

func (b *Bot) messageMembers(ctx context.Context, chat, actor int64, fromBot bool) (me, target telegram.Member, err error) {
	me, err = b.api.Member(ctx, chat, b.self.ID)
	if err != nil {
		return me, target, err
	}
	if me.User.ID != b.self.ID || me.Status != "administrator" || !me.CanDeleteMessages {
		return me, target, errors.New("bot lacks delete permission")
	}
	if actor > 0 {
		target, err = b.api.Member(ctx, chat, actor)
		if err == nil && (target.User.ID != actor || target.User.IsBot != fromBot || (fromBot && (actor == b.self.ID || b.cfg.BotAllowlist[actor]))) {
			err = errors.New("unexpected member identity")
		}
	}
	return me, target, err
}

func (b *Bot) enforce(ctx context.Context, ev guard.Event, m *telegram.Message, d guard.Decision, previous *review) error {
	me, target, err := b.messageMembers(ctx, ev.ChatID, ev.Actor, ev.SentByBot())
	if err != nil {
		return err
	}
	if ev.Actor > 0 && target.Status != "member" && !previous.matchesMute(target) {
		slog.Info("protected or inactive sender", "chat", ev.ChatID, "message", ev.ID)
		return nil
	}
	if !fresh(ev.Time) {
		return nil
	}
	if err = b.api.Delete(ctx, ev.ChatID, ev.ID); err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	slog.Info("deleted", "chat", ev.ChatID, "message", ev.ID)
	if target.User.IsBot || target.Status == "restricted" || !d.CanEscalate || ev.Actor <= 0 {
		return nil
	}
	r := &review{chat: ev.ChatID, Actor: ev.Actor, Original: ev.ID, Thread: m.MessageThreadID, Signature: guard.Signature(ev)}
	_, err = b.penalize(ctx, r, b.penalty(ev.ChatID, ev.Actor, m.Chat.Type, me), false)
	return err
}

func canReview(admin telegram.Member, id int64) bool {
	return id > 0 && admin.User.ID == id && !admin.User.IsBot &&
		(admin.Status == "creator" || admin.Status == "administrator" && admin.CanDeleteMessages)
}

func (b *Bot) command(ctx context.Context, m *telegram.Message, engine *guard.Engine) (bool, error) {
	fields := strings.Fields(m.Text)
	name, to, tagged := strings.Cut(fields[0], "@")
	if tagged && !strings.EqualFold(to, b.self.Username) {
		return false, nil
	}
	switch name {
	case "/adham", "/adspam", "/adwhy", "/adstatus":
	default:
		return false, nil
	}
	admin, err := b.api.Member(ctx, m.Chat.ID, m.From.ID)
	if err != nil {
		return false, err
	}
	if !canReview(admin, m.From.ID) {
		return false, nil
	}
	send := func(s string) (bool, error) { return true, b.api.Send(ctx, m.Chat.ID, s) }
	if b.cfg.Mode == "debug" && (name == "/adspam" || name == "/adham") {
		return send("调试模式只读，未修改纠错或违规记录。")
	}
	if name == "/adstatus" {
		reviewMode := b.cfg.ReviewMode
		if (b.cfg.Mode == "mute" || b.cfg.Mode == "ban") && m.Chat.Type == "supergroup" {
			switch reviewMode {
			case "hold":
				reviewMode += fmt.Sprintf("（低置信度仅发卡，中、高置信度分别禁言 %d、%d 分钟）", mediumHold/time.Minute, highHold/time.Minute)
			case "buttons":
				reviewMode += fmt.Sprintf("（手动禁言 %d 天）", b.cfg.ReviewDays)
			}
		}
		return send(fmt.Sprintf("模式 %s，复核 %s，模型 %t，图片 %t，简介 %t", b.cfg.Mode, reviewMode, b.cfg.Chats[m.Chat.ID], b.cfg.ScanImages, b.cfg.ScanBio))
	}
	var id int64
	if len(fields) == 2 {
		id, _ = strconv.ParseInt(fields[1], 10, 64)
	} else if len(fields) == 1 && m.ReplyToMessage != nil && m.ReplyToMessage.Chat.ID == m.Chat.ID {
		id = m.ReplyToMessage.MessageID
	}
	if id <= 0 {
		return send("请回复本群消息，或在命令后填写消息编号。")
	}
	if v, exists := b.violations[m.Chat.ID][id]; exists && name != "/adwhy" && b.cfg.canModerate() {
		if name == "/adspam" {
			return send("该消息已处理，不重复计次。")
		}
		status, err := b.revoke(ctx, m.Chat.ID, id, v, admin)
		return true, errors.Join(err, b.api.Send(ctx, m.Chat.ID, status))
	}
	if r := b.reviews[m.Chat.ID][id]; name != "/adwhy" && r != nil && time.Now().Unix() < r.expires {
		if name == "/adham" {
			name = reviewAllow
			if r.Signature == "" {
				name = reviewRelease
			}
		}
		status, err := b.decideReview(ctx, r, admin, name, m.Chat.Type)
		return true, errors.Join(err, b.api.Send(ctx, m.Chat.ID, status))
	}
	d, ok := engine.Lookup(id)
	if !ok {
		return send("找不到该消息，请在近期记录过期前操作。")
	}
	if name == "/adwhy" {
		if b.cfg.Mode == "debug" {
			return send(b.debugExplanation(m.Chat, id, d))
		}
		text := fmt.Sprintf("消息 %d 建议 %s，模型分 %.3f，依据 %s", id, d.Action, d.Score, strings.Join(d.Reasons, "、"))
		if d.Action == guard.Review {
			level, _ := reviewPolicy(d.Confidence)
			text += "，广告置信度：" + level
		}
		return send(text)
	}
	if name == "/adspam" && b.cfg.canModerate() {
		actor, signature, found := engine.Subject(id)
		if found && actor > 0 && actor != d.BotID {
			me, target, err := b.moderationMembers(ctx, m.Chat.ID, actor)
			if err != nil || target.Status != "member" {
				return true, errors.Join(err, b.api.Send(ctx, m.Chat.ID, "无法确认普通成员身份，未执行操作。"))
			}
			action := b.penalty(m.Chat.ID, actor, m.Chat.Type, me)
			if action != "warn" && !canRestrict(admin) {
				return send("需要限制成员权限。")
			}
			r := &review{chat: m.Chat.ID, Actor: actor, Original: id, Thread: m.MessageThreadID, Signature: signature}
			status, err := b.penalize(ctx, r, action, false)
			return true, errors.Join(err, engine.Correct(id, true), b.api.Send(ctx, m.Chat.ID, "已标记广告，原消息保留。"+status))
		}
	}
	if err := engine.Correct(id, name == "/adspam"); err != nil {
		return true, err
	}
	slog.Info("corrected", "chat", m.Chat.ID, "message", id, "label", name)
	return send(fmt.Sprintf("已记录 %d 的纠错。仅适用于本群同一发送者和相同内容。已执行的处罚需人工处理。", id))
}
