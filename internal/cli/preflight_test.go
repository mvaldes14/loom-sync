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

	"loom-sync/internal/state"
)

func TestDryRunCountsRemoteRestore(t *testing.T) {
	vaultDir := t.TempDir()
	content := "---\nloom: true\n---\n# Gone remotely\n"
	if err := os.WriteFile(filepath.Join(vaultDir, "gone.md"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(t.TempDir(), "state")
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	st := state.Store{Version: 1, Entries: map[string]state.Entry{"gone.md": {Path: "gone.md", SourceURI: "obsidian://vault/gone.md", Hash: hash}}}
	if err := state.Save(filepath.Join(stateDir, "state.json"), st); err != nil {
		t.Fatal(err)
	}
	getCalls, writeCalls := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/knowledge.get":
			getCalls++
			_, _ = w.Write([]byte(`{"found":false}`))
		default:
			writeCalls++
			http.Error(w, "writes forbidden in dry run", http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	setRemoteTestEnv(t, vaultDir, stateDir, server.URL)
	cmd := root()
	cmd.SetArgs([]string{"push", "--dry-run"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if getCalls != 1 || writeCalls != 0 {
		t.Fatalf("get calls=%d write calls=%d", getCalls, writeCalls)
	}
	if !strings.Contains(out.String(), "1 pending (0 new, 0 modified, 1 restore)") {
		t.Fatalf("dry-run did not count remote restore: %s", out.String())
	}
}

func TestPruneApplyRequiresLoomConfig(t *testing.T) {
	vaultDir := t.TempDir()
	t.Setenv("OBSIDIAN_VAULT_PATH", vaultDir)
	t.Setenv("LOOM_URL", "")
	t.Setenv("LOOM_ORG", "")
	t.Setenv("LOOM_NAMESPACE", "")
	cmd := root()
	cmd.SetArgs([]string{"prune", "--apply"})
	if err := cmd.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "LOOM_URL is required") {
		t.Fatalf("expected explicit Loom config error, got %v", err)
	}
}
