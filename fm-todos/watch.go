package main

import (
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/fsnotify/fsnotify"
)

// fsChangedMsg arrives after a burst of filesystem events in a watched FirstMate home settles.
type fsChangedMsg struct{}

// homeWatcher pushes FirstMate state changes instead of waiting for the next poll.
type homeWatcher struct {
	w     *fsnotify.Watcher
	dirs  map[string]bool
	alive bool
}

func newHomeWatcher() *homeWatcher {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return &homeWatcher{dirs: map[string]bool{}}
	}
	return &homeWatcher{w: w, dirs: map[string]bool{}, alive: true}
}

// sync watches data/ and state/ of the main home and every local home; already-watched dirs are kept.
// It reports whether any directory was newly added.
func (h *homeWatcher) sync(mainHome string, homes []string) (added bool) {
	if !h.alive {
		return false
	}
	for _, home := range append([]string{mainHome}, homes...) {
		for _, sub := range []string{"data", "state"} {
			d := filepath.Join(home, sub)
			if h.dirs[d] {
				continue
			}
			if h.w.Add(d) == nil {
				h.dirs[d] = true
				added = true
			}
		}
	}
	return added
}

// wait blocks until an event arrives, then swallows the rest of the burst so one save triggers one refresh.
func (h *homeWatcher) wait() tea.Cmd {
	if !h.alive {
		return nil
	}
	return func() tea.Msg {
		for {
			select {
			case _, ok := <-h.w.Events:
				if !ok {
					return nil
				}
				settle := time.NewTimer(250 * time.Millisecond)
				for {
					select {
					case <-h.w.Events:
					case <-h.w.Errors:
					case <-settle.C:
						return fsChangedMsg{}
					}
				}
			case _, ok := <-h.w.Errors:
				if !ok {
					return nil
				}
			}
		}
	}
}
