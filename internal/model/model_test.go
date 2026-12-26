package model

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestPythonParity(t *testing.T) {
	raw, err := os.ReadFile("probes.json")
	if err != nil {
		t.Fatal(err)
	}
	var probes []struct {
		Text       string
		Normalized string
		Score      float64
	}
	if err := json.Unmarshal(raw, &probes); err != nil || len(probes) < 10 {
		t.Fatalf("missing parity vectors: %v", err)
	}
	for _, path := range []string{"", "model.json"} {
		m, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range probes {
			if got := Normalize(p.Text); got != p.Normalized {
				t.Errorf("normalize %q: got %q, want %q", p.Text, got, p.Normalized)
			}
			if got := m.Score(p.Text); math.Abs(got-p.Score) > 1e-12 {
				t.Errorf("score %q: got %.15f, want %.15f", p.Text, got, p.Score)
			}
		}
	}
}

func TestRejectInvalidModel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model")
	if _, err := Load(path); err == nil {
		t.Fatal("missing file silently accepted")
	}
	for _, payload := range []string{
		"{", "{}", `{"version":2,"bias":1,"weights":{"a":1}}`,
		`{"version":1,"weights":{"a":1}}`, `{"version":1,"bias":1,"weights":{"abcd":1}}`,
		`{"version":1,"bias":1,"weights":{"a":null}}`, `{"version":1,"bias":1,"weights":{}}`,
	} {
		if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Errorf("accepted invalid model %s", payload)
		}
	}
}

func TestRanking(t *testing.T) {
	m, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if m.Score("大家早上好") > 0.2 || m.Score("加我微信，日赚八百，兼职刷单返现") < 0.8 {
		t.Error("model failed to separate common messages")
	}
}

func BenchmarkScore(b *testing.B) {
	m, err := Load("")
	if err != nil {
		b.Fatal(err)
	}
	samples := []string{"大家早上好呀", "扫码入群 领取新人红包 t.me/demo", "刷\u200b單·兼職／聯繫 微亻言 ＡＢ１２００", "😊"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Score(samples[i%len(samples)])
	}
}
