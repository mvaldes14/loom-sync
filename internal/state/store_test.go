package state

import (
	"path/filepath"
	"testing"
	"time"
)

func TestAtomicStateRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nested", "state.json")
	s := Store{Version: 1, Entries: map[string]Entry{"a": {Path: "a", SourceURI: "obsidian://vault/a", Hash: "abc", SyncedAt: time.Now().UTC()}}}
	if e := Save(p, s); e != nil {
		t.Fatal(e)
	}
	got, e := Load(p)
	if e != nil {
		t.Fatal(e)
	}
	if got.Entries["a"].Hash != "abc" {
		t.Fatalf("unexpected state: %+v", got)
	}
}
