package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type Entry struct {
	Path       string    `json:"path"`
	SourceURI  string    `json:"source_uri"`
	DocumentID string    `json:"document_id,omitempty"`
	Hash       string    `json:"hash"`
	SyncedAt   time.Time `json:"synced_at"`
}
type Store struct {
	Version int              `json:"version"`
	Entries map[string]Entry `json:"entries"`
}

func Load(file string) (Store, error) {
	s := Store{Version: 1, Entries: map[string]Entry{}}
	b, e := os.ReadFile(file)
	if os.IsNotExist(e) {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	if e = json.Unmarshal(b, &s); e != nil {
		return Store{Version: 1, Entries: map[string]Entry{}}, e
	}
	if s.Entries == nil {
		s.Entries = map[string]Entry{}
	}
	return s, nil
}
func Save(file string, s Store) error {
	if e := os.MkdirAll(filepath.Dir(file), 0700); e != nil {
		return e
	}
	b, e := json.MarshalIndent(s, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(file), ".loom-sync-*.tmp")
	if e != nil {
		return e
	}
	name := f.Name()
	defer func() { _ = os.Remove(name) }()
	if _, e = f.Write(append(b, '\n')); e != nil {
		_ = f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		_ = f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(name, file)
}
