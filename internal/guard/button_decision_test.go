package guard

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"adguardbot/internal/model"
)

func TestButtonDecisions(t *testing.T) {
	ml, err := model.Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		label, url, text string
		want             Action
	}{
		{"查看详情", "https://t.me/+TestFixture", "查询成功", Review},
		{"下载文件", "tg://join?invite=TestFixture", "资料已准备好", Review},
		{"继续阅读", "https://t.me/NewsGroup", "今日简报", Review},
		{"解除限制", "tg://resolve?domain=ReadBot&start=Go", "操作提示", Review},
		{"验证", "https://t.me/joinchat/TestFixture", "请勿泄露密码", Review},
		{"查看全文", "https://t.me/NewsGroup/124", "今日简报", Allow},
		{"查看详情", "https://docs.example.test/docs", "查询成功", Allow},
		{"查看详情", "", "查询成功", Allow},
		{"加群领红包", "https://t.me/+TestFixture", "查询成功", Delete},
	} {
		for _, score := range []func(string) float64{nil, ml.Score} {
			e := New(score, nil)
			d := e.Judge(Event{ID: 1, Actor: 5, Text: tc.text, Buttons: []Button{{Text: tc.label, URL: tc.url}}})
			if d.Action != tc.want || tc.want == Review && (d.Confidence != ReviewLow || d.CanEscalate) || strings.Contains(strings.Join(d.Reasons, " "), "TestFixture") {
				t.Errorf("%+v => %+v", tc, d)
			}
		}
	}
}

func TestButtonCoordination(t *testing.T) {
	for _, tc := range []struct {
		name, url     string
		actor, id, at int64
		shared        bool
	}{
		{"same invite", "tg://join?invite=TestFixture", 7, 2, 220, true},
		{"different token", "tg://join?invite=testfixture", 7, 2, 180, false},
		{"same actor", "tg://join?invite=TestFixture", 5, 2, 180, false},
		{"late", "tg://join?invite=TestFixture", 7, 2, 221, false},
		{"edited", "tg://join?invite=TestFixture", 7, 1, 150, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := New(nil, nil)
			e.Judge(Event{ID: 1, Actor: 5, Time: 100, Text: "查询成功", Buttons: []Button{{Text: "查看详情", URL: "https://t.me/+TestFixture"}}})
			d := e.Judge(Event{ID: tc.id, Actor: tc.actor, Time: tc.at, Text: "今日天气", Buttons: []Button{{Text: "继续阅读", URL: tc.url}}})
			if d.Action != Review || d.CanEscalate || slices.Contains(d.Reasons, "多账号按钮指向相同目标") != tc.shared {
				t.Fatal(d)
			}
		})
	}
}

func TestButtonCorrections(t *testing.T) {
	labels, err := OpenLabels(filepath.Join(t.TempDir(), "labels.json"))
	if err != nil {
		t.Fatal(err)
	}
	e := New(nil, labels)
	ev := Event{ChatID: -100, ID: 1, Actor: 5, BotID: 555, Time: 100, Text: "查询结果", Buttons: []Button{{Text: "打开", URL: "https://t.me/+TestFixture"}}}
	if d := e.Judge(ev); d.Action != Review {
		t.Fatal(d)
	}
	if err := e.Correct(1, false); err != nil {
		t.Fatal(err)
	}
	if d := e.Judge(ev); d.Action != Allow {
		t.Fatal(d)
	}
	ev.BotID++
	if d := e.Judge(ev); d.Action != Review {
		t.Fatal(d)
	}
	ev.BotID--
	ev.Buttons[0].URL = "https://t.me/+OtherFixture"
	if d := e.Judge(ev); d.Action != Review {
		t.Fatal(d)
	}
}
