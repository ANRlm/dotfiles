package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHomeWatcherReportsBacklogEdit(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{"data", "state"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	backlog := filepath.Join(home, "data/backlog.md")
	if err := os.WriteFile(backlog, []byte("# Backlog\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHomeWatcher()
	if !h.alive {
		t.Skip("no file watcher on this platform")
	}
	// Homes are discovered after the wait goroutine is already blocked, like in the app.
	other := t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.sync(other, nil)
	got := make(chan any, 1)
	go func() { got <- h.wait()() }()
	time.Sleep(100 * time.Millisecond)
	h.sync(other, []string{home})
	time.Sleep(100 * time.Millisecond)
	if err := os.WriteFile(backlog, []byte("# Backlog\n- [ ] x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case msg := <-got:
		if _, ok := msg.(fsChangedMsg); !ok {
			t.Fatalf("got %T", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("editing backlog.md produced no change event")
	}
}
