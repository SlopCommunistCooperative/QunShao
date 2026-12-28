package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"adguardbot/internal/telegram"
)

func (r joinReport) kind() string {
	switch {
	case r.quick && r.batch:
		return "批量入群与秒退"
	case r.quick:
		return "入群秒退"
	case r.batch:
		return "多账号批量入群"
	case r.risk:
		return "入群资料疑似广告"
	default:
		return "成员入群"
	}
}

func (r joinReport) summary(msg int64, debug bool) string {
	title := r.kind()
	if msg > 0 {
		title += fmt.Sprintf(" · 系统消息 %d", msg)
	}
	if r.batch {
		title += fmt.Sprintf("\n60 秒内 %d 个不同账号入群，%d 个资料可疑，%d 个秒退。", r.stats.total, r.stats.suspicious, r.stats.quick)
	}
	text := title + "\n依据：" + strings.Join(r.reasons, "、")
	switch {
	case debug && len(r.cleanup) > 0:
		text += fmt.Sprintf("\n模拟清理 %d 条入退群提示。", len(r.cleanup))
	case r.risk:
		text += "\n请管理员核查新成员资料。"
	default:
		text += "\n仅记录入退群行为，不认定为广告。"
	}
	if debug {
		text = "调试 · " + text + "\n未执行处置。"
	}
	return text
}

func (b *Bot) handleJoinReport(ctx context.Context, chat, at, msg int64, r joinReport, newEvent bool) error {
	debug := b.cfg.Mode == "debug"
	if debug || r.risk || r.batch || r.quick {
		slog.Info("membership decision", "chat", chat, "message", msg, "kind", r.kind(), "new_event", newEvent,
			"joined", r.stats.total, "suspicious", r.stats.suspicious, "quick", r.stats.quick, "cleanup", len(r.cleanup), "reasons", r.reasons)
	}
	if !fresh(at) {
		return nil
	}
	if b.cfg.canModerate() && len(r.cleanup) > 0 {
		return b.cleanMembership(ctx, chat, at, r.cleanup)
	}
	w := b.joins[chat]
	if debug {
		for id, actors := range r.cleanup {
			w.markCleared(id, actors)
		}
	}
	if !newEvent || b.cfg.Mode == "observe" {
		return nil
	}
	if !r.risk && !(debug && (r.quick || r.batch)) {
		return nil
	}
	if b.cfg.ReviewMode == "off" && len(r.cleanup) == 0 {
		return nil
	}
	if w.lastAlert == nil {
		w.lastAlert = make(map[string]int64)
	}
	kind := r.kind()
	if r.risk {
		kind += "/risk"
	}
	now := time.Now().Unix()
	if now-w.lastAlert[kind] < 20 {
		return nil
	}
	w.lastAlert[kind] = now
	text := r.summary(msg, debug)
	if msg != 0 {
		_, err := b.api.SendReview(ctx, chat, msg, 0, text, nil)
		var apiErr *telegram.APIError
		if !errors.As(err, &apiErr) || apiErr.Code != 400 {
			return err
		}
	}
	return b.api.Send(ctx, chat, text)
}

func (w *joinWindow) markCleared(message int64, actors []int64) {
	for _, actor := range actors {
		if p := w.people[actor]; p != nil && p.message == message {
			p.cleared = true
		}
	}
}

func (b *Bot) cleanMembership(ctx context.Context, chat, at int64, cleanup map[int64][]int64) error {
	me, err := b.api.Member(ctx, chat, b.self.ID)
	if err != nil {
		return err
	}
	if me.User.ID != b.self.ID || me.Status != "administrator" || !me.CanDeleteMessages {
		return nil
	}
	eligible := map[int64]bool{}
	ids := make([]int64, 0, len(cleanup))
	for id := range cleanup {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var failures error
	for _, id := range ids {
		ok := true
		for _, actor := range cleanup[id] {
			if _, checked := eligible[actor]; !checked {
				target, err := b.api.Member(ctx, chat, actor)
				if err != nil {
					return errors.Join(failures, err)
				}
				eligible[actor] = target.User.ID == actor && !target.User.IsBot && (target.Status == "member" || target.Status == "left")
			}
			ok = ok && eligible[actor]
		}
		if !ok || !fresh(at) {
			continue
		}
		if err := b.api.Delete(ctx, chat, id); err != nil {
			failures = errors.Join(failures, err)
			if telegram.RetryAfter(err) > 0 {
				break
			}
			continue
		}
		b.joins[chat].markCleared(id, cleanup[id])
		slog.Info("membership notice deleted", "chat", chat, "message", id)
	}
	return failures
}
