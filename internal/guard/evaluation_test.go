package guard_test

import (
	"os"
	"strings"
	"testing"

	"adguardbot/internal/guard"
	"adguardbot/internal/model"
)

type confusion struct{ tp, fp, tn, fn int }

func (c *confusion) add(actual, positive bool) {
	switch {
	case actual && positive:
		c.tp++
	case actual:
		c.fn++
	case positive:
		c.fp++
	default:
		c.tn++
	}
}

func TestHoldout(t *testing.T) {
	m, err := model.Load("")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/holdout.tsv")
	if err != nil {
		t.Fatal(err)
	}
	var metrics [4]confusion
	for i, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		label, text, ok := strings.Cut(line, "\t")
		if !ok || text == "" || (label != "1" && label != "0") {
			t.Fatal(line)
		}
		ev := guard.Event{ChatID: -1, Actor: 42, ID: 1, Text: text}
		rules := guard.New(nil, nil).Judge(ev)
		d := guard.New(m.Score, nil).Judge(ev)
		for j, test := range []bool{d.Score >= 0.85, rules.Action == guard.Delete, d.Action != guard.Allow, d.Action == guard.Delete} {
			metrics[j].add(label == "1", test)
		}
		if (label == "1") != (d.Action == guard.Delete) {
			t.Logf("line %d %s %.3f %s", i+1, d.Action, d.Score, text)
		}
	}
	for i, name := range []string{"model", "rules-delete", "hybrid-flag", "hybrid-delete"} {
		c := metrics[i]
		t.Logf("%s %+v precision=%.2f%% recall=%.2f%%", name, c, 100*float64(c.tp)/float64(c.tp+c.fp), 100*float64(c.tp)/float64(c.tp+c.fn))
	}
	if metrics[3].fp > 0 || metrics[3].tp == 0 {
		t.Fatal("check false deletions and classification coverage")
	}
}

func BenchmarkJudge(b *testing.B) {
	m, err := model.Load("")
	if err != nil {
		b.Fatal(err)
	}
	e := guard.New(m.Score, nil)
	samples := []guard.Event{
		{Text: "这里是新版本的安装文档，大家可以试一下", Links: []string{"https://example.test/doc"}},
		{Text: "🙂", Profile: "刷单返利 加微 abcd123"},
		{Text: "日赚300稳赚不赔，私聊 @example_sales"},
		{Text: "谨防诈骗，请不要扫描陌生人发来的二维码。"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	removed := 0
	for i := 0; i < b.N; i++ {
		ev := samples[i%len(samples)]
		ev.ID = int64(i + 1)
		ev.Actor = ev.ID%200 + 1
		ev.ChatID = -1
		ev.Time = int64(i/10 + 1)
		if e.Judge(ev).Action == guard.Delete {
			removed++
		}
	}
	if removed != b.N/4*2+max(0, b.N%4-1) {
		b.Fatalf("unexpected deletes %d/%d", removed, b.N)
	}
}
