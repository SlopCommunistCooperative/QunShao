package guard

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDecisions(t *testing.T) {
	for _, tc := range []struct {
		name string
		ev   Event
		want Action
	}{
		{"ordinary", Event{Text: "请问有人知道今天几点下班吗"}, Allow},
		{"phone", Event{Text: "快递请打 13900001111"}, Allow},
		{"docs", Event{Text: "Go 文档", Links: []string{"https://go.dev/doc"}}, Allow},
		{"anti-fraud", Event{Text: "不要相信日赚500，联系我 @fakebot 这种都是诈骗"}, Allow},
		{"hidden", Event{Text: "兼职日结", Links: []string{"https://example.test/asd"}}, Delete},
		{"caption", Event{Text: "日赚500的项目 @seller"}, Delete},
		{"unicode", Event{Text: "兼\u200b职·日 结 力口薇：ＡＢＣＤ１２３４"}, Delete},
		{"traditional", Event{Text: "兼職日結 聯繫客服 @seller"}, Delete},
		{"name", Event{Text: "🙂", Profile: "刷单返利 加微 abcd123"}, Delete},
		{"bio", Event{Text: "在吗", Bio: "博彩代理 t.me/exampletest"}, Delete},
		{"user", Event{Username: "FreeUSDT", Text: "早"}, Review},
		{"normal bio", Event{Bio: "博客 https://example.test/", Text: "早"}, Allow},
		{"channel", Event{Actor: -42, Text: "https://example.test/news"}, Review},
		{"phishing", Event{Text: "官方客服 请把验证码发给我 @fakebot"}, Delete},
		{"qr", Event{QR: []string{"https://example.test/"}}, Review},
		{"ocr", Event{OCR: "免费领USDT", QR: []string{"https://example.test/"}}, Delete},
		{"uncertain", Event{Text: "兼职日结"}, Review},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := New(nil, nil).Judge(tc.ev); got.Action != tc.want {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestModelNeedsContext(t *testing.T) {
	e := New(func(string) float64 { return .99 }, nil)
	if got := e.Judge(Event{Text: "跟大家打个招呼"}); got.Action != Review {
		t.Fatal(got)
	}
	if got := e.Judge(Event{Text: "限时优惠，立即下单 @seller"}); got.Action != Delete || got.CanEscalate {
		t.Fatal(got)
	}
}

func TestEditAndBehavior(t *testing.T) {
	e := New(nil, nil)
	judge := func(id, actor, at int64, text string) Decision {
		return e.Judge(Event{ID: id, Actor: actor, Time: at, Text: text})
	}
	judge(1, 1, 1, "兼职日结")
	if got := judge(2, 1, 3, "@contact"); got.Action != Delete || !slices.Contains(got.Reasons, "分段推广") || got.CanEscalate {
		t.Fatal(got)
	}
	judge(1, 1, 5, "今天休息")
	if got := judge(3, 1, 6, "@contact"); got.Action != Allow {
		t.Fatal(got)
	}
	judge(4, 3, 8, "限时优惠 联系客服 @example")
	if got := judge(5, 4, 9, "优惠详情，加我 @example"); got.Action != Delete || !slices.Contains(got.Reasons, "多账号推广相同目标") {
		t.Fatal(got)
	}
	if got := judge(6, 5, 300, "优惠详情，加我 @example"); got.Action != Review {
		t.Fatal(got)
	}
	judge(7, 6, 301, "兼职日结")
	if got := judge(8, 6, 370, "@contact"); got.Action != Allow {
		t.Fatal(got)
	}
}

func TestOnlySuccessfulIndependentDeletesEscalate(t *testing.T) {
	e := New(nil, nil)
	ev := Event{Actor: 42, Text: "刷单返利 @seller", Time: 3}
	for _, tc := range []struct {
		id   int64
		want Action
	}{{1, Delete}, {2, Delete}, {2, Delete}, {3, Mute}, {4, Ban}} {
		ev.ID = tc.id
		if got := e.Judge(ev); got.Action != tc.want {
			t.Fatal(got)
		}
		if ev.ID != 1 {
			e.ConfirmDeletion(ev.ID)
		}
	}
	ev.ID = 5
	ev.Time = 1900
	if d := e.Judge(ev); d.Action != Delete {
		t.Fatal(d)
	}
	ev.Actor = -2
	if d := e.Judge(ev); d.CanEscalate {
		t.Fatal(d)
	}
}

func TestCorrectionScopeAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "labels.json")
	labels, err := OpenLabels(path)
	if err != nil {
		t.Fatal(err)
	}
	e := New(nil, labels)
	ev := Event{Actor: 21, ChatID: -11, ID: 1, Text: "刷单返利 @seller"}
	e.Judge(ev)
	e.ConfirmDeletion(1)
	if err := e.Correct(1, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "seller") {
		t.Fatal("raw data persisted or file not created")
	}
	ev.ID = 2
	ev.Text += " !"
	if d := e.Judge(ev); d.Action != Delete {
		t.Fatal(d)
	}
	ev.Text = strings.TrimSuffix(ev.Text, " !")
	labels, err = OpenLabels(path)
	if err != nil {
		t.Fatal(err)
	}
	e = New(nil, labels)
	if d := e.Judge(ev); d.Action != Allow {
		t.Fatal(d)
	}
	ev.Actor++
	if d := e.Judge(ev); d.Action != Delete {
		t.Fatal(d)
	}
	ev.Actor--
	ev.ChatID--
	if d := New(nil, labels).Judge(ev); d.Action != Delete {
		t.Fatal(d)
	}
	ev.Text = "某条待纠错信息"
	e.Judge(ev)
	if err := e.Correct(ev.ID, true); err != nil {
		t.Fatal(err)
	}
	if d := e.Judge(ev); d.Action != Delete || !d.CanEscalate {
		t.Fatal(d)
	}
}

func TestQuestionsAndObfuscatedTargets(t *testing.T) {
	for _, text := range []string{"帮我鉴别一下刷单返利广告 https://example.test/a", "最近有研究刷单群吗 t.me/example_test", "求证日赚百元是真的吗 @example_test"} {
		d := New(nil, nil).Judge(Event{Text: text})
		if d.Action != Allow {
			t.Fatal(text, d)
		}
	}
	for _, text := range []string{"刷单返利 h·t·t·p·s://example.test", "账户出现异常，请向微信号 abcdef 发送验证码"} {
		d := New(nil, nil).Judge(Event{Text: text})
		if d.Action != Delete {
			t.Fatal(text, d)
		}
	}
}

func TestReviewConfidence(t *testing.T) {
	for _, tc := range []struct {
		name  string
		event Event
		score float64
		want  ReviewConfidence
	}{
		{"rule only", Event{Text: "兼职日结"}, 0, ReviewLow},
		{"ordinary QR", Event{QR: []string{"https://example.test"}}, 0, ReviewLow},
		{"forward only", Event{Forward: "兼职日结"}, 0, ReviewLow},
		{"model only", Event{Text: "周末好"}, .999, ReviewLow},
		{"warning", Event{Text: "谨防兼职日结诈骗", Profile: "兼职日结"}, .99, ReviewLow},
		{"contact only", Event{Text: "联系我 @developer"}, 0, ReviewLow},
		{"promotion and contact", Event{Text: "折扣 @seller"}, 0, ReviewMedium},
		{"promotion with invitation", Event{Text: "折扣，欢迎咨询 @seller"}, 0, ReviewHigh},
		{"below score threshold", Event{Text: "兼职日结"}, .8999, ReviewLow},
		{"medium threshold", Event{Text: "兼职日结"}, .90, ReviewMedium},
		{"below high threshold", Event{Text: "请提供验证码"}, .9299, ReviewMedium},
		{"high threshold", Event{Text: "请提供验证码"}, .93, ReviewHigh},
		{"weak topic", Event{Text: "折扣"}, .99, ReviewMedium},
		{"topic and invitation", Event{Text: "折扣，欢迎咨询"}, .99, ReviewHigh},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var score func(string) float64
			if tc.score > 0 {
				score = func(string) float64 { return tc.score }
			}
			got := New(score, nil).Judge(tc.event)
			if got.Action != Review || got.Confidence != tc.want || got.CanEscalate {
				t.Fatalf("got %+v, want review %s", got, tc.want)
			}
		})
	}

	e := New(func(s string) float64 {
		if s == "高分资料" {
			return .99
		}
		return 0
	}, nil)
	got := e.Judge(Event{Text: "兼职日结", Profile: "高分资料"})
	if got.Action != Review || got.Score != .99 || got.Confidence != ReviewLow {
		t.Fatalf("profile score changed body confidence: %+v", got)
	}
	if got := e.Judge(Event{Text: "刷单返利 @seller"}); got.Action != Delete || got.Confidence != "" {
		t.Fatal(got)
	}
}
