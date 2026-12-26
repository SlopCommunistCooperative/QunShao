package guard_test

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"

	"adguardbot/internal/guard"
	"adguardbot/internal/model"
)

func TestLocalPolicyEvaluation(t *testing.T) {
	path := os.Getenv("EVAL_DATASET")
	if path == "" {
		t.Skip("set EVAL_DATASET to a local dataset.jsonl")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := model.Load("")
	if err != nil {
		t.Fatal(err)
	}
	type result struct{ rules, flag, remove confusion }
	bySource := map[string]*result{}
	scanner := bufio.NewScanner(f)
	total := 0
	for scanner.Scan() {
		var row struct {
			Text, Source, Split string
			Label               int
		}
		if err = json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		if row.Split != "test" {
			continue
		}
		total++
		ev := guard.Event{ID: 1, Actor: 42, ChatID: -1, Text: row.Text}
		rules := guard.New(nil, nil).Judge(ev)
		d := guard.New(m.Score, nil).Judge(ev)
		for _, source := range []string{row.Source, "total"} {
			r := bySource[source]
			if r == nil {
				r = &result{}
				bySource[source] = r
			}
			r.rules.add(row.Label == 1, rules.Action == guard.Delete)
			r.flag.add(row.Label == 1, d.Action != guard.Allow)
			r.remove.add(row.Label == 1, d.Action == guard.Delete)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if total == 0 {
		t.Fatal("no evaluation rows")
	}
	for source, r := range bySource {
		t.Logf("%s %+v", source, *r)
	}
}
