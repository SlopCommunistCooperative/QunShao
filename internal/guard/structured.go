package guard

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	postURL      = regexp.MustCompile(`(?i)^(?:https?://)?(?:(?:www|mobile)\.)?(?:x|twitter)\.com/(?:[a-z0-9_]{1,15}|i/web)/status/[0-9]{1,20}(?:/(?:photo|video)/[1-4])?/?(?:\?[st]=[a-z0-9_-]+(?:&[st]=[a-z0-9_-]+)*)?$`)
	commitHeader = regexp.MustCompile(`^(?:🔨\s*)?([1-9][0-9]{0,2}) new commits? to ([a-zA-Z0-9_.-]+):\S+:$`)
	commitLine   = regexp.MustCompile(`^([a-f0-9]{7,40}): (.+ by \S+)$`)
	compareURL   = regexp.MustCompile(`^(https://github\.com/[a-zA-Z0-9_.-]+/([a-zA-Z0-9_.-]+)/)compare/[0-9a-f]{7,40}\.\.\.[0-9a-f]{7,40}$`)
	commitPath   = regexp.MustCompile(`^commit/([0-9a-f]{40})$`)
	issuePath    = regexp.MustCompile(`^(?:pull|issues)/[1-9][0-9]*$`)
)

// Keep hidden destinations. Telegram also reports visible URLs as entities.
func messageBody(ev Event) string {
	if len(ev.Links) == 0 && ev.OCR == "" && len(ev.QR) == 0 {
		return strings.TrimSpace(ev.Text)
	}
	var body strings.Builder
	body.WriteString(ev.Text)
	for _, link := range ev.Links {
		if link != "" && !strings.Contains(ev.Text, link) {
			body.WriteByte('\n')
			body.WriteString(link)
		}
	}
	if ev.OCR != "" {
		body.WriteByte('\n')
		body.WriteString(ev.OCR)
	}
	for _, qr := range ev.QR {
		body.WriteByte('\n')
		body.WriteString(qr)
	}
	return strings.TrimSpace(body.String())
}

// Rules always see the original text, entity targets and media.
func (e *Engine) inspectBody(ev Event) signals {
	text := messageBody(ev)
	plain := strings.TrimSpace(ev.Text)
	textOnly := ev.OCR == "" && len(ev.QR) == 0
	if len(plain) >= len("x.com/a/status/1") && postURL.MatchString(plain) {
		if len(ev.Links) > 1 || len(ev.Links) == 1 && ev.Links[0] != plain {
			body := e.inspect(text)
			body.disguised = true
			return body
		}
		if textOnly {
			return inspectRules(text)
		}
	}
	if strings.Contains(plain, " new commit") {
		if parts := commitMessages(plain, ev.Links); e.score != nil && textOnly && parts != nil {
			return e.inspectParts(text, parts)
		}
		if header, _, _ := strings.Cut(plain, "\n"); commitHeader.MatchString(strings.TrimSpace(header)) {
			for _, link := range ev.Links {
				if buttonTarget(link) != "" {
					body := e.inspect(text)
					body.disguised = true
					return body
				}
			}
		}
		return e.inspect(text)
	}
	if e.score != nil && textOnly && strings.Contains(plain, "\n") && (ev.SentByBot() || len(plain) >= 256) {
		if parts := paragraphs(plain); len(parts) > 1 {
			return e.inspectParts(text, parts)
		}
	}
	return e.inspect(text)
}

func (e *Engine) inspectParts(text string, parts []string) signals {
	body := inspectRules(text)
	for _, part := range parts {
		body.score = max(body.score, e.score(part))
	}
	return body
}

// Keep short fragments together and never silently discard the final line.
func paragraphs(text string) []string {
	var parts []string
	start, count := 0, 0
	for i, r := range text {
		if !unicode.IsSpace(r) {
			count++
		}
		if r == '\n' && count >= 12 {
			parts = append(parts, text[start:i])
			start = i + 1
			count = 0
		}
	}
	if suffix := strings.TrimSpace(text[start:]); suffix != "" {
		parts = append(parts, suffix)
	}
	return parts
}

// Keep human text separate only when every row and link fits the digest.
func commitMessages(text string, links []string) []string {
	header, rest, ok := strings.Cut(text, "\n")
	match := commitHeader.FindStringSubmatch(strings.TrimSpace(header))
	if !ok || match == nil || targetPattern.MatchString(text) {
		return nil
	}
	count, _ := strconv.Atoi(match[1])
	parts := []string{header}
	hashes := []string{}
	for _, line := range strings.Split(rest, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		entry := commitLine.FindStringSubmatch(line)
		if entry == nil {
			return nil
		}
		hashes = append(hashes, entry[1])
		parts = append(parts, entry[2])
	}
	if len(hashes) != count || len(links) > 0 && !matchingCommits(match[2], hashes, links) {
		return nil
	}
	return parts
}

func matchingCommits(repo string, hashes, links []string) bool {
	first := compareURL.FindStringSubmatch(links[0])
	if first == nil || first[2] != repo {
		return false
	}
	for _, link := range links[1:] {
		path, ok := strings.CutPrefix(link, first[1])
		if !ok {
			return false
		}
		if issuePath.MatchString(path) {
			continue
		}
		sha := commitPath.FindStringSubmatch(path)
		if sha == nil || len(hashes) == 0 || !strings.HasPrefix(sha[1], hashes[0]) {
			return false
		}
		hashes = hashes[1:]
	}
	return len(hashes) == 0
}
