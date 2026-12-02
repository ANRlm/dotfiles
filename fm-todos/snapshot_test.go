package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestUnderwayStatusMapping(t *testing.T) {
	// Phase 1 fast mode shows loading pill
	badge, kind, _, _, _, _ := underwayStatus(rawRecord{Title: "fix", Kind: "ship"}, nil, true)
	if badge != "同步" || kind != BadgeLoading {
		t.Fatalf("expected fast loading badge, got %q %v", badge, kind)
	}

	// Authoritative working + validating
	task := &rawTask{
		Kind: "ship",
		CurrentState: &struct {
			State  string `json:"state"`
			Source string `json:"source"`
			Detail string `json:"detail"`
		}{State: "working", Detail: "validating (running) · run: 01ABC"},
		PR: &struct {
			URL string `json:"url"`
		}{URL: "https://github.com/org/repo/pull/8941"},
	}
	badge, kind, detail, _, prNum, _ := underwayStatus(rawRecord{Title: "fix", Kind: "ship"}, task, false)
	if badge != "验证中" || kind != BadgeActive || prNum != "#8941" || detail != "validating (running)" {
		t.Fatalf("unexpected validating result: %q %v %q %q", badge, kind, prNum, detail)
	}

	// Unknown pane falls back to last_event_text and strips leading PR#
	task2 := &rawTask{
		Kind: "ship",
		CurrentState: &struct {
			State  string `json:"state"`
			Source string `json:"source"`
			Detail string `json:"detail"`
		}{State: "unknown", Detail: "harness state unavailable (unknown agy-regex)"},
		PR: &struct {
			URL string `json:"url"`
		}{URL: "https://github.com/org/repo/pull/2862"},
		Hints: &struct {
			LastEventText string `json:"last_event_text"`
		}{LastEventText: "paused [key=x] [at=1]: PR https://github.com/org/repo/pull/2862 已解决冲突，等待合并部署"},
	}
	badge, kind, detail, _, prNum, _ = underwayStatus(rawRecord{Title: "unify", Kind: "ship"}, task2, false)
	if badge != "待合并" || kind != BadgeWait || prNum != "#2862" || detail != "已解决冲突，等待合并部署" {
		t.Fatalf("unexpected fallback result: %q %v %q %q", badge, kind, prNum, detail)
	}
}

func TestIsLandedRecord(t *testing.T) {
	if isLandedRecord(rawRecord{State: "done", Structured: true, Kind: "ship", HoldKind: "captain"}) {
		t.Fatal("answered captain hold should not be landed")
	}
	if !isLandedRecord(rawRecord{
		State: "done", Structured: true, Kind: "ship", PRURL: "https://github.com/org/repo/pull/1",
		Completion: &struct {
			Date string `json:"date"`
			Verb string `json:"verb"`
		}{Verb: "merged"},
	}) {
		t.Fatal("merged PR should be landed")
	}
	if !isLandedRecord(rawRecord{State: "done", Structured: true, Kind: "scout", ReportPath: "data/a/report.md"}) {
		t.Fatal("reported scout should be landed")
	}
}

func TestWrapProseOpeningBracket(t *testing.T) {
	lines := wrapProse("核实：反馈「修复说明」在测试环境端到端可用（scout）", 42)
	for _, l := range lines {
		if strings.HasSuffix(l, "（") {
			t.Fatalf("opening bracket stranded at end of line: %#v", lines)
		}
	}
}

func TestTwoStageAndInteractions(t *testing.T) {
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 58, Height: 30})

	fast := FleetData{
		Groups: map[SectionKey][]Item{
			SecNeedYou: {},
			SecUnderway: {
				{Key: "main:underway:t1", ID: "t1", Section: SecUnderway, Owner: "main", Title: "修复构建", Badge: "同步", BadgeKind: BadgeLoading, Loading: true},
			},
			SecCharted: {},
			SecLanded:  {},
		},
		Owners:    []string{"main", "crew"},
		FastOnly:  true,
		UpdatedAt: time.Now(),
	}
	m.Update(fastDataMsg{data: fast})
	view1 := m.View()
	if !strings.Contains(view1, "修复构建") || !strings.Contains(view1, "同步") {
		t.Fatalf("phase 1 view missing fast data:\n%s", view1)
	}

	full := FleetData{
		Groups: map[SectionKey][]Item{
			SecNeedYou: {},
			SecUnderway: {
				{
					Key: "main:underway:t1", ID: "t1", Section: SecUnderway, Owner: "main",
					Title: "修复构建", Badge: "待合并", BadgeKind: BadgeWait,
					Detail: "14 项检查通过", FullDetail: "14 项检查通过，等待合并",
					PRNum: "#2864", PRURL: "https://github.com/org/repo/pull/2864",
					Kind: "ship", Repo: "lighthouser",
				},
			},
			SecCharted: {},
			SecLanded:  {},
		},
		Owners:    []string{"main", "crew"},
		FastOnly:  false,
		UpdatedAt: time.Now(),
	}
	m.Update(fullDataMsg{data: full})
	view2 := m.View()
	if !strings.Contains(view2, "待合并") || !strings.Contains(view2, "#2864") {
		t.Fatalf("phase 2 view missing enriched status:\n%s", view2)
	}

	// Late fast message after full must be ignored
	m.Update(fastDataMsg{data: fast})
	if m.data.FastOnly {
		t.Fatal("late fastDataMsg overwrote full data")
	}

	// Enter expands inline detail drawer
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	view3 := m.View()
	if !strings.Contains(view3, "lighthouser") || !strings.Contains(view3, "o 打开 PR") {
		t.Fatalf("expanded detail drawer missing metadata:\n%s", view3)
	}

	// Pressing 'c' folds the current section onto its header, Enter unfolds it again
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	viewFold := m.View()
	if !strings.Contains(viewFold, "▸ UNDERWAY") {
		t.Fatalf("expected folded UNDERWAY header, got:\n%s", viewFold)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	viewUnfold := m.View()
	if !strings.Contains(viewUnfold, "▾ UNDERWAY") {
		t.Fatalf("expected unfolded UNDERWAY header, got:\n%s", viewUnfold)
	}

	// Search filters items
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "不存在的关键词" {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	view4 := m.View()
	if !strings.Contains(view4, "未找到匹配") {
		t.Fatalf("search empty state missing:\n%s", view4)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.query != "" || m.searching {
		t.Fatal("esc should clear search")
	}
}

func TestStalenessTimelineYankAndFingerprint(t *testing.T) {
	now := time.Unix(1796213144, 0)
	if age, stale := formatAge(now.Add(-30*time.Second), now); age != "" || stale {
		t.Fatalf("expected empty age under 1m, got %q %v", age, stale)
	}
	if age, stale := formatAge(now.Add(-25*time.Minute), now); age != "25m" || stale {
		t.Fatalf("expected 25m non-stale, got %q %v", age, stale)
	}
	if age, stale := formatAge(now.Add(-2*time.Hour), now); age != "2h" || !stale {
		t.Fatalf("expected 2h stale, got %q %v", age, stale)
	}

	// Timeline reads newest-first with timestamps
	tmp := t.TempDir()
	stateDir := filepath.Join(tmp, "state")
	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	statusPath := filepath.Join(stateDir, "demo.status")
	content := strings.Join([]string{
		"working [at=1796200000]: started branch",
		"paused [key=x] [at=1796208000]: waiting for review",
	}, "\n") + "\n"
	if err := os.WriteFile(statusPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	tl, newest := readStatusTimeline(tmp, "demo", 5)
	if len(tl) != 2 || tl[0].Verb != "paused" || tl[1].Verb != "working" {
		t.Fatalf("unexpected timeline: %#v", tl)
	}
	if newest.Unix() != 1796208000 {
		t.Fatalf("unexpected newest timestamp: %d", newest.Unix())
	}

	// Yank payload short and full
	it := Item{
		ID: "lh-audit", Owner: "lighthouser-erp", Title: "审计页优化",
		PRNum: "#2864", PRURL: "https://github.com/org/repo/pull/2864",
	}
	txt, label := yankPayload(it, false)
	if txt != it.PRURL || label != "PR #2864" {
		t.Fatalf("unexpected short yank: %q %q", txt, label)
	}
	fullTxt, fullLabel := yankPayload(it, true)
	if !strings.Contains(fullTxt, "[lighthouser-erp] lh-audit (PR #2864)") || fullLabel != "任务上下文" {
		t.Fatalf("unexpected full yank: %q %q", fullTxt, fullLabel)
	}

	// Local fingerprint detects status file mutation
	fp1 := computeLocalFingerprint(tmp, []string{tmp})
	if err := os.WriteFile(statusPath, []byte(content+"done [at=1796210000]: merged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fp2 := computeLocalFingerprint(tmp, []string{tmp})
	if fp1 == fp2 {
		t.Fatal("expected fingerprint change after status file update")
	}
}

func TestAnsweredNoiseCleanupTitleAndHitZones(t *testing.T) {
	// answered: + [truncated] cleanup + harness busy fallback
	verb, body := parseEvent("resolved [key=k] [at=1]: answered: 直接开 PR 并清理旧表 [truncated]")
	if verb != "resolved" || body != "已答复 · 直接开 PR 并清理旧表" {
		t.Fatalf("unexpected cleaned event: %q %q", verb, body)
	}

	task := &rawTask{
		Kind: "ship",
		CurrentState: &struct {
			State  string `json:"state"`
			Source string `json:"source"`
			Detail string `json:"detail"`
		}{State: "working", Detail: "harness busy (agy-regex)"},
		Hints: &struct {
			LastEventText string `json:"last_event_text"`
		}{LastEventText: "resolved [at=1]: answered: 按方案 A1 推进"},
	}
	badge, _, detail, _, _, _ := underwayStatus(rawRecord{Title: "prompt", Kind: "ship"}, task, false)
	if badge != "进行中" || detail != "已答复 · 按方案 A1 推进" {
		t.Fatalf("expected event body over generic harness busy, got %q %q", badge, detail)
	}

	// Precompiled stripLeadingPR only strips matching PR number
	if got := stripLeadingPR("PR #2864 已开且检查通过", "#2864"); got != "已开且检查通过" {
		t.Fatalf("unexpected stripLeadingPR match: %q", got)
	}
	if got := stripLeadingPR("PR #9999 已开", "#2864"); got != "PR #9999 已开" {
		t.Fatalf("should not strip mismatched PR number: %q", got)
	}

	// Window title updates with Need You count
	m := newModel()
	m.Update(tea.WindowSizeMsg{Width: 58, Height: 30})
	dataWithCall := FleetData{
		Groups: map[SectionKey][]Item{
			SecNeedYou: {
				{Key: "main:need_you:n1", ID: "n1", Section: SecNeedYou, Owner: "main", Title: "拍板项", Badge: "待拍板", BadgeKind: BadgeAlert, Actionable: true},
			},
			SecUnderway: {
				{Key: "crew:underway:u1", ID: "u1", Section: SecUnderway, Owner: "crew", Title: "进行项", Badge: "待合并", BadgeKind: BadgeWait, PRNum: "#42", PRURL: "https://github.com/org/repo/pull/42"},
			},
			SecCharted: {},
			SecLanded:  {},
		},
		Owners:    []string{"main", "crew"},
		UpdatedAt: time.Now(),
	}
	if got := windowTitleFor(&dataWithCall); got != "[1!] FirstMate" {
		t.Fatalf("expected alert title, got %q", got)
	}
	if cmd := m.applyData(dataWithCall, true); cmd == nil {
		t.Fatal("expected SetWindowTitle cmd when Need You appears")
	}
	if cmd := m.syncWindowTitle(); cmd != nil {
		t.Fatal("expected nil cmd when title is unchanged")
	}

	// Pure buildLayout produces accurate hit zones for tabs, headers, cards, and PR links
	lay := m.buildLayout()
	if len(lay.tabZones) != 3 || lay.tabZones[1].target != "main" {
		t.Fatalf("unexpected tabZones: %#v", lay.tabZones)
	}
	if len(lay.headerZones) != 4 || len(lay.cardZones) != 2 || len(lay.linkZones) != 1 {
		t.Fatalf("unexpected zones: headers=%d cards=%d links=%d", len(lay.headerZones), len(lay.cardZones), len(lay.linkZones))
	}
	// Apply view then click on the `crew` tab zone via mouse message
	m.View()
	crewTab := m.tabZones[2]
	m.Update(tea.MouseMsg{X: crewTab.x0, Y: 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.selectedTab != "crew" {
		t.Fatalf("expected clicking crew tab to switch tab, got %q", m.selectedTab)
	}
}

func TestIncrementalRefreshReusesUnchangedHome(t *testing.T) {
	tmp := t.TempDir()
	mainHome := filepath.Join(tmp, "main")
	mateHome := filepath.Join(tmp, "mate")
	for _, h := range []string{mainHome, mateHome} {
		if err := os.MkdirAll(filepath.Join(h, "data"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(h, "state"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(mainHome, "data/secondmates.md"),
		[]byte("- crew - Demo (home: "+mateHome+"; scope: Demo; projects: demo; added 2026-12-01)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mainHome, "data/backlog.md"),
		[]byte("# Backlog\n\n## In flight\n- [ ] m1 - 主队任务\n\n## Queued\n\n## Done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mateHome, "data/backlog.md"),
		[]byte("# Backlog\n\n## In flight\n- [ ] c1 - 二队旧任务\n\n## Queued\n\n## Done\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	root := firstmateRoot()
	first := CollectFrom(root, mainHome, false)
	if len(first.Errors) != 0 {
		t.Fatalf("unexpected initial errors: %#v", first.Errors)
	}
	mainStamp := first.Homes["main"].UpdatedAt
	crewStamp := first.Homes["crew"].UpdatedAt

	// Mutate ONLY mateHome backlog; main should be reused without re-fetching!
	time.Sleep(15 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(mateHome, "data/backlog.md"),
		[]byte("# Backlog\n\n## In flight\n- [ ] c1 - 二队新任务\n\n## Queued\n\n## Done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := CollectIncrementalFrom(root, mainHome, &first)
	if len(second.Errors) != 0 {
		t.Fatalf("unexpected incremental errors: %#v", second.Errors)
	}
	if !second.Homes["main"].UpdatedAt.Equal(mainStamp) {
		t.Fatalf("expected unchanged main home to be reused (before=%v after=%v)", mainStamp, second.Homes["main"].UpdatedAt)
	}
	if !second.Homes["crew"].UpdatedAt.After(crewStamp) {
		t.Fatalf("expected mutated crew home to be refreshed")
	}
	foundNew := false
	for _, it := range second.Groups[SecUnderway] {
		if it.Title == "二队新任务" {
			foundNew = true
		}
	}
	if !foundNew {
		t.Fatalf("expected incremental refresh to pick up 二队新任务, got %#v", second.Groups[SecUnderway])
	}
}
