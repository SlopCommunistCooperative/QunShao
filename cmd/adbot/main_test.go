package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"adguardbot/internal/guard"
	"adguardbot/internal/model"
)

func TestReplay(t *testing.T) {
	c, err := model.Load("")
	if err != nil {
		t.Fatal(err)
	}
	input, err := os.Open("../../examples/replay.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	var out bytes.Buffer
	if err = replay(input, &out, c); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(&out)
	for i, want := range []guard.Action{guard.Allow, guard.Delete, guard.Mute, guard.Delete, guard.Review, guard.Delete, guard.Allow, guard.Ban} {
		var d guard.Decision
		if err := dec.Decode(&d); err != nil || d.Action != want {
			t.Fatalf("line %d: got %+v, %v", i+1, d, err)
		}
	}
	if replay(strings.NewReader("{}"), &out, c) == nil {
		t.Fatal("accepted incomplete input")
	}
}
