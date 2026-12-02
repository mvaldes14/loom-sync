package cli

import (
	"path/filepath"
	"testing"
)

func TestScopedStatePathUsesFixedLengthScope(t *testing.T) {
	p := scopedStatePath(t.TempDir(), "/some/very/long/vault/path", "https://loom/org/namespace")
	name := filepath.Base(filepath.Dir(p))
	if len(name) != 64 {
		t.Fatalf("scope directory length=%d; want 64: %s", len(name), name)
	}
	other := scopedStatePath(filepath.Dir(filepath.Dir(p)), "/some/very/long/vault/path", "https://loom/org/namespace/personal")
	if p == other {
		t.Fatal("different vault destinations unexpectedly share state file")
	}
}
