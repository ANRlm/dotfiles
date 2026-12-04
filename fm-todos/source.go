package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func readMetaDir(home string) map[string]metaInfo {
	out := make(map[string]metaInfo)
	if home == "" {
		return out
	}
	stateDir := filepath.Join(home, "state")
	entries, err := os.ReadDir(stateDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".meta") {
			continue
		}
		id := strings.TrimSuffix(name, ".meta")
		raw, err := os.ReadFile(filepath.Join(stateDir, name))
		if err != nil {
			continue
		}
		var mi metaInfo
		rest := map[string]string{}
		for _, line := range strings.Split(string(raw), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok {
				continue
			}
			switch k {
			case "harness":
				mi.Harness = v
			case "model":
				mi.Model = v
			case "effort":
				mi.Effort = v
			case "backend":
				mi.Backend = v
			case "window":
				mi.Term.Target = v
			case "rex_server":
				mi.Term.Server = v
			case "rex_session_id", "herdr_session":
				mi.Term.Session = v
			case "rex_block_id", "herdr_tab_id":
				rest[k] = v
			}
		}
		mi.Term = resolveTermTarget(mi.Backend, mi.Term, rest)
		out[id] = mi
	}
	return out
}

func readStatusTimeline(home, taskID string, maxEntries int) ([]StatusEvent, time.Time) {
	if home == "" || taskID == "" || maxEntries <= 0 {
		return nil, time.Time{}
	}
	path := filepath.Join(home, "state", taskID+".status")
	f, err := os.Open(path)
	if err != nil {
		return nil, time.Time{}
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return nil, time.Time{}
	}
	const maxRead = 64 * 1024
	size := info.Size()
	if size > maxRead {
		if _, err := f.Seek(size-maxRead, io.SeekStart); err != nil {
			return nil, info.ModTime()
		}
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return nil, info.ModTime()
	}
	lines := strings.Split(string(raw), "\n")
	if size > maxRead && len(lines) > 1 {
		lines = lines[1:]
	}
	var nonEmpty []string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			nonEmpty = append(nonEmpty, l)
		}
	}
	if len(nonEmpty) > maxEntries {
		nonEmpty = nonEmpty[len(nonEmpty)-maxEntries:]
	}
	events := make([]StatusEvent, 0, len(nonEmpty))
	var newest time.Time
	for i := len(nonEmpty) - 1; i >= 0; i-- {
		line := nonEmpty[i]
		verb, body := parseEvent(line)
		at := extractEventTime(line)
		if newest.IsZero() && !at.IsZero() {
			newest = at
		}
		events = append(events, StatusEvent{Verb: verb, At: at, Body: body})
	}
	if newest.IsZero() {
		newest = info.ModTime()
	}
	return events, newest
}

type firstMatePulse struct {
	Alive      bool
	PID        int
	LastBeatAt time.Time
	BeatSource string
}

func readFirstMatePulse(mainHome string) firstMatePulse {
	var p firstMatePulse
	if mainHome == "" {
		return p
	}
	stateDir := filepath.Join(mainHome, "state")
	if b, err := os.ReadFile(filepath.Join(stateDir, ".lock")); err == nil {
		if pid, err2 := strconv.Atoi(strings.TrimSpace(string(b))); err2 == nil && pid > 0 {
			p.PID = pid
			if err := syscall.Kill(pid, 0); err == nil || errors.Is(err, syscall.EPERM) {
				p.Alive = true
			}
		}
	}
	for _, cand := range []struct {
		file  string
		label string
	}{
		{".last-watcher-beat", "watcher"},
		{".last-heartbeat", "heartbeat"},
		{".last-check", "check"},
	} {
		if info, err := os.Stat(filepath.Join(stateDir, cand.file)); err == nil {
			if info.ModTime().After(p.LastBeatAt) {
				p.LastBeatAt = info.ModTime()
				p.BeatSource = cand.label
			}
		}
	}
	return p
}

func computeRegistryFingerprint(mainHome string) string {
	p := filepath.Join(mainHome, "data/secondmates.md")
	if info, err := os.Stat(p); err == nil {
		return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
	}
	return "-"
}

func computeHomeFingerprint(home string) string {
	var b strings.Builder
	statFile := func(p string) {
		if info, err := os.Stat(p); err == nil {
			fmt.Fprintf(&b, "%s:%d:%d;", p, info.ModTime().UnixNano(), info.Size())
		} else {
			fmt.Fprintf(&b, "%s:-;", p)
		}
	}
	statFile(filepath.Join(home, "data/backlog.md"))
	stateDir := filepath.Join(home, "state")
	statFile(stateDir)
	statFile(filepath.Join(stateDir, ".lock"))
	statFile(filepath.Join(stateDir, ".last-heartbeat"))
	statFile(filepath.Join(stateDir, ".last-watcher-beat"))
	statFile(filepath.Join(stateDir, "branch-outcomes.jsonl"))
	entries, err := os.ReadDir(stateDir)
	if err == nil {
		for _, e := range entries {
			name := e.Name()
			if !strings.HasSuffix(name, ".status") && !strings.HasSuffix(name, ".meta") {
				continue
			}
			if info, err := e.Info(); err == nil {
				fmt.Fprintf(&b, "%s:%d:%d;", name, info.ModTime().UnixNano(), info.Size())
			}
		}
	}
	return b.String()
}

func computeLocalFingerprint(mainHome string, localHomes []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "reg:%s;", computeRegistryFingerprint(mainHome))
	for _, h := range localHomes {
		fmt.Fprintf(&b, "%s=[%s];", h, computeHomeFingerprint(h))
	}
	return b.String()
}

func runCmd(ctx context.Context, args []string, fmHome string, extraEnv map[string]string) (string, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	env := make([]string, 0, len(os.Environ())+len(extraEnv)+1)
	drop := map[string]bool{
		"FM_HOME":              true,
		"FM_ROOT_OVERRIDE":     true,
		"FM_DATA_OVERRIDE":     true,
		"FM_STATE_OVERRIDE":    true,
		"FM_CONFIG_OVERRIDE":   true,
		"FM_PROJECTS_OVERRIDE": true,
	}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if drop[k] {
			continue
		}
		if _, replaced := extraEnv[k]; replaced {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "FM_HOME="+fmHome)
	for k, v := range extraEnv {
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return stdout.String(), nil
}

func discoverSources(ctx context.Context, root, home string) ([]sourceSpec, []SourceError) {
	sources := []sourceSpec{{Owner: "main", Remote: false, Home: home}}
	var errs []SourceError
	script := routesScriptPath()
	out, err := runCmd(ctx, []string{"/bin/bash", script, root, home}, home, nil)
	if err != nil {
		errs = append(errs, SourceError{Message: "Second Mate registry · " + err.Error()})
		return sources, errs
	}
	parts := strings.Split(out, "\x00")
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	for i := 0; i+2 < len(parts); i += 3 {
		sources = append(sources, sourceSpec{
			Owner:  parts[i],
			Remote: parts[i+1] == "1",
			Home:   parts[i+2],
		})
	}
	return sources, errs
}

func readOutcomeTimes(home string) map[string]time.Time {
	out := make(map[string]time.Time)
	if home == "" {
		return out
	}
	f, err := os.Open(filepath.Join(home, "state/branch-outcomes.jsonl"))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var rec struct {
			Task  string `json:"task"`
			Epoch int64  `json:"epoch"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}
		if rec.Task == "" || rec.Epoch <= 0 {
			continue
		}
		at := time.Unix(rec.Epoch, 0)
		if prev, ok := out[rec.Task]; !ok || at.After(prev) {
			out[rec.Task] = at
		}
	}
	return out
}

func fetchRawSnapshot(ctx context.Context, root, mainHome string, src sourceSpec, fastOnly bool) (*rawSnapshot, map[string]metaInfo, map[string]timelineCache, map[string]time.Time, error) {
	flag := "--json"
	if fastOnly {
		flag = "--contribution-input"
	}
	var out string
	var err error
	if src.Remote {
		cmd := []string{filepath.Join(root, "bin/fm-on.sh"), src.Owner, "fm-fleet-snapshot.sh", flag}
		out, err = runCmd(ctx, cmd, mainHome, nil)
	} else {
		if !filepath.IsAbs(src.Home) {
			return nil, nil, nil, nil, errors.New("Invalid home path")
		}
		cmd := []string{filepath.Join(root, "bin/fm-fleet-snapshot.sh"), flag}
		var extra map[string]string
		var cacheDir string
		if !fastOnly {
			cacheDir, err = os.MkdirTemp("", "fm-todos-cache-*")
			if err != nil {
				return nil, nil, nil, nil, err
			}
			defer os.RemoveAll(cacheDir)
			extra = map[string]string{
				"FM_SNAPSHOT_CACHE_DIR":  cacheDir,
				"FM_CREW_STATE_NO_FORGE": "1",
			}
		}
		out, err = runCmd(ctx, cmd, src.Home, extra)
	}
	if err != nil {
		return nil, nil, nil, nil, err
	}
	var snap rawSnapshot
	if err := json.Unmarshal([]byte(out), &snap); err != nil {
		return nil, nil, nil, nil, err
	}
	var metas map[string]metaInfo
	var outcomeTimes map[string]time.Time
	timelines := make(map[string]timelineCache)
	if !src.Remote {
		metas = readMetaDir(src.Home)
		outcomeTimes = readOutcomeTimes(src.Home)
		if !fastOnly {
			for _, t := range snap.Tasks {
				if t.ID != "" {
					ev, newest := readStatusTimeline(src.Home, t.ID, 12)
					if len(ev) > 0 || !newest.IsZero() {
						timelines[t.ID] = timelineCache{Events: ev, Newest: newest}
					}
				}
			}
		}
	}
	return &snap, metas, timelines, outcomeTimes, nil
}

type smRegistryMeta struct {
	Scope    string
	Projects []string
}

var (
	regScopeRe    = regexp.MustCompile(`scope:\s*([^;)]+)`)
	regProjectsRe = regexp.MustCompile(`projects:\s*([^;)]+)`)
)

func readSecondMateRegistryDetails(mainHome string) map[string]smRegistryMeta {
	out := make(map[string]smRegistryMeta)
	if mainHome == "" {
		return out
	}
	raw, err := os.ReadFile(filepath.Join(mainHome, "data/secondmates.md"))
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		rest := strings.TrimPrefix(line, "- ")
		id, _, ok := strings.Cut(rest, " - ")
		if !ok {
			continue
		}
		id = strings.TrimSpace(id)
		var rm smRegistryMeta
		if m := regScopeRe.FindStringSubmatch(line); len(m) >= 2 {
			rm.Scope = strings.TrimSpace(m[1])
		}
		if m := regProjectsRe.FindStringSubmatch(line); len(m) >= 2 {
			for _, p := range strings.Split(m[1], ",") {
				p = strings.TrimSpace(p)
				if p != "" {
					rm.Projects = append(rm.Projects, p)
				}
			}
		}
		out[id] = rm
	}
	return out
}

func readReportExcerpt(absPath string, maxLines int) []string {
	if absPath == "" || maxLines <= 0 {
		return nil
	}
	f, err := os.Open(absPath)
	if err != nil {
		return nil
	}
	defer f.Close()
	buf := make([]byte, 8192)
	n, _ := f.Read(buf)
	if n <= 0 {
		return nil
	}
	var out []string
	for _, rawLine := range strings.Split(string(buf[:n]), "\n") {
		l := strings.TrimSpace(rawLine)
		if l == "" || l == "---" {
			continue
		}
		out = append(out, l)
		if len(out) >= maxLines {
			break
		}
	}
	return out
}

// resolveTermTarget picks the backend-specific endpoint; tmux (and an unset backend) uses window= as-is.
func resolveTermTarget(backend string, t TermTarget, ids map[string]string) TermTarget {
	switch backend {
	case "rex":
		t.Target = ids["rex_block_id"]
	case "herdr":
		t.Target = ids["herdr_tab_id"]
	case "", "tmux":
		backend = "tmux"
		// Leftover/remote placeholders are not live tmux targets.
		if strings.Contains(t.Target, "leftover:") || strings.HasPrefix(t.Target, "remote:") {
			t.Target = ""
		}
	default:
		return TermTarget{}
	}
	if t.Target == "" {
		return TermTarget{}
	}
	t.Backend = backend
	return t
}
