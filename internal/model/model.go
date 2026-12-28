package model

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

//go:embed model.json
var embedded []byte

//go:embed folds.json
var mapping []byte

var folds [][2]string

func init() {
	if err := json.Unmarshal(mapping, &folds); err != nil {
		panic(err)
	}
}

type gram [3]rune

type feature struct {
	weight float64
	id     int
}

type Model struct {
	bias    float64
	weights map[gram]feature
}

func Load(path string) (*Model, error) {
	raw := embedded
	if path != "" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		const limit = 8 << 20
		raw, err = io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil {
			return nil, err
		}
		if len(raw) > limit {
			return nil, errors.New("model exceeds 8 MiB")
		}
	}
	var file struct {
		Version int                 `json:"version"`
		Bias    *float64            `json:"bias"`
		Weights map[string]*float64 `json:"weights"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	if file.Version != 1 || file.Bias == nil || math.Abs(*file.Bias) > 100 || len(file.Weights) == 0 {
		return nil, errors.New("invalid or unsupported model")
	}
	m := &Model{*file.Bias, make(map[gram]feature, len(file.Weights))}
	for token, weight := range file.Weights {
		if token == "" || utf8.RuneCountInString(token) > 3 || strings.ContainsRune(token, 0) || weight == nil || math.Abs(*weight) > 100 {
			return nil, errors.New("invalid model weight")
		}
		var g gram
		copy(g[:], []rune(token))
		m.weights[g] = feature{weight: *weight, id: len(m.weights)}
	}
	return m, nil
}

func Normalize(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFKC.String(text))
	for _, pair := range folds {
		text = strings.ReplaceAll(text, pair[0], pair[1])
	}
	return text
}

func (m *Model) Score(text string) float64 {
	chars := []rune(Normalize(text))
	if len(chars) == 0 {
		return 0
	}
	for i, r := range chars {
		if unicode.IsNumber(r) {
			chars[i] = '0'
		}
	}
	sum := m.bias
	// The embedded model fits in 16,384 bits. External models can be larger.
	var local [256]uint64
	seen := local[:]
	if len(m.weights) > 64*len(local) {
		seen = make([]uint64, (len(m.weights)+63)/64)
	}
	for n := 1; n <= 3; n++ {
		for i := 0; i+n <= len(chars); i++ {
			var g gram
			copy(g[:], chars[i:i+n])
			f, ok := m.weights[g]
			if !ok {
				continue
			}
			slot := f.id / 64
			mask := uint64(1) << (f.id % 64)
			if seen[slot]&mask != 0 {
				continue
			}
			seen[slot] |= mask
			sum += f.weight
		}
	}
	return 1 / (1 + math.Exp(-max(-100, sum)))
}
