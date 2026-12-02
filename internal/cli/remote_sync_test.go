package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"loom-sync/internal/state"
)

func TestPushRestoresDocumentDeletedRemotely(t *testing.T) {
	vaultDir := t.TempDir()
	content := "---\nloom: true\n---\n# Restore me\n"
	if err := os.WriteFile(filepath.Join(vaultDir, "guide.md"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	getCalls, upsertCalls := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/knowledge.get":
			getCalls++
			_, _ = w.Write([]byte(`{"found":false}`))
		case "/v1/knowledge.upsert":
			upsertCalls++
			_, _ = w.Write([]byte(`{"doc_id":"new-id","source_uri":"obsidian://vault/guide.md"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	stateDir := filepath.Join(t.TempDir(), "state")
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	store := state.Store{Version: 1, Entries: map[string]state.Entry{"guide.md": {Path: "guide.md", SourceURI: "obsidian://vault/guide.md", Hash: hash, SyncedAt: time.Now().UTC()}}}
	stateFile := testScopedStateFile(stateDir, vaultDir, server.URL)
	if err := state.Save(stateFile, store); err != nil {
		t.Fatal(err)
	}
	setRemoteTestEnv(t, vaultDir, stateDir, server.URL)
	cmd := root()
	cmd.SetArgs([]string{"push"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if getCalls != 1 || upsertCalls != 1 {
		t.Fatalf("get=%d upsert=%d output=%s", getCalls, upsertCalls, out.String())
	}
	if !strings.Contains(out.String(), "Missing in Loom; restoring") || !strings.Contains(out.String(), "Uploaded successfully") {
		t.Fatalf("missing progress: %s", out.String())
	}
	saved, err := state.Load(stateFile)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Entries["guide.md"].DocumentID != "new-id" {
		t.Fatalf("state not updated: %+v", saved.Entries["guide.md"])
	}
}

func TestStatusReportsRemoteDeletion(t *testing.T) {
	vaultDir := t.TempDir()
	content := "---\nloom: true\n---\n# Missing remotely\n"
	if err := os.WriteFile(filepath.Join(vaultDir, "guide.md"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/knowledge.get" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"found":false}`))
	}))
	defer server.Close()
	stateDir := filepath.Join(t.TempDir(), "state")
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	store := state.Store{Version: 1, Entries: map[string]state.Entry{"guide.md": {Path: "guide.md", SourceURI: "obsidian://vault/guide.md", Hash: hash}}}
	if err := state.Save(testScopedStateFile(stateDir, vaultDir, server.URL), store); err != nil {
		t.Fatal(err)
	}
	setRemoteTestEnv(t, vaultDir, stateDir, server.URL)
	cmd := root()
	cmd.SetArgs([]string{"status"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Pending upload: 1 (0 new, 0 modified, 1 restore)") || !strings.Contains(out.String(), "Loom: 0 present, 1 missing") {
		t.Fatalf("status did not report remote deletion: %s", out.String())
	}
}

func testScopedStateFile(stateDir, vaultDir, url string) string {
	return scopedStatePath(stateDir, vaultDir, url+"/org/ns/")
}

func setRemoteTestEnv(t *testing.T, vaultDir, stateDir, url string) {
	t.Helper()
	t.Setenv("OBSIDIAN_VAULT_PATH", vaultDir)
	t.Setenv("LOOM_URL", url)
	t.Setenv("LOOM_ORG", "org")
	t.Setenv("LOOM_NAMESPACE", "ns")
	t.Setenv("LOOM_SYNC_STATE_DIR", stateDir)
}
