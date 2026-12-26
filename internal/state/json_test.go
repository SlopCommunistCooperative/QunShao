package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "holds.json")
	if err := WriteJSON(path, []int{123}); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSON(path, make(chan int)); err == nil {
		t.Fatal("accepted unserializable value")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "[123]\n" {
		t.Fatal(err, string(data))
	}
	if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 1 {
		t.Fatal(err, entries)
	}
	if err := WriteJSON(path, []int{}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "[]\n" {
		t.Fatal(err, string(data))
	}
}
