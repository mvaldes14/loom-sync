package state

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestLockSerializesProcesses(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "state.json")
	release, err := Lock(context.Background(), stateFile)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = release() }()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err = Lock(ctx, stateFile); err == nil {
		t.Fatal("second lock unexpectedly succeeded")
	}
}
