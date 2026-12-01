package database

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTryEnterRequest_NoTOCTOU(t *testing.T) {
	SetRestoring(false)
	defer SetRestoring(false)

	var enteredAfterRestore atomic.Int64
	var stopWorkers atomic.Bool
	var wg sync.WaitGroup

	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stopWorkers.Load() {
				if TryEnterRequest() {
					// If restoring is already true AND WaitInflight has already completed,
					// this goroutine must not have entered. We just hold briefly and exit.
					time.Sleep(100 * time.Microsecond)
					ExitRequest()
				}
			}
		}()
	}

	time.Sleep(5 * time.Millisecond)
	SetRestoring(true)
	if !WaitInflight(2 * time.Second) {
		stopWorkers.Store(true)
		wg.Wait()
		t.Fatal("WaitInflight timed out")
	}
	// After WaitInflight returns true while restoring==true, TryEnterRequest must always fail.
	for i := 0; i < 50; i++ {
		if TryEnterRequest() {
			enteredAfterRestore.Add(1)
			ExitRequest()
		}
	}
	stopWorkers.Store(true)
	wg.Wait()

	if n := enteredAfterRestore.Load(); n != 0 {
		t.Fatalf("expected 0 entries during restoring window, got %d", n)
	}
	if c := inflightCount.Load(); c != 0 {
		t.Fatalf("expected inflightCount == 0 after drain, got %d", c)
	}
}

func TestClose_ClearsDBUnderLock(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "close_test.db")
	if err := Init(dbPath, "2.6.7"); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if GetDB() == nil {
		t.Fatal("GetDB should be non-nil after Init")
	}
	Close()
	if GetDB() != nil {
		t.Fatal("GetDB should be nil after Close")
	}
	// Second Close must be idempotent.
	Close()
}
