package store

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// Concurrent checks from two windows both remain in memory.
func TestRememberCheckFromWindowsAtOnce(t *testing.T) {
	e := envtest.Home(t, "empty")
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	const windows = 6
	var wg sync.WaitGroup
	for i := range windows {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := RememberCheck(e, CheckedItem{At: at.Add(time.Duration(i) * time.Second), Source: CheckedDigest(strconv.Itoa(i)), Kind: "skill", Verdict: "ok"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	c, err := LoadChecked(e)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Items) != windows {
		t.Fatalf("%d checks remembered, want %d", len(c.Items), windows)
	}
	for i := 1; i < len(c.Items); i++ {
		if c.Items[i].At.Before(c.Items[i-1].At) {
			t.Fatalf("not in time order: %v", c.Items)
		}
	}
}
