package main

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLiveRepository(t *testing.T) {
	if os.Getenv("ZZHASH_TEST_LIVE") != "1" {
		t.Skip("set ZZHASH_TEST_LIVE=1 to test GitHub explicitly")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	dir := t.TempDir()
	db, r, err := syncDB(ctx, dir, github())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("live: %+v", r)
	if r.Info.Profiles < 80 {
		t.Fatal("not enough metadata")
	}
	// Re-run from the previous public snapshot to exercise a real update.
	old, err := decodeLibrary(embedded)
	if err != nil {
		t.Fatal(err)
	}
	old.Head = "dd2f54431d5284f03925d546edb5aa9f4d26a1b9"
	old.Date = "2026-09-16"
	for name, h := range old.Agents {
		if h[len(h)-1].Rev == db.library.Head {
			if len(h) > 1 {
				old.Agents[name] = h[:len(h)-1]
			} else {
				delete(old.Agents, name)
			}
		}
	}
	next, n, err := github().update(ctx, old)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("replayed changes %d from %s to %s", n, old.Head, next.Head)
	if next.Head != db.library.Head {
		t.Fatal("wrong target")
	}
}
