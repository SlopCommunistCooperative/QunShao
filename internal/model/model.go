package model

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"regexp"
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
	message bool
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
		Version  int                 `json:"version"`
		Features string              `json:"features"`
		Bias     *float64            `json:"bias"`
		Weights  map[string]*float64 `json:"weights"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	legacy := file.Version == 1 && file.Features == ""
	message := file.Version == 2 && file.Features == "message"
	if (!legacy && !message) || file.Bias == nil || math.Abs(*file.Bias) > 100 || len(file.Weights) == 0 {
		return nil, errors.New("invalid or unsupported model")
	}
	m := &Model{bias: *file.Bias, weights: make(map[gram]feature, len(file.Weights)), message: message}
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

// Match training/features.py. ASCII boundaries keep adjacent Chinese text.
var machine = regexp.MustCompile(`(?:[hH][tT][tT][pP][sS]?://|[wW][wW][wW]\.)[a-zA-Z0-9_/?#.%+:=&~@-]+|\b[0-9a-fA-F]{16,}\b|[0-9]{12,}` +
	`|\b[vV]?[0-9]+(?:\.[0-9]+){2,}\b|\b[0-9]{1,2}:[0-9]{2}:[0-9]{2}\b`)

func messageText(text string) string {
	if len(text) < 12 && !strings.ContainsAny(text, ".:") {
		return text
	}
	if !machine.MatchString(text) {
		return text
	}
	return machine.ReplaceAllString(text, " ")
}

func (m *Model) Score(text string) float64 {
	if m.message {
		text = messageText(text)
	}
	chars := []rune(Normalize(text))
	if len(chars) == 0 {
		return 0
	}
	for i, r := range chars {
		if unicode.IsNumber(r) {
			chars[i] = '0'
		}
	}
	var evidence float64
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
			evidence += f.weight
		}
	}
	if m.message && len(chars) > 128 {
		evidence *= math.Sqrt(128 / float64(min(len(chars), 256)))
	}
	return 1 / (1 + math.Exp(-max(-100, m.bias+evidence)))
}
