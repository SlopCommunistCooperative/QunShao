package model

import (
	"math"
	"strings"
	"testing"
)

func TestMessageFeatures(t *testing.T) {
	m := Model{message: true, weights: map[gram]feature{{'0'}: {weight: 4, id: 0}, {'喜'}: {weight: 2, id: 1}}}
	for _, meta := range []string{
		"HTTPS://example.test/abc?x=81&v=2024", "www.example.org/0", "7ad2c710a19e556f", "1800000000000000103", "V10.28.3", "21:15:02",
	} {
		if m.Score(meta) != 0 || m.Score(meta+"喜") != m.Score("喜") {
			t.Errorf("machine metadata leaked or adjoining text lost: %s", meta)
		}
	}
	if m.Score("每天赚500元") <= .9 {
		t.Fatal("ordinary numbers lost")
	}
	short := m.Score("喜")
	long := m.Score(strings.Repeat("喜", 256))
	if short <= long || math.Abs(long-1/(1+math.Exp(-math.Sqrt2))) > 1e-12 || long != m.Score(strings.Repeat("喜", 1024)) {
		t.Fatal(short, long)
	}
	m.message = false
	if m.Score("V1.2.3") <= .9 || m.Score(strings.Repeat("喜", 300)) != short {
		t.Fatal("legacy scoring changed")
	}
}
