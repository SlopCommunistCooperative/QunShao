package guard

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"adguardbot/internal/model"
)

type Button struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

type buttonSignals struct {
	target string
	reason string
}

var (
	buttonTask = regexp.MustCompile(`[验驗][证證]|解除限制|解除禁言|解禁|解锁|下载|下載|详情|詳情|查看(?:结果|結果|全文|文件|原文|内容|內容)|` +
		`继续阅读|繼續閱讀|阅读更多|阅读原文|点击查看|^(查看|继续|确认|下一步|更多|verify|details|download|readmore|continue)$`)
	buttonName  = regexp.MustCompile(`^[a-z][a-z0-9_]{2,31}$`)
	inviteCode  = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,128}$`)
	phoneNumber = regexp.MustCompile(`^[0-9]{1,15}$`)
)

// Keep the label and URL paired, even when other buttons contain stronger cues.
func inspectButtons(buttons []Button) buttonSignals {
	var best buttonSignals
	for _, b := range buttons {
		target := buttonTarget(b.URL)
		if target == "" {
			continue
		}
		task := buttonTask.MatchString(model.Normalize(visible(b.Text)))
		switch {
		case task && strings.HasPrefix(target, "invite:"):
			return buttonSignals{target, "功能按钮实际指向群邀请"}
		case task:
			best = buttonSignals{target, "功能按钮跳转到 Telegram 公开地址或应用"}
		case best.reason == "" && strings.HasPrefix(target, "invite:"):
			best = buttonSignals{target, "按钮指向群邀请"}
		case best.target == "":
			best.target = target
		}
	}
	return best
}

// Never feed invite codes or referral payloads to the text classifier.
func inspectButtonAds(buttons []Button, body *signals) Action {
	action := Allow
	var rules Engine
	for _, b := range buttons {
		raw := visible(b.URL)
		link := targetPattern.FindString(raw)
		if body.target == "" {
			body.target = link
		}
		label := rules.inspect(b.Text)
		if label.warning {
			continue
		}
		if link != "" {
			label.target = link
		}
		if label.strong() && label.target != "" || strings.HasPrefix(raw, "tg://login?token=") {
			return Delete
		}
		if label.risk || label.secret || label.suspicious() && !buttonTask.MatchString(model.Normalize(visible(b.Text))) {
			action = Review
		}
	}
	return action
}

func buttonTarget(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, ":") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return ""
	}
	q := u.Query()
	path := strings.Trim(u.Path, "/")
	switch u.Scheme {
	case "tg":
		if path != "" {
			return ""
		}
		// tg://join uses Host, tg:join uses Opaque.
		switch strings.ToLower(u.Host + u.Opaque) {
		case "join":
			return inviteTarget(q.Get("invite"))
		case "resolve":
			return accountTarget(q.Get("domain"), q.Get("appname"), q)
		}
	case "http", "https":
		host := strings.ToLower(u.Host)
		switch host {
		case "t.me", "telegram.me", "telegram.dog":
		default:
			if !strings.HasSuffix(host, ".t.me") {
				return ""
			}
			return accountTarget(strings.TrimSuffix(host, ".t.me"), path, q)
		}
		name, tail, _ := strings.Cut(path, "/")
		if strings.EqualFold(name, "joinchat") {
			return inviteTarget(tail)
		}
		if code, ok := strings.CutPrefix(path, "+"); ok && !phoneNumber.MatchString(code) {
			return inviteTarget(code)
		}
		return accountTarget(name, tail, q)
	}
	return ""
}

func inviteTarget(code string) string {
	if !inviteCode.MatchString(code) {
		return ""
	}
	return "invite:" + code
}

func accountTarget(name, app string, q url.Values) string {
	name = strings.ToLower(name)
	if !buttonName.MatchString(name) || q.Has("post") || q.Has("story") || q.Has("album") {
		return ""
	}
	switch name {
	case "www", "addemoji", "addlist", "addstickers", "addstyle", "addtheme", "auction", "auth", "boost", "call", "confirmphone", "contact",
		"giftcode", "invoice", "joinchat", "login", "nft", "oauth", "proxy", "setlanguage", "share", "socks", "web":
		return ""
	}
	target := "@" + name
	if app != "" {
		if (!q.Has("startapp") && !strings.HasSuffix(name, "bot")) || !buttonName.MatchString(strings.ToLower(app)) {
			return ""
		}
		target += "/" + app
	}
	for _, key := range []string{"startapp", "start", "startgroup"} {
		if q.Has(key) {
			// Distinguish referrals without retaining opaque payloads.
			return fmt.Sprintf("%s?%s=%x", target, key, sha256.Sum256([]byte(q.Get(key))))
		}
	}
	return target
}
