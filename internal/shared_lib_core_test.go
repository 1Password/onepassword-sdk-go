//go:build (cgo && (darwin || linux)) || windows

package internal

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func resetCoreLib(t *testing.T) {
	t.Helper()
	coreLibMu.Lock()
	coreLib = nil
	coreLibMu.Unlock()
	t.Cleanup(func() {
		coreLibMu.Lock()
		coreLib = nil
		coreLibMu.Unlock()
	})
}

func TestGetSharedLibCoreConcurrentColdStartLoadsOnce(t *testing.T) {
	resetCoreLib(t)

	var loads atomic.Int32
	load := func() (*SharedLibCore, error) {
		loads.Add(1)
		return &SharedLibCore{}, nil
	}

	const goroutines = 50
	var wg sync.WaitGroup
	start := make(chan struct{})
	wrappers := make([]*CoreWrapper, goroutines)
	errs := make([]error, goroutines)
	for i := range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			wrappers[i], errs[i] = getSharedLibCore("account", load)
		}()
	}
	close(start)
	wg.Wait()

	if got := loads.Load(); got != 1 {
		t.Fatalf("expected shared library to be loaded once, got %d", got)
	}
	for i := range goroutines {
		if errs[i] != nil {
			t.Fatalf("goroutine %d: unexpected error: %v", i, errs[i])
		}
		if wrappers[i].InnerCore != wrappers[0].InnerCore {
			t.Fatalf("goroutine %d got a different core instance", i)
		}
	}
}

func TestGetSharedLibCoreRetriesAfterLoadError(t *testing.T) {
	resetCoreLib(t)

	loadErr := errors.New("load failed")
	if _, err := getSharedLibCore("account", func() (*SharedLibCore, error) {
		return nil, loadErr
	}); !errors.Is(err, loadErr) {
		t.Fatalf("expected load error, got %v", err)
	}

	wrapper, err := getSharedLibCore("account", func() (*SharedLibCore, error) {
		return &SharedLibCore{}, nil
	})
	if err != nil {
		t.Fatalf("unexpected error on retry: %v", err)
	}
	if wrapper.InnerCore.(*SharedLibCore).accountName != "account" {
		t.Fatalf("expected account name to be set on the loaded core")
	}
}
