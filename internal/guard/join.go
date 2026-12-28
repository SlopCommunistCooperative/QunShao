package guard

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"adguardbot/internal/model"
)

type JoinSignals struct {
	Decision  Decision
	VisibleAd bool
	Target    string
	Pattern   string
}

var (
	joinHandle   = regexp.MustCompile(`(?:^|[^a-z0-9_./])(?:@|(?:https?://)?(?:t|telegram)\.me/)([a-z][a-z0-9_]{2,31})(?:/?$|[^a-z0-9_/])`)
	joinDigits   = regexp.MustCompile(`[0-9]+`)
	joinRedirect = regexp.MustCompile(`[看进点](?:我)?(?:主页|简介|签名|资料|头像)|扫头像|看置顶`)
)

func joinTarget(text, username, target string) string {
	if match := joinHandle.FindStringSubmatch(visible(text)); match != nil {
		if match[1] == username {
			return ""
		}
		return "@" + match[1]
	}
	if len(target) > 256 || strings.HasPrefix(target, "@") {
		return ""
	}
	return strings.Clone(target)
}

func joinNormalize(text string) string {
	return aliases.Replace(aliases.Replace(model.Normalize(visible(text))))
}

func joinPattern(text string) string {
	template := joinNormalize(text)
	if stem := strings.TrimRight(template, "abcdefghijklmnopqrstuvwxyz0123456789"); utf8.RuneCountInString(stem) >= 3 {
		template = stem
	} else if stem := strings.TrimRight(template, "0123456789"); utf8.RuneCountInString(stem) >= 3 {
		template = stem
	}
	template = joinDigits.ReplaceAllString(template, "0")
	if utf8.RuneCountInString(template) < 3 || len(template) > 256 {
		return ""
	}
	return template
}

func (e *Engine) joinField(text, username string) signals {
	s := e.inspect(text)
	if s.warning {
		return signals{}
	}
	s.target = joinTarget(text, username, s.target)
	return s
}

func (e *Engine) InspectJoin(profile, username, bio string) JoinSignals {
	username = strings.TrimPrefix(visible(username), "@")
	name, handle, about := e.joinField(profile, username), e.inspect(username), e.joinField(bio, username)
	if handle.warning {
		handle = signals{}
	}
	d := Decision{Action: Allow, Score: max(name.score, handle.score, about.score)}
	result := JoinSignals{Target: name.target}
	if result.Target == "" {
		result.Target = about.target
	}
	redirect := name.pitch && joinRedirect.MatchString(joinNormalize(profile))
	promotion := (name.ad && name.pitch) || (name.ad || name.pitch) && name.target != ""
	nameAd := name.risk || name.secret || redirect || promotion
	userAd := handle.risk || handle.secret
	result.VisibleAd = nameAd || userAd
	if nameAd {
		result.Pattern = joinPattern(profile)
		d.Reasons = append(d.Reasons, "入群昵称疑似引流")
	} else if userAd {
		result.Pattern = joinPattern(username)
	}
	if userAd {
		d.Reasons = append(d.Reasons, "入群用户名疑似引流")
	}
	if about.suspicious() {
		d.Reasons = append(d.Reasons, "入群简介疑似引流")
	}
	if d.Score >= reviewScore {
		d.Reasons = append(d.Reasons, "模型高分")
	}
	switch {
	case name.strong():
		d.Action = Delete
	case len(d.Reasons) > 0:
		d.Action, d.Confidence = Review, ReviewLow
	}
	result.Decision = d
	return result
}
