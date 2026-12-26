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
	me, err = b.api.Member(ctx, chat, b.self.ID)
	if err != nil {
		return me, target, err
	}
	if me.User.ID != b.self.ID || me.Status != "administrator" || !me.CanDeleteMessages {
		return me, target, errors.New("bot lacks delete permission")
	}
	if actor > 0 {
		target, err = b.api.Member(ctx, chat, actor)
		if err == nil && (target.User.ID != actor || target.User.IsBot) {
			err = errors.New("unexpected member identity")
		}
	}
	return me, target, err
}

func (b *Bot) enforce(ctx context.Context, ev guard.Event, kind string, d guard.Decision, engine *guard.Engine, previous *review) error {
	me, target, err := b.moderationMembers(ctx, ev.ChatID, ev.Actor)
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
	if target.Status == "restricted" {
		return nil
	}
	engine.ConfirmDeletion(ev.ID)
	if !d.CanEscalate || ev.Actor <= 0 || kind != "supergroup" || !me.CanRestrictMembers {
		return nil
	}
	if b.cfg.Mode == "ban" && d.Action == guard.Ban {
		if err = b.api.Ban(ctx, ev.ChatID, ev.Actor); err != nil {
			return fmt.Errorf("ban: %w", err)
		}
		slog.Info("banned", "chat", ev.ChatID, "message", ev.ID)
	} else if (b.cfg.Mode == "mute" || b.cfg.Mode == "ban") && (d.Action == guard.Mute || d.Action == guard.Ban) {
		if err = b.api.Mute(ctx, ev.ChatID, ev.Actor, time.Now().Add(5*time.Minute).Unix()); err != nil {
			return fmt.Errorf("mute: %w", err)
		}
		slog.Info("muted", "chat", ev.ChatID, "message", ev.ID)
	}
	return nil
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
	if name == "/adstatus" {
		return send(fmt.Sprintf("模式 %s，复核 %s，挂起 %d 天，模型 %t，图片 %t，简介 %t", b.cfg.Mode, b.cfg.ReviewMode, b.cfg.ReviewDays, b.cfg.Chats[m.Chat.ID], b.cfg.ScanImages, b.cfg.ScanBio))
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
	if r := b.reviews[m.Chat.ID][id]; name != "/adwhy" && r != nil && time.Now().Unix() < r.expires {
		if name == "/adham" {
			name = reviewAllow
			if r.Signature == "" {
				name = reviewRelease
			}
		}
		status, err := b.decideReview(ctx, r, admin, name)
		return true, errors.Join(err, b.api.Send(ctx, m.Chat.ID, status))
	}
	d, ok := engine.Lookup(id)
	if !ok {
		return send("找不到该消息，请在近期记录过期前操作。")
	}
	if name == "/adwhy" {
		return send(fmt.Sprintf("消息 %d 建议 %s，模型分 %.3f，依据 %s", id, d.Action, d.Score, strings.Join(d.Reasons, "、")))
	}
	if err := engine.Correct(id, name == "/adspam"); err != nil {
		return true, err
	}
	slog.Info("corrected", "chat", m.Chat.ID, "message", id, "label", name)
	return send(fmt.Sprintf("已记录 %d 的纠错。仅适用于本群同一发送者和相同内容。已执行的处罚需人工处理。", id))
}
