package model

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func checkParity(t *testing.T, modelPath, probesPath string, minRows int) {
	t.Helper()
	m, err := Load(modelPath)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(probesPath)
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Text       string
		Normalized string
		Score      float64
	}
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) < minRows {
		t.Fatalf("expected at least %d parity vectors, got %d, error %v", minRows, len(rows), err)
	}
	for i, row := range rows {
		if Normalize(row.Text) != row.Normalized || math.Abs(m.Score(row.Text)-row.Score) > 1e-12 {
			t.Fatalf("cross-language mismatch for vector %d", i)
		}
	}
	t.Logf("%d Python and Go vectors matched", len(rows))
}

func TestPythonParity(t *testing.T) {
	checkParity(t, "", "probes.json", 10)
	checkParity(t, "model.json", "probes.json", 10)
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
	var sum float64
	for i := 0; i < b.N; i++ {
		sum += m.Score(samples[i%len(samples)])
	}
	if !(sum > 0 && sum < float64(b.N)) {
		b.Fatal("invalid score total", sum)
	}
}

func TestLocalTrainingParity(t *testing.T) {
	directory := os.Getenv("MODEL_PARITY_DIR")
	if directory == "" {
		t.Skip("set MODEL_PARITY_DIR for full corpus comparison")
	}
	checkParity(t, filepath.Join(directory, "model.json"), filepath.Join(directory, "probes.json"), 11)
}
