package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
)

func TestPushDryRunDoesNotCallLoomOrWriteState(t *testing.T) {
	root := t.TempDir()
	if e := os.WriteFile(filepath.Join(root, "approved.md"), []byte("---\nloom: true\n---\n# Keep\n"), 0600); e != nil {
		t.Fatal(e)
	}
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
	defer srv.Close()
	t.Setenv("OBSIDIAN_VAULT_PATH", root)
	t.Setenv("LOOM_URL", srv.URL)
	t.Setenv("LOOM_ORG", "org")
	t.Setenv("LOOM_NAMESPACE", "ns")
	t.Setenv("LOOM_SYNC_STATE_DIR", filepath.Join(root, "state"))
	cmd := rootCommandForTest()
	cmd.SetArgs([]string{"push", "--dry-run"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if e := cmd.ExecuteContext(context.Background()); e != nil {
		t.Fatal(e)
	}
	if calls != 0 {
		t.Fatalf("made %d remote calls", calls)
	}
	if !bytes.Contains(out.Bytes(), []byte("Scanning vault")) || !bytes.Contains(out.Bytes(), []byte("Would publish: approved.md")) {
		t.Fatalf("missing progress output: %s", out.String())
	}
	if !bytes.Contains(out.Bytes(), []byte("Remote checks performed; no writes made.")) {
		t.Fatalf("missing dry-run summary: %s", out.String())
	}
	stateFile := scopedStatePath(filepath.Join(root, "state"), root, srv.URL+"/org/ns/")
	if _, e := os.Stat(stateFile); !os.IsNotExist(e) {
		t.Fatalf("state created: %v", e)
	}
}
func rootCommandForTest() *cobra.Command { return root() }
