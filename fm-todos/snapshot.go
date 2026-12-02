package main

import (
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
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type SectionKey string

const (
	SecNeedYou  SectionKey = "need_you"
	SecUnderway SectionKey = "underway"
	SecCharted  SectionKey = "charted"
	SecLanded   SectionKey = "landed"
	AllTab                 = "all"
)

var SectionOrder = []SectionKey{SecNeedYou, SecUnderway, SecCharted, SecLanded}

var SectionLabels = map[SectionKey]string{
	SecNeedYou:  "Need You",
	SecUnderway: "Underway",
	SecCharted:  "Charted Next",
	SecLanded:   "Landed",
}

type BadgeKind int

const (
	BadgeMuted BadgeKind = iota
	BadgeActive
	BadgeWait
	BadgeAlert
	BadgeLoading
)

type StatusEvent struct {
	Verb string
	At   time.Time
	Body string
}

type Item struct {
	Key            string // stable identity: owner + ":" + section + ":" + id/title
	ID             string
	Section        SectionKey
	Owner          string
	Title          string
	Badge          string
	BadgeKind      BadgeKind
	Detail         string // concise summary line
	FullDetail     string // untruncated detail / hold reason / last event
	Date           string
	PRNum          string
	PRURL          string
	Kind           string
	Repo           string
	RawState       string
	StateSource    string
	LastEvent      string
	LastActivityAt time.Time
	Timeline       []StatusEvent
	WorktreePath   string
	ReportPath     string
	ReportAbsPath  string
	BlockedBy      []string
	Actionable     bool
	Loading        bool // true during Phase 1 fast snapshot for Underway items
}

type SourceError struct {
	Owner   string
	Message string
}

type HomeSnapshot struct {
	Source      sourceSpec
	Items       []Item
	Err         error
	Fingerprint string
	UpdatedAt   time.Time
}

type FleetData struct {
	Groups      map[SectionKey][]Item
	Errors      []SourceError
	Owners      []string
	LocalHomes  []string
	HasRemote   bool
	FastOnly    bool
	UpdatedAt   time.Time
	RegistryFP  string
	Fingerprint string
	Homes       map[string]HomeSnapshot
}

type sourceSpec struct {
	Owner  string
	Remote bool
	Home   string
}

type rawSnapshot struct {
	Backlog struct {
		Present bool        `json:"present"`
		Records []rawRecord `json:"records"`
	} `json:"backlog"`
	Tasks         []rawTask `json:"tasks"`
	Contributions *struct {
		Captain []rawContribution `json:"captain"`
	} `json:"contributions"`
}

type rawRecord struct {
	ID                   string   `json:"id"`
	State                string   `json:"state"`
	Title                string   `json:"title"`
	Raw                  string   `json:"raw"`
	Kind                 string   `json:"kind"`
	Repo                 string   `json:"repo"`
	Structured           bool     `json:"structured"`
	CurrentRole          string   `json:"current_role"`
	HoldKind             string   `json:"hold_kind"`
	HoldBucket           string   `json:"hold_bucket"`
	HoldReason           string   `json:"hold_reason"`
	HoldUntil            string   `json:"hold_until"`
	HoldAgeDays          *int     `json:"hold_age_days"`
	BlockedReason        string   `json:"blocked_reason"`
	UnresolvedBlockerIDs []string `json:"unresolved_blocker_ids"`
	CaptainActionable    bool     `json:"captain_actionable"`
	PRURL                string   `json:"pr_url"`
	ReportPath           string   `json:"report_path"`
	LocalNote            string   `json:"local_note"`
	Since                string   `json:"since"`
	BodyExcerpt          string   `json:"body_excerpt"`
	Completion           *struct {
		Date string `json:"date"`
		Verb string `json:"verb"`
	} `json:"completion"`
}

type rawTask struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Project      string `json:"project"`
	CurrentState *struct {
		State  string `json:"state"`
		Source string `json:"source"`
		Detail string `json:"detail"`
	} `json:"current_state"`
	Hints *struct {
		LastEventText string `json:"last_event_text"`
	} `json:"hints"`
	PR *struct {
		URL string `json:"url"`
	} `json:"pr"`
	Paths *struct {
		Worktree *struct {
			Path string `json:"path"`
		} `json:"worktree"`
		Report *struct {
			Path string `json:"path"`
		} `json:"report"`
	} `json:"paths"`
}

type rawContribution struct {
	Task   string `json:"task"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Reason string `json:"reason"`
}

var (
	prURLRe           = regexp.MustCompile(`https://github\.com/[^/\s]+/[^/\s]+/pull/(\d+)`)
	prRefURLRe        = regexp.MustCompile(`(?i)(?:PR\s+)?https://github\.com/[^/\s]+/[^/\s]+/pull/(\d+)`)
	leadingPRPrefixRe = regexp.MustCompile(`(?i)^PR\s*#?(\d+)(?:\s*[·:：,-]\s*|\s+)`)
	answeredPrefixRe  = regexp.MustCompile(`(?i)^answered\s*[:：]\s*`)
	truncatedSuffixRe = regexp.MustCompile(`\s*\[truncated\]$`)
	runSuffixRe       = regexp.MustCompile(`\s*·\s*(?:earlier\s+)?run:\s*[A-Za-z0-9_-]+$`)
	spaceRe           = regexp.MustCompile(`\s+`)
	eventRe           = regexp.MustCompile(`(?s)^([a-z][a-z-]*)(?:\s+\[[^\]]+\])*\s*:\s*(.*)$`)
	eventAtRe         = regexp.MustCompile(`\[at=(\d+)\]`)
	ciWordRe          = regexp.MustCompile(`\bci\b`)
)

func extractEventTime(text string) time.Time {
	m := eventAtRe.FindStringSubmatch(text)
	if len(m) < 2 {
		return time.Time{}
	}
	sec, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0)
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
		// Drop partial first line after seek.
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
	// Newest first for quick scanning in the detail drawer.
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

func formatAge(t time.Time, now time.Time) (string, bool) {
	if t.IsZero() {
		return "", false
	}
	d := now.Sub(t)
	if d < time.Minute {
		return "", false
	}
	stale := d >= time.Hour
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes())), stale
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours())), stale
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24)), stale
	}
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

func firstmateRoot() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "firstmate")
}

func firstmateHome() string {
	if v := os.Getenv("FM_HOME"); v != "" {
		return v
	}
	return firstmateRoot()
}

func routesScriptPath() string {
	exe, err := os.Executable()
	if err == nil {
		if resolved, err2 := filepath.EvalSymlinks(exe); err2 == nil {
			exe = resolved
		}
		candidate := filepath.Join(filepath.Dir(exe), "routes.sh")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "dotfiles/fm-todos/routes.sh")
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

func compactText(s string) string {
	if s == "" {
		return ""
	}
	s = prRefURLRe.ReplaceAllString(s, "PR #$1")
	s = runSuffixRe.ReplaceAllString(s, "")
	s = truncatedSuffixRe.ReplaceAllString(s, "")
	return strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
}

func cleanEventBody(body string) string {
	if body == "" {
		return ""
	}
	if answeredPrefixRe.MatchString(body) {
		rest := strings.TrimSpace(answeredPrefixRe.ReplaceAllString(body, ""))
		if rest != "" {
			return "已答复 · " + rest
		}
	}
	return body
}

func extractPRNum(url string) string {
	if url == "" {
		return ""
	}
	m := prURLRe.FindStringSubmatch(url)
	if len(m) < 2 {
		return ""
	}
	return "#" + m[1]
}

func stripLeadingPR(detail, prNum string) string {
	if detail == "" || prNum == "" {
		return detail
	}
	num := strings.TrimPrefix(prNum, "#")
	m := leadingPRPrefixRe.FindStringSubmatchIndex(detail)
	if len(m) < 4 || detail[m[2]:m[3]] != num {
		return detail
	}
	stripped := strings.TrimSpace(detail[m[1]:])
	if stripped == "" {
		return detail
	}
	return stripped
}

func parseEvent(text string) (string, string) {
	t := strings.TrimSpace(text)
	if t == "" {
		return "", ""
	}
	m := eventRe.FindStringSubmatch(t)
	if len(m) < 3 {
		return "", cleanEventBody(compactText(t))
	}
	return m[1], cleanEventBody(compactText(m[2]))
}

func classifyWaitBadge(text, prNum string) (string, BadgeKind, bool) {
	low := strings.ToLower(text)
	for _, tok := range []string{"upstream", "maintainer", "full-ci", "上游", "维护者"} {
		if strings.Contains(low, tok) {
			return "等上游", BadgeWait, true
		}
	}
	hasReview := strings.Contains(low, "review") || strings.Contains(low, "评审")
	hasMerge := strings.Contains(low, "merge") || strings.Contains(low, "合并") || strings.Contains(low, "合入")
	if hasReview && hasMerge {
		return "待评审", BadgeWait, true
	}
	if hasMerge || (strings.Contains(low, "部署") && prNum != "") {
		return "待合并", BadgeWait, true
	}
	if hasReview && prNum != "" {
		return "待评审", BadgeWait, true
	}
	for _, tok := range []string{"依赖", "blocked", "waiting for", "等待生产"} {
		if strings.Contains(low, tok) {
			return "等依赖", BadgeWait, true
		}
	}
	return "", BadgeMuted, false
}

func underwayStatus(row rawRecord, task *rawTask, fastOnly bool) (badge string, kind BadgeKind, detail, fullDetail, prNum, prURL string) {
	prURL = row.PRURL
	if task != nil && task.PR != nil && task.PR.URL != "" {
		prURL = task.PR.URL
	}
	prNum = extractPRNum(prURL)
	blocked := row.UnresolvedBlockerIDs
	taskKind := row.Kind
	if task != nil && task.Kind != "" {
		taskKind = task.Kind
	}

	if fastOnly {
		if row.CaptainActionable {
			badge, kind = "待拍板", BadgeAlert
		} else if len(blocked) > 0 {
			badge, kind = "等依赖", BadgeWait
			detail = compactText(row.BlockedReason)
			if detail == "" {
				detail = "等待 " + strings.Join(blocked, ", ")
			}
		} else {
			badge, kind = "同步", BadgeLoading
		}
		fullDetail = detail
		return
	}

	var rawState, csDetail, eventVerb, eventBody string
	if task != nil && task.CurrentState != nil {
		rawState = task.CurrentState.State
		csDetail = compactText(task.CurrentState.Detail)
	}
	if task != nil && task.Hints != nil {
		eventVerb, eventBody = parseEvent(task.Hints.LastEventText)
	}
	authoritative := rawState != "" && rawState != "unknown"

	if authoritative {
		switch rawState {
		case "failed":
			badge, kind = "已失败", BadgeAlert
		case "blocked":
			badge, kind = "已阻塞", BadgeAlert
		case "working":
			low := strings.ToLower(csDetail)
			switch {
			case strings.Contains(low, "validat"):
				badge, kind = "验证中", BadgeActive
			case strings.Contains(low, "fixing"):
				badge, kind = "修复中", BadgeActive
			case ciWordRe.MatchString(low):
				badge, kind = "CI 中", BadgeActive
			case taskKind == "scout":
				badge, kind = "调研中", BadgeActive
			default:
				badge, kind = "进行中", BadgeActive
			}
		case "paused", "parked":
			if len(blocked) > 0 {
				badge, kind = "等依赖", BadgeWait
			} else if b, k, ok := classifyWaitBadge(csDetail+" "+eventBody, prNum); ok {
				badge, kind = b, k
			} else {
				badge, kind = "已暂停", BadgeWait
			}
		case "done":
			if len(blocked) > 0 {
				badge, kind = "等依赖", BadgeWait
			} else if prNum != "" {
				badge, kind = "待合并", BadgeWait
			} else {
				badge, kind = "待收尾", BadgeWait
			}
		default:
			badge, kind = rawState, BadgeWait
		}
	} else {
		switch {
		case row.CaptainActionable:
			badge, kind = "待拍板", BadgeAlert
		case len(blocked) > 0:
			badge, kind = "等依赖", BadgeWait
		case eventVerb == "needs-decision":
			badge, kind = "待决策", BadgeAlert
		case eventVerb == "blocked":
			badge, kind = "已阻塞", BadgeAlert
		case eventVerb == "failed":
			badge, kind = "已失败", BadgeAlert
		case eventVerb == "paused" || eventVerb == "parked" || eventVerb == "resolved" || eventVerb == "done":
			if b, k, ok := classifyWaitBadge(eventBody, prNum); ok {
				badge, kind = b, k
			} else if eventVerb == "done" {
				if prNum != "" {
					badge, kind = "待合并", BadgeWait
				} else {
					badge, kind = "待收尾", BadgeWait
				}
			} else if eventVerb == "paused" || eventVerb == "parked" {
				badge, kind = "已暂停", BadgeWait
			} else if taskKind == "scout" {
				badge, kind = "调研中", BadgeActive
			} else {
				badge, kind = "进行中", BadgeActive
			}
		case eventVerb == "working":
			if taskKind == "scout" {
				badge, kind = "调研中", BadgeActive
			} else {
				badge, kind = "进行中", BadgeActive
			}
		default:
			badge, kind = "进行中", BadgeMuted
		}
	}

	switch {
	case authoritative && csDetail != "" && !strings.HasPrefix(csDetail, "harness state unavailable"):
		lowD := strings.ToLower(csDetail)
		genericBusy := rawState == "working" && (lowD == "working" || lowD == "busy" || strings.HasPrefix(lowD, "harness busy"))
		if genericBusy && eventBody != "" {
			detail = eventBody
		} else {
			detail = csDetail
		}
	case len(blocked) > 0:
		if row.BlockedReason != "" {
			detail = compactText(row.BlockedReason)
		} else {
			detail = "等待 " + strings.Join(blocked, ", ")
		}
	case eventBody != "":
		detail = eventBody
	case row.HoldReason != "":
		detail = compactText(row.HoldReason)
	}

	fullDetail = detail
	if eventBody != "" && eventBody != detail {
		if fullDetail == "" {
			fullDetail = eventBody
		} else if !strings.Contains(fullDetail, eventBody) {
			fullDetail = fullDetail + "\n最新事件：" + eventBody
		}
	}
	detail = stripLeadingPR(detail, prNum)
	return
}

func isLandedRecord(row rawRecord) bool {
	if row.State != "done" || !row.Structured {
		return false
	}
	if row.Kind == "scout" && row.ReportPath != "" {
		return true
	}
	if row.Kind != "scout" && row.Kind != "captain" && row.HoldKind != "captain" {
		verb := ""
		if row.Completion != nil {
			verb = row.Completion.Verb
		}
		if verb == "merged" && row.PRURL != "" {
			return true
		}
		if verb == "done" && row.LocalNote != "" {
			return true
		}
		if row.PRURL == "" && row.ReportPath == "" && row.LocalNote == "" {
			return true
		}
	}
	return false
}

func chartedStatus(row rawRecord) (string, BadgeKind, string) {
	holdReason := compactText(row.HoldReason)
	blockedReason := compactText(row.BlockedReason)
	if row.HoldBucket == "blocked" || len(row.UnresolvedBlockerIDs) > 0 {
		base := holdReason
		if base == "" {
			base = blockedReason
		}
		blockerNote := ""
		if len(row.UnresolvedBlockerIDs) > 0 {
			blockerNote = "等待 " + strings.Join(row.UnresolvedBlockerIDs, ", ")
		}
		if blockerNote != "" && base != "" && !strings.Contains(base, blockerNote) {
			return "等依赖", BadgeWait, blockerNote + ": " + base
		}
		if base != "" {
			return "等依赖", BadgeWait, base
		}
		return "等依赖", BadgeWait, blockerNote
	}
	if row.HoldBucket == "dated" {
		if row.HoldUntil != "" && holdReason != "" {
			return "定时等", BadgeWait, "至 " + row.HoldUntil + " · " + holdReason
		}
		if row.HoldUntil != "" {
			return "定时等", BadgeWait, "至 " + row.HoldUntil
		}
		return "定时等", BadgeWait, holdReason
	}
	if row.HoldBucket == "aged" {
		prefix := "已暂缓"
		if row.HoldAgeDays != nil {
			prefix = fmt.Sprintf("已暂缓 %dd", *row.HoldAgeDays)
		}
		if holdReason != "" {
			return "已暂缓", BadgeWait, prefix + " · " + holdReason
		}
		return "已暂缓", BadgeWait, prefix
	}
	if holdReason != "" {
		return "等待中", BadgeWait, holdReason
	}
	return "待排期", BadgeMuted, ""
}

func shortenRepo(repo, project string) string {
	if repo != "" {
		return repo
	}
	if project != "" {
		return filepath.Base(project)
	}
	return ""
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

func fetchSource(ctx context.Context, root, mainHome string, src sourceSpec, fastOnly bool) ([]Item, error) {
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
			return nil, errors.New("Invalid home path")
		}
		cmd := []string{filepath.Join(root, "bin/fm-fleet-snapshot.sh"), flag}
		var extra map[string]string
		var cacheDir string
		if !fastOnly {
			cacheDir, err = os.MkdirTemp("", "fm-todos-cache-*")
			if err != nil {
				return nil, err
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
		return nil, err
	}

	var snap rawSnapshot
	if err := json.Unmarshal([]byte(out), &snap); err != nil {
		return nil, err
	}
	if !snap.Backlog.Present {
		if !src.Remote && src.Owner != "main" {
			marker := filepath.Join(src.Home, ".fm-secondmate-home")
			if b, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(b)) == src.Owner && len(snap.Tasks) == 0 {
				if _, err := os.Stat(filepath.Join(src.Home, "data/backlog.md")); os.IsNotExist(err) {
					if _, err := os.ReadDir(filepath.Join(src.Home, "state")); err == nil {
						return nil, nil
					}
				}
			}
		}
		return nil, errors.New("Missing data/backlog.md")
	}

	tasksByID := make(map[string]*rawTask, len(snap.Tasks))
	for i := range snap.Tasks {
		t := &snap.Tasks[i]
		if t.ID != "" && t.Kind != "secondmate" {
			tasksByID[t.ID] = t
		}
	}

	titleByID := make(map[string]string, len(snap.Backlog.Records))
	titleByPR := make(map[string]string)
	repoByID := make(map[string]string)
	for _, r := range snap.Backlog.Records {
		title := r.Title
		if title == "" {
			title = r.Raw
		}
		if title == "" {
			title = r.ID
		}
		if r.ID != "" && title != "" {
			titleByID[r.ID] = title
		}
		if r.ID != "" && r.Repo != "" {
			repoByID[r.ID] = r.Repo
		}
		if pr := extractPRNum(r.PRURL); pr != "" && title != "" {
			titleByPR[pr] = title
		}
	}
	for id, t := range tasksByID {
		if t.PR != nil {
			if pr := extractPRNum(t.PR.URL); pr != "" && titleByID[id] != "" {
				titleByPR[pr] = titleByID[id]
			}
		}
	}

	var items []Item
	seenNeedYou := make(map[string]bool)

	for _, row := range snap.Backlog.Records {
		title := row.Title
		if title == "" {
			title = row.Raw
		}
		if title == "" {
			title = row.ID
		}
		if title == "" {
			continue
		}
		task := tasksByID[row.ID]
		taskState := ""
		stateSource := ""
		lastEvent := ""
		var lastActAt time.Time
		var timeline []StatusEvent
		wtPath := ""
		repPath := row.ReportPath
		project := ""
		if task != nil {
			project = task.Project
			if task.CurrentState != nil {
				taskState = task.CurrentState.State
				stateSource = task.CurrentState.Source
			}
			if task.Hints != nil {
				lastEvent = compactText(task.Hints.LastEventText)
				lastActAt = extractEventTime(task.Hints.LastEventText)
			}
			if task.Paths != nil {
				if task.Paths.Worktree != nil {
					wtPath = task.Paths.Worktree.Path
				}
				if task.Paths.Report != nil && task.Paths.Report.Path != "" && repPath == "" {
					repPath = task.Paths.Report.Path
				}
			}
		}
		if !fastOnly && !src.Remote && row.ID != "" && (row.State == "in_flight" || row.CaptainActionable) {
			tl, newest := readStatusTimeline(src.Home, row.ID, 5)
			timeline = tl
			if lastActAt.IsZero() {
				lastActAt = newest
			}
		}
		repAbs := ""
		if repPath != "" {
			if filepath.IsAbs(repPath) {
				repAbs = repPath
			} else if !src.Remote {
				repAbs = filepath.Join(src.Home, repPath)
			}
		}
		repo := shortenRepo(row.Repo, project)
		kind := row.Kind
		if kind == "" && task != nil {
			kind = task.Kind
		}
		itemID := row.ID
		if itemID == "" {
			itemID = title
		}
		actionable := row.CaptainActionable && row.State != "done"

		if actionable {
			prURL := row.PRURL
			if task != nil && task.PR != nil && task.PR.URL != "" {
				prURL = task.PR.URL
			}
			holdReason := compactText(row.HoldReason)
			items = append(items, Item{
				Key:            fmt.Sprintf("%s:%s:%s", src.Owner, SecNeedYou, itemID),
				ID:             row.ID,
				Section:        SecNeedYou,
				Owner:          src.Owner,
				Title:          title,
				Badge:          "待拍板",
				BadgeKind:      BadgeAlert,
				Detail:         holdReason,
				FullDetail:     holdReason,
				Date:           row.Since,
				PRNum:          extractPRNum(prURL),
				PRURL:          prURL,
				Kind:           kind,
				Repo:           repo,
				RawState:       taskState,
				StateSource:    stateSource,
				LastEvent:      lastEvent,
				LastActivityAt: lastActAt,
				Timeline:       timeline,
				WorktreePath:   wtPath,
				ReportPath:     repPath,
				ReportAbsPath:  repAbs,
				BlockedBy:      row.UnresolvedBlockerIDs,
				Actionable:     true,
			})
			if row.ID != "" {
				seenNeedYou[row.ID] = true
			}
		}

		switch {
		case row.State == "in_flight":
			if row.CurrentRole != "program" && (row.CurrentRole != "held" || taskState == "working") {
				badge, bkind, detail, fullDetail, prNum, prURL := underwayStatus(row, task, fastOnly)
				items = append(items, Item{
					Key:            fmt.Sprintf("%s:%s:%s", src.Owner, SecUnderway, itemID),
					ID:             row.ID,
					Section:        SecUnderway,
					Owner:          src.Owner,
					Title:          title,
					Badge:          badge,
					BadgeKind:      bkind,
					Detail:         detail,
					FullDetail:     fullDetail,
					Date:           row.Since,
					PRNum:          prNum,
					PRURL:          prURL,
					Kind:           kind,
					Repo:           repo,
					RawState:       taskState,
					StateSource:    stateSource,
					LastEvent:      lastEvent,
					LastActivityAt: lastActAt,
					Timeline:       timeline,
					WorktreePath:   wtPath,
					ReportPath:     repPath,
					ReportAbsPath:  repAbs,
					BlockedBy:      row.UnresolvedBlockerIDs,
					Actionable:     actionable,
					Loading:        fastOnly && bkind == BadgeLoading,
				})
			} else if row.CurrentRole == "held" && taskState != "working" && !actionable {
				badge, bkind, detail := chartedStatus(row)
				items = append(items, Item{
					Key:           fmt.Sprintf("%s:%s:%s", src.Owner, SecCharted, itemID),
					ID:            row.ID,
					Section:       SecCharted,
					Owner:         src.Owner,
					Title:         title,
					Badge:         badge,
					BadgeKind:     bkind,
					Detail:        detail,
					FullDetail:    detail,
					Date:          row.Since,
					PRNum:         extractPRNum(row.PRURL),
					PRURL:         row.PRURL,
					Kind:          kind,
					Repo:          repo,
					WorktreePath:  wtPath,
					ReportPath:    repPath,
					ReportAbsPath: repAbs,
					BlockedBy:     row.UnresolvedBlockerIDs,
				})
			}
		case row.State == "queued" && !actionable:
			badge, bkind, detail := chartedStatus(row)
			items = append(items, Item{
				Key:        fmt.Sprintf("%s:%s:%s", src.Owner, SecCharted, itemID),
				ID:         row.ID,
				Section:    SecCharted,
				Owner:      src.Owner,
				Title:      title,
				Badge:      badge,
				BadgeKind:  bkind,
				Detail:     detail,
				FullDetail: detail,
				Date:       row.Since,
				PRNum:      extractPRNum(row.PRURL),
				PRURL:      row.PRURL,
				Kind:       kind,
				Repo:       repo,
				BlockedBy:  row.UnresolvedBlockerIDs,
			})
		case isLandedRecord(row):
			date := ""
			if row.Completion != nil {
				date = row.Completion.Date
			}
			items = append(items, Item{
				Key:           fmt.Sprintf("%s:%s:%s", src.Owner, SecLanded, itemID),
				ID:            row.ID,
				Section:       SecLanded,
				Owner:         src.Owner,
				Title:         title,
				Date:          date,
				PRNum:         extractPRNum(row.PRURL),
				PRURL:         row.PRURL,
				Kind:          kind,
				Repo:          repo,
				ReportPath:    repPath,
				ReportAbsPath: repAbs,
				FullDetail:    compactText(row.LocalNote),
			})
		}
	}

	if snap.Contributions != nil {
		for _, c := range snap.Contributions.Captain {
			taskID := c.Task
			if taskID == "" {
				taskID = c.ID
			}
			if taskID != "" && seenNeedYou[taskID] {
				continue
			}
			prNum := extractPRNum(c.URL)
			ctitle := c.Title
			if ctitle == "" && taskID != "" {
				ctitle = titleByID[taskID]
			}
			if ctitle == "" && prNum != "" {
				ctitle = titleByPR[prNum]
			}
			if ctitle == "" && prNum != "" {
				ctitle = "PR " + prNum
			}
			if ctitle == "" {
				ctitle = taskID
			}
			if ctitle == "" {
				ctitle = compactText(c.URL)
			}
			if ctitle == "" {
				continue
			}
			reason := compactText(c.Reason)
			low := strings.ToLower(reason)
			badge := "待拍板"
			if strings.Contains(low, "merge") || strings.Contains(reason, "合并") {
				badge = "待合并"
			}
			keyID := taskID
			if keyID == "" {
				keyID = prNum
			}
			if keyID == "" {
				keyID = ctitle
			}
			repo := repoByID[taskID]
			var wtPath string
			if t := tasksByID[taskID]; t != nil {
				if repo == "" {
					repo = shortenRepo("", t.Project)
				}
				if t.Paths != nil && t.Paths.Worktree != nil {
					wtPath = t.Paths.Worktree.Path
				}
			}
			items = append(items, Item{
				Key:          fmt.Sprintf("%s:%s:contrib:%s", src.Owner, SecNeedYou, keyID),
				ID:           taskID,
				Section:      SecNeedYou,
				Owner:        src.Owner,
				Title:        ctitle,
				Badge:        badge,
				BadgeKind:    BadgeAlert,
				Detail:       reason,
				FullDetail:   reason,
				PRNum:        prNum,
				PRURL:        c.URL,
				Repo:         repo,
				WorktreePath: wtPath,
				Actionable:   true,
			})
			if taskID != "" {
				seenNeedYou[taskID] = true
			}
		}
	}

	return items, nil
}

func Collect(fastOnly bool) FleetData {
	return CollectFrom(firstmateRoot(), firstmateHome(), fastOnly)
}

func CollectIncremental(prev *FleetData) FleetData {
	return CollectIncrementalFrom(firstmateRoot(), firstmateHome(), prev)
}

func CollectFrom(root, home string, fastOnly bool) FleetData {
	return collectImpl(root, home, fastOnly, nil)
}

func CollectIncrementalFrom(root, home string, prev *FleetData) FleetData {
	return collectImpl(root, home, false, prev)
}

func collectImpl(root, home string, fastOnly bool, prev *FleetData) FleetData {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	regFP := computeRegistryFingerprint(home)
	var sources []sourceSpec
	var errs []SourceError

	reuseSources := !fastOnly && prev != nil && !prev.FastOnly && len(prev.Homes) > 0 && prev.RegistryFP == regFP
	if reuseSources {
		sources = make([]sourceSpec, 0, len(prev.Owners))
		for _, owner := range prev.Owners {
			if hs, ok := prev.Homes[owner]; ok {
				sources = append(sources, hs.Source)
			} else {
				reuseSources = false
				break
			}
		}
	}
	if !reuseSources {
		sources, errs = discoverSources(ctx, root, home)
	}

	now := time.Now()
	preHomeFP := make([]string, len(sources))
	needFetch := make([]bool, len(sources))
	for i, src := range sources {
		if !src.Remote {
			preHomeFP[i] = computeHomeFingerprint(src.Home)
		}
		if fastOnly || !reuseSources {
			needFetch[i] = true
			continue
		}
		cached, ok := prev.Homes[src.Owner]
		if !ok || cached.Err != nil {
			needFetch[i] = true
			continue
		}
		if src.Remote {
			needFetch[i] = now.Sub(cached.UpdatedAt) >= 15*time.Second
		} else {
			needFetch[i] = preHomeFP[i] != cached.Fingerprint || now.Sub(cached.UpdatedAt) >= 60*time.Second
		}
	}

	homes := make(map[string]HomeSnapshot, len(sources))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i, src := range sources {
		if !needFetch[i] {
			homes[src.Owner] = prev.Homes[src.Owner]
			continue
		}
		wg.Add(1)
		go func(idx int, s sourceSpec, fp string) {
			defer wg.Done()
			items, err := fetchSource(ctx, root, home, s, fastOnly)
			mu.Lock()
			homes[s.Owner] = HomeSnapshot{
				Source:      s,
				Items:       items,
				Err:         err,
				Fingerprint: fp,
				UpdatedAt:   time.Now(),
			}
			mu.Unlock()
		}(i, src, preHomeFP[i])
	}
	wg.Wait()

	groups := make(map[SectionKey][]Item, len(SectionOrder))
	for _, sec := range SectionOrder {
		groups[sec] = nil
	}
	owners := make([]string, 0, len(sources))
	var localHomes []string
	hasRemote := false
	var fpBuf strings.Builder
	fmt.Fprintf(&fpBuf, "reg:%s;", regFP)
	for i, src := range sources {
		owners = append(owners, src.Owner)
		if src.Remote {
			hasRemote = true
		} else {
			localHomes = append(localHomes, src.Home)
			fmt.Fprintf(&fpBuf, "%s=[%s];", src.Home, preHomeFP[i])
		}
		hs := homes[src.Owner]
		if hs.Err != nil {
			errs = append(errs, SourceError{Owner: src.Owner, Message: hs.Err.Error()})
			continue
		}
		for _, it := range hs.Items {
			groups[it.Section] = append(groups[it.Section], it)
		}
	}

	// Sort Charted Next: dated items newest first, undated items retain order after dated.
	var dated, undated []Item
	for _, it := range groups[SecCharted] {
		if it.Date != "" {
			dated = append(dated, it)
		} else {
			undated = append(undated, it)
		}
	}
	sort.SliceStable(dated, func(i, j int) bool { return dated[i].Date > dated[j].Date })
	groups[SecCharted] = append(dated, undated...)

	// Sort Landed: newest completion date first.
	sort.SliceStable(groups[SecLanded], func(i, j int) bool {
		return groups[SecLanded][i].Date > groups[SecLanded][j].Date
	})

	return FleetData{
		Groups:      groups,
		Errors:      errs,
		Owners:      owners,
		LocalHomes:  localHomes,
		HasRemote:   hasRemote,
		FastOnly:    fastOnly,
		UpdatedAt:   time.Now(),
		RegistryFP:  regFP,
		Fingerprint: fpBuf.String(),
		Homes:       homes,
	}
}

func formatOnce(data FleetData) string {
	var b strings.Builder
	for _, e := range data.Errors {
		prefix := ""
		if e.Owner != "" {
			prefix = e.Owner + " · "
		}
		fmt.Fprintf(&b, "⚠ %s%s\n", prefix, e.Message)
	}
	for _, sec := range SectionOrder {
		rows := data.Groups[sec]
		if sec == SecLanded && len(rows) > 10 {
			rows = rows[:10]
		}
		fmt.Fprintf(&b, "%s  %d\n", SectionLabels[sec], len(rows))
		for _, it := range rows {
			tag := ""
			if it.Badge != "" {
				tag = "[" + it.Badge + "] "
			}
			pr := ""
			if it.PRNum != "" {
				pr = " (" + it.PRNum + ")"
			}
			fmt.Fprintf(&b, "  %s%s · %s%s\n", tag, it.Owner, it.Title, pr)
			if it.Detail != "" {
				prefix := "↳ "
				if it.Actionable && sec == SecNeedYou {
					prefix = "Your call · "
				}
				fmt.Fprintf(&b, "    %s%s\n", prefix, strings.ReplaceAll(it.Detail, "\n", " "))
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}
