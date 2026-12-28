package bot

import (
	"context"
	"slices"
	"strings"
	"time"

	"adguardbot/internal/guard"
	"adguardbot/internal/telegram"
)

const (
	quickExitSeconds = 30
	joinSeconds      = 60
	maxArrivals      = 512
)

type arrival struct {
	id, at, left         int64
	message, exitMessage int64
	shared, cleared      bool
	signals              guard.JoinSignals
}

type joinWindow struct {
	people    map[int64]*arrival
	lastAlert map[string]int64
	bioStart  int64
	bioCount  int
}

func (w *joinWindow) expire(now int64) {
	for id, p := range w.people {
		if now-p.at > 2*joinSeconds {
			delete(w.people, id)
		}
	}
}

func (w *joinWindow) add(p *arrival) {
	if _, found := w.people[p.id]; !found && len(w.people) >= maxArrivals {
		var oldest *arrival
		for _, x := range w.people {
			if oldest == nil || x.at < oldest.at || x.at == oldest.at && x.id < oldest.id {
				oldest = x
			}
		}
		delete(w.people, oldest.id)
	}
	w.people[p.id] = p
}

func (b *Bot) joinProfile(ctx context.Context, chat int64, user telegram.User, w *joinWindow) guard.JoinSignals {
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	bio := ""
	if b.cfg.ScanBio {
		now := time.Now()
		if now.Unix()-w.bioStart >= 10 {
			w.bioStart, w.bioCount = now.Unix(), 0
		}
		if p, ok := b.profiles[profileKey{chat, user.ID}]; ok && now.Before(p.expires) {
			bio = p.bio
		} else if w.bioCount < 4 && ctx.Err() == nil {
			w.bioCount++
			bio = b.bio(ctx, chat, user.ID)
		}
	}
	return b.engines[chat].InspectJoin(name, user.Username, bio)
}

// A service message and a chat_member update can describe the same transition.
func (p *arrival) sameJoin(at, msg int64) bool {
	if msg != 0 && p.message != 0 {
		return msg == p.message
	}
	return at-p.at <= 5 && (p.left == 0 || at <= p.left)
}

func (b *Bot) trackMember(ctx context.Context, w *joinWindow, chat, at, msg int64, user telegram.User, joined, shared bool) (*arrival, bool) {
	if user.ID <= 0 || user.IsBot || user.ID == b.self.ID {
		return nil, false
	}
	p := w.people[user.ID]
	if p != nil && at < p.at {
		return nil, false
	}
	if joined {
		if p != nil && p.sameJoin(at, msg) {
			if msg == 0 || p.message != 0 {
				return nil, false
			}
			p.message, p.shared = msg, shared
			return p, false
		}
		p = &arrival{id: user.ID, at: at, message: msg, shared: shared, signals: b.joinProfile(ctx, chat, user, w)}
		w.add(p)
		return p, true
	}
	if p == nil || at-p.at > quickExitSeconds {
		return nil, false
	}
	if p.left != 0 {
		if msg == 0 || p.exitMessage != 0 || at-p.left > 5 {
			return nil, false
		}
		p.exitMessage = msg
		return p, false
	}
	p.left, p.exitMessage = at, msg
	return p, true
}

type joinStats struct {
	total, suspicious, quick int
	targets, patterns        map[string]int
}

func (w *joinWindow) stats(at int64) joinStats {
	s := joinStats{targets: map[string]int{}, patterns: map[string]int{}}
	for _, p := range w.people {
		if at < p.at || at-p.at > joinSeconds {
			continue
		}
		s.total++
		if p.left != 0 && p.left <= at {
			s.quick++
		}
		if p.signals.Decision.Action != guard.Allow {
			s.suspicious++
		}
		if t := p.signals.Target; t != "" {
			s.targets[t]++
		}
		if k := p.signals.Pattern; k != "" {
			s.patterns[k]++
		}
	}
	return s
}

func (s joinStats) coordinated(p *arrival) bool {
	return s.targets[p.signals.Target] >= 3 || s.patterns[p.signals.Pattern] >= 3
}

func (s joinStats) removable(p *arrival) bool {
	if p.signals.Decision.Action == guard.Delete {
		return true
	}
	return p.signals.VisibleAd && p.signals.Decision.Action == guard.Review && (p.left != 0 || s.coordinated(p))
}

type joinReport struct {
	stats              joinStats
	reasons            []string
	quick, batch, risk bool
	cleanup            map[int64][]int64
}

func (r *joinReport) reason(value string) {
	if !slices.Contains(r.reasons, value) {
		r.reasons = append(r.reasons, value)
	}
}

func (w *joinWindow) assess(at, msg int64, people []*arrival, joined bool, count int) joinReport {
	s := w.stats(at)
	r := joinReport{stats: s, quick: !joined, cleanup: make(map[int64][]int64)}
	all := len(people) == count && count <= 8
	var subjects []int64
	for _, p := range people {
		subjects = append(subjects, p.id)
		all = all && s.removable(p)
		if p.signals.Decision.Action != guard.Allow {
			r.risk = true
			for _, reason := range p.signals.Decision.Reasons {
				r.reason(reason)
			}
		}
		if s.coordinated(p) {
			r.batch = true
			if s.targets[p.signals.Target] >= 3 {
				r.reason("多账号使用相同联系方式")
			}
			if s.patterns[p.signals.Pattern] >= 3 {
				r.reason("多账号使用相似推广昵称")
			}
		}
		if !joined && !p.shared && !p.cleared && p.message > 0 && s.removable(p) {
			r.cleanup[p.message] = []int64{p.id}
		}
	}
	if s.suspicious >= 3 && r.risk {
		r.batch = true
		r.reason("多个可疑账号集中入群")
	}
	if !joined {
		r.reason("入群后 30 秒内主动退出")
	}
	if s.quick >= 3 && !joined {
		r.batch = true
		r.reason("多个账号入群秒退")
	}
	if s.total >= 5 && joined {
		r.batch = true
		r.reason("短时间集中入群")
	}
	if msg > 0 && all {
		r.cleanup[msg] = subjects
	} else if count > 1 && r.risk {
		r.reason("多人共用提示，保留原消息")
	}
	if joined && len(people) == 1 && s.coordinated(people[0]) {
		current := people[0].signals
		for _, p := range w.people {
			if p.message == 0 || p.cleared || p.shared || p.at > at || at-p.at > joinSeconds || !s.removable(p) {
				continue
			}
			sameTarget := s.targets[current.Target] == 3 && current.Target == p.signals.Target
			samePattern := s.patterns[current.Pattern] == 3 && current.Pattern == p.signals.Pattern
			if sameTarget || samePattern {
				r.cleanup[p.message] = []int64{p.id}
			}
		}
	}
	return r
}

func (b *Bot) membership(ctx context.Context, chat telegram.Chat, at, msg int64, users []telegram.User, joined bool) error {
	w := b.joins[chat.ID]
	if w == nil || (chat.Type != "group" && chat.Type != "supergroup") || !fresh(at) {
		return nil
	}
	w.expire(at)
	var people []*arrival
	newEvent := false
	profileCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	seen := make(map[int64]bool)
	for _, user := range users {
		if seen[user.ID] {
			continue
		}
		seen[user.ID] = true
		p, changed := b.trackMember(profileCtx, w, chat.ID, at, msg, user, joined, len(users) > 1)
		if p != nil {
			people = append(people, p)
			newEvent = newEvent || changed
		}
	}
	if len(people) == 0 {
		return nil
	}
	report := w.assess(at, msg, people, joined, len(users))
	return b.handleJoinReport(ctx, chat.ID, at, msg, report, newEvent)
}
