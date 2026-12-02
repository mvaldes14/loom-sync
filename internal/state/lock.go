package state

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
)

// Lock obtains an exclusive cross-process lock for a state file. Caller must release it.
func Lock(ctx context.Context, stateFile string) (func() error, error) {
	if err := os.MkdirAll(filepath.Dir(stateFile), 0700); err != nil {
		return nil, err
	}
	lock := flock.New(stateFile + ".lock")
	ok, err := lock.TryLockContext(ctx, 100*time.Millisecond)
	if err != nil {
		return nil, fmt.Errorf("lock sync state: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("could not acquire sync state lock")
	}
	return lock.Unlock, nil
}
