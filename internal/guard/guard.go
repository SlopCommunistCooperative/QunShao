package guard

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"
)

type Action string

const (
	Allow  Action = "allow"
	Review Action = "review"
	Delete Action = "delete"
	Mute   Action = "mute"
	Ban    Action = "ban"
)

type ReviewConfidence string

const (
	ReviewLow    ReviewConfidence = "low"
	ReviewMedium ReviewConfidence = "medium"
	ReviewHigh   ReviewConfidence = "high"
)

type Event struct {
	ChatID   int64    `json:"chat_id"`
	ID       int64    `json:"message_id"`
	Actor    int64    `json:"actor_id"`
	BotID    int64    `json:"bot_id,omitempty"`
	Time     int64    `json:"time"`
	Edited   bool     `json:"edited,omitempty"`
	Text     string   `json:"text,omitempty"`
	Links    []string `json:"links,omitempty"`
	Buttons  []Button `json:"buttons,omitempty"`
	Profile  string   `json:"profile,omitempty"`
	Username string   `json:"username,omitempty"`
	Bio      string   `json:"bio,omitempty"`
	OCR      string   `json:"ocr,omitempty"`
	QR       []string `json:"qr,omitempty"`
	Forward  string   `json:"forward,omitempty"`
	MediaKey string   `json:"media_key,omitempty"`
}

// Inline results keep the human actor. Direct messages have the bot as actor.
func (ev Event) SentByBot() bool {
	return ev.BotID > 0 && ev.BotID == ev.Actor
}

type Decision struct {
	Action      Action           `json:"action"`
	Score       float64          `json:"score"`
	Reasons     []string         `json:"reasons,omitempty"`
	Confidence  ReviewConfidence `json:"review_confidence,omitempty"`
	CanEscalate bool             `json:"-"`
	BotID       int64            `json:"bot_id,omitempty"`
}

type record struct {
	id, actor, at               int64
	signature, fragment, target string
	strike, pitch               bool
	decision                    Decision
}

type Engine struct {
	score  func(string) float64
	recent []record
	labels *Labels
}

func New(score func(string) float64, labels *Labels) *Engine {
	return &Engine{score: score, labels: labels}
}

func Signature(ev Event) string {
	fields := []any{ev.ChatID, ev.Actor, ev.Text, ev.Links, ev.Profile, ev.Username, ev.Bio, ev.OCR, ev.QR, ev.Forward, ev.MediaKey}
	if ev.BotID > 0 {
		fields = append(fields, ev.BotID)
	}
	if len(ev.Buttons) > 0 {
		fields = append(fields, ev.Buttons)
	}
	data, _ := json.Marshal(fields)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func (e *Engine) Expire(now int64) {
	e.recent = slices.DeleteFunc(e.recent, func(r record) bool { return now-r.at > 1800 })
}

func (e *Engine) Judge(ev Event) Decision {
	e.recent = slices.DeleteFunc(e.recent, func(r record) bool { return r.id == ev.ID || ev.Time-r.at > 1800 })
	if len(e.recent) >= 512 {
		e.recent = slices.Delete(e.recent, 0, 1)
	}
	r := record{id: ev.ID, actor: ev.Actor, at: ev.Time, signature: Signature(ev)}
	if spam, ok := e.labels.lookup(r.signature); ok {
		action := Allow
		if spam {
			action = Delete
		}
		r.decision = Decision{Action: action, Reasons: []string{"管理员匹配"}, CanEscalate: spam && ev.Actor > 0 && !ev.SentByBot()}
		if r.decision.CanEscalate {
			r.decision.escalate(e.history(r).strikes)
		}
	} else {
		r.decision = e.evaluate(ev, &r)
	}
	r.decision.BotID = ev.BotID
	e.recent = append(e.recent, r)
	return r.decision
}

func (e *Engine) evaluate(ev Event, r *record) Decision {
	body := e.inspectBody(ev)
	button := inspectButtons(ev.Buttons)
	buttonAction := inspectButtonAds(ev.Buttons, &body)
	profile := e.inspect(strings.TrimSpace(ev.Profile + " " + ev.Username + " " + ev.Bio))
	d := Decision{Action: Allow, Score: max(body.score, profile.score)}
	add := func(reason string) { d.Reasons = append(d.Reasons, reason) }
	if body.risk || body.ad {
		add("推广话术")
	}
	if body.secret {
		add("索要凭证或扫码验证")
	}
	if body.payment {
		add("催转私人账户")
	}
	if body.paidReply {
		add("付费或报酬话术引导私下联系")
	}
	if body.otp {
		add("索要口令或登录凭证")
	}
	if body.quoteRisk {
		add("警示或引用之外另有引导")
	}
	if body.target != "" {
		add("联系方式")
	}
	if body.score >= reviewScore {
		add("模型高分")
	}
	if ev.Edited {
		add("编辑")
	}
	if len(ev.Links) > 0 || len(ev.Buttons) > 0 {
		add("消息实体或按钮")
	}
	if body.disguised {
		add("链接目标与帖子或提交通知不符")
		d.Action = Review
	}
	if button.reason != "" {
		add(button.reason)
		d.Action = Review
	}
	if buttonAction != Allow {
		add("按钮含推广或凭证诱导")
		d.Action = Review
	}
	if len(ev.QR) > 0 {
		add("二维码")
	}
	if ev.OCR != "" {
		add("图片文字")
	}
	if ev.Forward != "" && e.inspect(ev.Forward).suspicious() {
		add("转发来源可疑")
		d.Action = Review
	}
	if profile.suspicious() {
		add("资料引流")
		d.Action = Review
	}
	if body.warning {
		add("防骗或引用语境")
		if d.Action == Review {
			d.Confidence = ReviewLow
		}
		return d
	}
	if ev.Actor < 0 && body.target != "" {
		add("频道身份附带联系方式")
		d.Action = Review
	}
	if body.suspicious() || len(ev.QR) > 0 {
		d.Action = Review
	}
	if body.risk || body.ad || body.pitch {
		r.pitch = true
	}
	if button.reason != "" {
		r.target = button.target
		r.pitch = true
	} else if len(body.target) <= 256 {
		r.target = strings.Clone(body.target)
	}
	history := e.history(*r)
	if history.shared {
		if button.reason != "" {
			add("多账号按钮指向相同目标")
		} else {
			add("多账号推广相同目标")
		}
		d.Action = Review
	}
	switch {
	case body.strong():
		d.Action = Delete
		d.CanEscalate = ev.Actor > 0 && !ev.SentByBot() && ev.OCR == "" && len(ev.QR) == 0 && body.target != "" && (body.risk || body.secret)
	case buttonAction == Delete:
		d.Action = Delete
	case profile.strong() && (profile.target != "" || body.pitch):
		add("资料含明确诱导")
		d.Action = Delete
	case history.shared && body.ad && body.target != "" && (body.pitch || body.score >= 0.85):
		d.Action = Delete
	case e.split(history.fragments, ev.Text, body, &d):
		add("分段推广")
		d.Action = Delete
	case body.target != "" && (profile.risk && !profile.warning) && (body.pitch || profile.pitch):
		add("资料与正文相互印证")
		d.Action = Delete
	default:
		if utf8.RuneCountInString(ev.Text) <= 80 {
			r.fragment = strings.Clone(ev.Text)
		}
	}
	if d.Action == Review {
		d.Confidence = body.reviewConfidence()
	}
	d.escalate(history.strikes)
	return d
}

func (d *Decision) escalate(strikes int) {
	if !d.CanEscalate || strikes == 0 {
		return
	}
	d.Action = Mute
	if strikes >= 2 {
		d.Action = Ban
	}
	d.Reasons = append(d.Reasons, "已成功处置过独立消息")
}

type contextWindow struct {
	fragments []string
	shared    bool
	strikes   int
}

func (e *Engine) history(current record) contextWindow {
	var h contextWindow
	for i := len(e.recent) - 1; i >= 0; i-- {
		prev := e.recent[i]
		delta := current.at - prev.at
		if delta < 0 {
			continue
		}
		if current.actor != prev.actor {
			if delta <= 120 && current.target != "" && current.target == prev.target && (prev.pitch || current.pitch) {
				h.shared = true
			}
			continue
		}
		if prev.strike {
			h.strikes++
		}
		if delta <= 60 && len(h.fragments) < 3 && prev.fragment != "" {
			h.fragments = append(h.fragments, prev.fragment)
		}
	}
	slices.Reverse(h.fragments)
	return h
}

func (e *Engine) split(previous []string, text string, body signals, d *Decision) bool {
	if len(previous) == 0 || len(text) > 320 || text == "" || !(body.target != "" || body.pitch || body.risk || body.ad) {
		return false
	}
	combined := e.inspect(strings.Join(previous, "") + text)
	if !combined.strong() || combined.target == "" {
		return false
	}
	d.Score = max(d.Score, combined.score)
	return true
}

func (e *Engine) ConfirmDeletion(id int64) {
	for i := range e.recent {
		r := &e.recent[i]
		if r.id == id && r.decision.CanEscalate {
			r.strike = true
			return
		}
	}
}

func (e *Engine) Lookup(id int64) (Decision, bool) {
	for _, r := range e.recent {
		if r.id == id {
			return r.decision, true
		}
	}
	return Decision{}, false
}

func (e *Engine) Subject(id int64) (actor int64, signature string, ok bool) {
	for _, r := range e.recent {
		if r.id == id {
			return r.actor, r.signature, true
		}
	}
	return 0, "", false
}
