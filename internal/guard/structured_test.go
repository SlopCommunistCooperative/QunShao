package guard

import (
	"slices"
	"strings"
	"testing"
)

const (
	post   = "https://x.com/news_demo/status/1900000000000000012"
	notice = "🔨 2 new commits to widget:main:\n\nabc0123: fix: sync labels by one\n\ndef0456: docs: update notes by two"
	repo   = "https://github.com/example/widget/"
)

func TestPostPermalinks(t *testing.T) {
	high := func(string) float64 { return .99 }
	for _, link := range []string{post, "https://mobile.twitter.com/i/web/status/9919", "https://twitter.com/demo/status/456/photo/1?t=test_a&s=20", "x.com/demo/status/321"} {
		for _, links := range [][]string{nil, {link}} {
			ev := Event{Text: link, Links: links, Actor: 42}
			if d := New(high, nil).Judge(ev); d.Action != Allow || d.Score != 0 || !slices.Contains(d.Reasons, "联系方式") {
				t.Errorf("%s => %+v", link, d)
			}
		}
	}
	for _, text := range []string{
		"https://x.com.evil.test/demo/status/12", "https://x.com@evil.test/demo/status/12",
		"https://x.com/demo", post + "/more", post + "?url=https://evil.test", post + " 配文",
		"看这里 " + post, "https://twitter.com/demo/status/invalid",
	} {
		if d := New(high, nil).Judge(Event{Text: text, Actor: 42}); d.Action == Allow || d.Score != .99 {
			t.Errorf("lost scoring for %q: %+v", text, d)
		}
	}
}

func TestCommitNoticeMatching(t *testing.T) {
	compare := repo + "compare/123cafe...def0456"
	one := repo + "commit/abc0123" + strings.Repeat("0", 33)
	two := repo + "commit/def0456" + strings.Repeat("1", 33)
	score := func(s string) float64 {
		if strings.Contains(s, "\n") || strings.Contains(s, "suspicious") {
			return .99
		}
		if strings.Contains(s, "update notes") {
			return .7
		}
		return .1
	}
	for _, links := range [][]string{nil, {compare, one, two, repo + "issues/42"}} {
		d := New(score, nil).Judge(Event{Text: notice, Links: links, Actor: 42, BotID: 42})
		if d.Action != Allow || d.Score != .7 {
			t.Fatal(d)
		}
	}
	for _, links := range [][]string{
		{compare, two, one}, {compare, one}, {compare, one, two, one},
		{compare, one, two + "?target=test"}, {compare, one, two, repo + "../issues/1"},
		{compare, one, strings.Replace(two, "widget", "other", 1)}, {strings.Replace(compare, "github.com", "github.com.evil.test", 1), one, two},
	} {
		if d := New(score, nil).Judge(Event{Text: notice, Links: links}); d.Action != Review || d.Score != .99 {
			t.Errorf("unexpected match %v: %+v", links, d)
		}
	}
	for _, text := range []string{notice + "\nother text", strings.Replace(notice, "2 new", "3 new", 1), strings.Replace(notice, "sync labels", "suspicious", 1)} {
		if d := New(score, nil).Judge(Event{Text: text}); d.Action != Review || d.Score != .99 {
			t.Fatalf("%s: %+v", text, d)
		}
	}
}

func TestStructuredMessagesKeepIndependentEvidence(t *testing.T) {
	invite := "https://t.me/+InviteFixture"
	for _, tc := range []struct {
		ev   Event
		want Action
	}{
		{Event{Text: post, Actor: -42}, Review},
		{Event{Text: post, Links: []string{invite}}, Review},
		{Event{Text: notice, Links: []string{invite}}, Review},
		{Event{Text: notice, Buttons: []Button{{Text: "查看详情", URL: invite}}}, Review},
		{Event{Text: post, QR: []string{invite}}, Review},
		{Event{Text: post, Profile: "刷单返利 @seller"}, Delete},
		{Event{Text: post, OCR: "兼职日结"}, Delete},
		{Event{Text: "刷单返现 " + post, Edited: true}, Delete},
		{Event{Text: strings.Replace(notice, "sync labels", "刷单返现", 1), Links: []string{invite}}, Delete},
	} {
		for _, score := range []func(string) float64{nil, func(string) float64 { return .05 }} {
			d := New(score, nil).Judge(tc.ev)
			if d.Action != tc.want || d.Action == Review && d.Confidence != ReviewLow {
				t.Errorf("%+v => %+v", tc.ev, d)
			}
		}
	}
}

func TestLongTextSegmentsAndHiddenLinks(t *testing.T) {
	const note = "System notification: task succeeded"
	const hidden = "https://demo.example.test/hidden"
	const visible = "https://demo.example.test/docs"
	text := note + "\n" + visible + "\n" + note
	ev := Event{Actor: 5, BotID: 5, Text: text, Links: []string{visible, hidden}}
	full := messageBody(ev)
	if strings.Count(full, visible) != 1 || !strings.Contains(full, hidden) {
		t.Fatalf("lost or duplicate destination: %q", full)
	}
	e := New(func(part string) float64 {
		if strings.Contains(part, "\n") || strings.Contains(part, "引流尾句") {
			return .98
		}
		return .08
	}, nil)
	if d := e.Judge(ev); d.Action != Allow || d.Score != .08 {
		t.Fatal(d)
	}
	ev.Text += "\n引流尾句"
	if d := e.Judge(ev); d.Action != Review || d.Score != .98 {
		t.Fatal(d)
	}
	ev.Text = note + "\n兼职\n日结"
	if d := e.Judge(ev); d.Action != Delete {
		t.Fatal(d)
	}
	ev.Text = note + "\n" + note
	ev.Links = []string{"tg://login?token=example"}
	if d := e.Judge(ev); d.Action != Delete {
		t.Fatal(d)
	}
	ev.BotID = 0
	ev.Text = strings.Repeat(note+"\n", 10) + "引流尾句"
	ev.Links = nil
	if d := e.Judge(ev); d.Action != Review || d.Score != .98 {
		t.Fatal(d)
	}
}
