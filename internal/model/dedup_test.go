package model

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestScoreCountsEachFeatureOnce(t *testing.T) {
	for _, size := range []int{63, 64, 65, 16384, 16385} {
		weights := make(map[string]float64, size)
		chars := make([]rune, size)
		for i := range chars {
			chars[i] = rune(0x4e00 + i)
			weights[string(chars[i])] = 1.0 / 16384
		}
		raw, err := json.Marshal(map[string]any{"version": 1, "bias": 0, "weights": weights})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "model.json")
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		m, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(chars)
		want := 1 / (1 + math.Exp(-float64(size)/16384))
		for _, input := range []string{text, text + text, text} {
			if got := m.Score(input); math.Abs(got-want) > 1e-12 {
				t.Fatalf("%d features: got %.15f, want %.15f", size, got, want)
			}
		}
	}
}
