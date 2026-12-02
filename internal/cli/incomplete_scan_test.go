package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCommandsFailOnInvalidFrontmatterScan(t *testing.T) {
	for _, command := range []string{"scan", "diff", "status"} {
		t.Run(command, func(t *testing.T) {
			rootDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(rootDir, "broken.md"), []byte("---\nloom: [bad\n---\n"), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("OBSIDIAN_VAULT_PATH", rootDir)
			cmd := root()
			cmd.SetArgs([]string{command})
			if err := cmd.ExecuteContext(context.Background()); err == nil {
				t.Fatal("expected incomplete scan to return an error")
			}
		})
	}
}
