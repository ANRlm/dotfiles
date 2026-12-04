package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestCanvasWideAndJunctions(t *testing.T) {
	c := NewCanvas(20, 6)
	st := CellStyle{FG: "#34D399"}
	c.DrawHWire(2, 10, 2, 2, st)
	c.DrawVWire(6, 0, 4, 2, st)

	if got := c.cells[c.idx(6, 2)].Rune; got != '┼' {
		t.Fatalf("expected junction '┼', got %q", got)
	}
	if got := c.cells[c.idx(2, 2)].Rune; got != '─' {
		t.Fatalf("expected '─' at left end, got %q", got)
	}

	c.DrawText(0, 5, 10, "知识库实施任务", CellStyle{FG: "#FFFFFF"})
	out := c.RenderViewport(1, 5, 6, 1)
	if strings.ContainsRune(out, '知') {
		t.Fatalf("expected half-clipped CJK rune to be blanked, got %q", out)
	}
	if !strings.ContainsRune(out, '识') {
		t.Fatalf("expected intact second CJK rune '识', got %q", out)
	}
}

func TestCanvasWirePriorityMerge(t *testing.T) {
	c := NewCanvas(10, 3)
	low := CellStyle{FG: "#3E3A54"}
	high := CellStyle{FG: "#F59E0B", Bold: true}
	c.DrawHWire(1, 8, 1, 1, low)
	c.DrawHWire(1, 4, 1, 4, high)

	if got := c.cells[c.idx(2, 1)].Style.FG; got != "#F59E0B" {
		t.Fatalf("expected high-priority alert wire color, got %q", got)
	}
	if got := c.cells[c.idx(6, 1)].Style.FG; got != "#3E3A54" {
		t.Fatalf("expected low-priority wire color outside alert segment, got %q", got)
	}
}

func TestCleanHumanSummary(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			"child audit-wxid-hint done: PR https://github.com/org/repo/pull/2952 pr=https://github.com/org/repo/pull/2952 mode=direct-PR yolo=on (via-helper)",
			"PR #2952",
		},
		{
			"EXPOSURE ALERT (before fix): current compiler exposes empty permissions",
			"暴露告警：current compiler exposes empty permissions",
		},
		{
			"merged lig-2253-card-verify PR #2962",
			"已合入 PR #2962",
		},
	}
	for _, tc := range cases {
		if got := cleanHumanSummary(tc.in); got != tc.want {
			t.Errorf("cleanHumanSummary(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Done workers are 待合并/待收尾: still unfinished, so they are never folded away.
func TestDoneWorkersAlwaysVisible(t *testing.T) {
	sc := BuildScene(DemoTopology(), MakePalette(true), LayoutOptions{ViewWidth: 132, Now: time.Now()})
	if _, ok := sc.ByKey["worker:lighthouser-erp:audit-wxid"]; !ok {
		t.Fatalf("ready-to-merge worker audit-wxid must be visible without any toggle")
	}
}

func TestFocusChainAndStale(t *testing.T) {
	now := time.Now()
	topo := DemoTopology()
	pal := MakePalette(true)
	sc := BuildLayout(topo, LayoutOptions{
		ViewWidth: 136,
		Now:       now,
	})

	fc := computeFocusContext(sc, "worker:kb:kb-5-docs")
	if !fc.Active {
		t.Fatalf("expected focus dimming active when a worker is selected")
	}
	for _, want := range []string{"worker:kb:kb-5-docs", "sm:kb", "firstmate", "captain"} {
		if !fc.Chain[want] {
			t.Fatalf("expected %s in focused ancestor chain", want)
		}
	}

	for f := 0; f < 4; f++ {
		RenderScene(sc, pal, RenderOptions{
			SelectedKey: "worker:kb:kb-5-docs",
			AnimFrame:   f,
			Now:         now,
		})
	}

	staleWorker := topo.SecondMates[0].Workers[2]
	if !staleWorker.IsStale(now) {
		t.Fatalf("expected 38m active worker %s to be marked stale", staleWorker.ID)
	}
}

func TestInspectorAndListView(t *testing.T) {
	m := newModel(appConfig{Demo: true})
	m.width = 136
	m.height = 38
	m.rebuildLayout()

	// Inspector for Second Mate should show Scope, Projects, and child workers.
	smLines := strings.Join(m.buildInspectorLines(m.topo.SecondMates[0].Mate, 48), "\n")
	for _, want := range []string{"配置与职责", "Lighthouser", "旗下 Worker"} {
		if !strings.Contains(smLines, want) {
			t.Fatalf("secondmate inspector missing %q", want)
		}
	}

	// Inspector for Worker should show full detail and timeline.
	wLines := strings.Join(m.buildInspectorLines(m.topo.SecondMates[0].Workers[0], 48), "\n")
	for _, want := range []string{"任务信息", "当前进展", "动态时间线", "HTTP 400"} {
		if !strings.Contains(wLines, want) {
			t.Fatalf("worker inspector missing %q", want)
		}
	}

	// Narrow screen switches automatically to fm-todos style vertical list view.
	m.width = 72
	m.height = 48
	if m.isGraphMode() {
		t.Fatalf("expected narrow terminal (72 cols) to use list view")
	}
	m.rebuildListIndex()
	listOut := m.renderListView()
	for _, want := range []string{"NEED YOU", "UNDERWAY", "CHARTED NEXT", "LANDED", "All", "lighthouser-erp"} {
		if !strings.Contains(listOut, want) {
			t.Fatalf("vertical list view missing %q", want)
		}
	}

	// yazi model: Tab opens details (spot), J/K scroll them, j/k keep moving the selection and the details follow.
	m.width = 136
	m.height = 18
	m.layoutMode = LayoutGraph
	m.selectedKey = "sm:lighthouser-erp"
	m.rebuildLayout()
	m.handleGraphKey(tea.KeyMsg{Type: tea.KeyTab})
	if !m.showDetail {
		t.Fatalf("expected Tab to open details")
	}
	m.handleGraphKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'J'}})
	if m.selectedKey != "sm:lighthouser-erp" || m.inspectorOff <= 0 {
		t.Fatalf("expected J to scroll details without moving, got %q offset %d", m.selectedKey, m.inspectorOff)
	}
	m.handleGraphKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if m.selectedKey == "sm:lighthouser-erp" || !m.showDetail || m.inspectorOff != 0 {
		t.Fatalf("expected j to move selection with details still open and reset, got %q open=%v off=%d", m.selectedKey, m.showDetail, m.inspectorOff)
	}
	m.handleGraphKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.showDetail {
		t.Fatalf("expected Esc to close details")
	}
	m.handleGraphKey(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.showDetail {
		t.Fatalf("expected Enter to open details too")
	}
}

func TestBuildSceneNoOverlap(t *testing.T) {
	topo := DemoTopology()
	pal := MakePalette(true)
	sc := BuildScene(topo, pal, LayoutOptions{
		ViewWidth:   136,
		Collapsed:   map[string]bool{},
		SelectedKey: "firstmate",
		Now:         time.Now(),
	})
	for i := 0; i < len(sc.Nodes); i++ {
		for j := i + 1; j < len(sc.Nodes); j++ {
			a, b := sc.Nodes[i].Rect, sc.Nodes[j].Rect
			if rectsOverlap(a, b) {
				t.Fatalf("nodes %s %+v and %s %+v overlap", sc.Nodes[i].Node.Key, a, sc.Nodes[j].Node.Key, b)
			}
		}
	}
	for _, sn := range sc.Nodes {
		hit := sc.NodeAt(sn.Rect.CenterX(), sn.Rect.Y+1)
		if hit == nil || hit.Node.Key != sn.Node.Key {
			t.Fatalf("NodeAt failed for %s: got %+v", sn.Node.Key, hit)
		}
	}
}

func rectsOverlap(a, b Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

func TestReadMetaDirAndRegistryDetails(t *testing.T) {
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "state")
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := "harness=pi\nmodel=gpt-6.2-astra\neffort=high\nbackend=rex\n"
	if err := os.WriteFile(filepath.Join(stateDir, "kb.meta"), []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := "- kb - 知识库组 (home: /tmp/kb; scope: 知识库编译与发布; projects: knowledge-base, lighthouser; added 2026-12-03)\n"
	if err := os.WriteFile(filepath.Join(dataDir, "secondmates.md"), []byte(reg), 0o644); err != nil {
		t.Fatal(err)
	}
	metas := readMetaDir(dir)
	got, ok := metas["kb"]
	if !ok || got.Harness != "pi" || got.Model != "gpt-6.2-astra" || got.Effort != "high" {
		t.Fatalf("unexpected meta: %+v", got)
	}
	rm := readSecondMateRegistryDetails(dir)
	if rm["kb"].Scope != "知识库编译与发布" || len(rm["kb"].Projects) != 2 {
		t.Fatalf("unexpected registry details: %+v", rm["kb"])
	}
}

func TestAlertRollupMatchesMergeAndFiltersUnavailableProbe(t *testing.T) {
	w := &TopoNode{
		Key: "worker:kb:contrib:kb-3-impl", ID: "kb-3-impl", Role: RoleWorker, Owner: "kb",
		Title: "知识库 3/5 实施", Badge: BadgeMerge, Status: StatusAlert, Actionable: true, IsContrib: true,
		Summary: "checks green; merge approval needed",
	}
	word, prefix, edge := alertRollupLabels([]*TopoNode{w})
	if word != "待合并" || prefix != "待合并：" || edge != "待合并" {
		t.Fatalf("expected merge rollup labels, got (%q, %q, %q)", word, prefix, edge)
	}

	// Mixed alert badges fall back cleanly to neutral "待处理".
	w2 := &TopoNode{Badge: "待拍板", Status: StatusAlert, Actionable: true}
	word2, prefix2, edge2 := alertRollupLabels([]*TopoNode{w, w2})
	if word2 != "待处理" || prefix2 != "待处理：" || edge2 != "待你处理" {
		t.Fatalf("expected neutral mixed rollup labels, got (%q, %q, %q)", word2, prefix2, edge2)
	}

	// SecondMate with unavailable probe detail must fall back to last_event, never leak raw probe error.
	smTask := &rawTask{
		ID: "kb", Kind: "secondmate", Harness: "pi",
		CurrentState: &struct {
			State  string `json:"state"`
			Source string `json:"source"`
			Detail string `json:"detail"`
		}{State: "unknown", Source: "none", Detail: "no current-state source available"},
		Hints: &struct {
			PendingDecision bool   `json:"pending_decision"`
			BlockedEvent    bool   `json:"blocked_event"`
			LastEventText   string `json:"last_event_text"`
		}{LastEventText: "resolved [key=kb-3]: answered: PR #41 已合入 main，继续重做 PR #42"},
	}
	smNode := buildSecondMateNode(sourceSpec{Owner: "kb", Home: "/tmp/kb"}, "sm:kb", smTask, nil, metaInfo{Harness: "pi"}, timelineCache{}, NodeStats{NeedYou: 1, TotalWorkers: 1}, []*TopoNode{w}, []*TopoNode{w}, nil, false)
	if smNode.Badge != "1 待合并" {
		t.Fatalf("expected secondmate badge '1 待合并', got %q", smNode.Badge)
	}
	if strings.Contains(smNode.Summary, "no current-state source available") {
		t.Fatalf("secondmate summary leaked unavailable probe text: %q", smNode.Summary)
	}
	if !strings.Contains(smNode.Summary, "PR #41") {
		t.Fatalf("expected secondmate summary to fall back to last_event, got %q", smNode.Summary)
	}
}

func TestWorkerStageProgressAndCompactCards(t *testing.T) {
	cases := []struct {
		name       string
		node       TopoNode
		wantFilled int
		wantTotal  int
	}{
		{"ship dev", TopoNode{Kind: "ship", Status: StatusActive, Badge: BadgeWorking}, 1, 4},
		{"ship with PR", TopoNode{Kind: "ship", Status: StatusActive, Badge: BadgeWorking, PRNum: "#42"}, 2, 4},
		{"ship ci", TopoNode{Kind: "ship", Status: StatusActive, Badge: BadgeCI}, 2, 4},
		{"ship review", TopoNode{Kind: "ship", Status: StatusWait, Badge: BadgeReview}, 3, 4},
		{"ship merge ready", TopoNode{Kind: "ship", Status: StatusAlert, Badge: BadgeMerge}, 4, 4},
		{"ship done", TopoNode{Kind: "ship", Status: StatusDone, Badge: BadgeMerge}, 4, 4},
		{"scout researching with prefilled report path", TopoNode{Kind: "scout", Status: StatusActive, Badge: BadgeScouting, ReportPath: "/tmp/report.md"}, 1, 2},
		{"scout done", TopoNode{Kind: "scout", Status: StatusDone, Badge: BadgeWrapUp, ReportPath: "/tmp/report.md"}, 2, 2},
	}
	for _, tc := range cases {
		f, tot := workerStageProgress(&tc.node)
		if f != tc.wantFilled || tot != tc.wantTotal {
			t.Errorf("%s: workerStageProgress = (%d, %d), want (%d, %d)", tc.name, f, tot, tc.wantFilled, tc.wantTotal)
		}
	}

	// Quiet palette: normal states have no background fill; only alert/offline highlight.
	pal := MakePalette(true)
	if pal.PillActiveBG != "" || pal.PillWaitBG != "" || pal.PillDoneBG != "" {
		t.Fatalf("expected quiet palette without BG pills for normal states, got active=%q wait=%q done=%q", pal.PillActiveBG, pal.PillWaitBG, pal.PillDoneBG)
	}
	if pal.PillAlertBG == "" {
		t.Fatalf("expected alert pill background highlight to remain active")
	}

	// Compact 2-line interior card height (4 rows without BlockedBy, 5 with BlockedBy).
	if h := workerCardHeight(&TopoNode{}); h != 4 {
		t.Fatalf("expected compact worker card height 4, got %d", h)
	}
	if h := workerCardHeight(&TopoNode{BlockedBy: []string{"kb-2"}}); h != 5 {
		t.Fatalf("expected blocked worker card height 5, got %d", h)
	}
}

func TestLandedFullCountAndTimestampOrder(t *testing.T) {
	// Verify readOutcomeTimes keeps latest epoch per task.
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	jsonl := `{"task":"a","epoch":1700000100}
{"task":"b","epoch":1700000500}
{"task":"a","epoch":1700000900}
`
	if err := os.WriteFile(filepath.Join(stateDir, "branch-outcomes.jsonl"), []byte(jsonl), 0o644); err != nil {
		t.Fatal(err)
	}
	ot := readOutcomeTimes(dir)
	if ot["a"].Unix() != 1700000900 || ot["b"].Unix() != 1700000500 {
		t.Fatalf("unexpected outcome times: %+v", ot)
	}

	// Verify listGroups keeps all >10 landed items and sorts same-day items newest-first by LastActivityAt.
	m := newModel(appConfig{Demo: true})
	var landed []*TopoNode
	for i := 0; i < 12; i++ {
		landed = append(landed, &TopoNode{
			Key:            "landed:erp:" + string(rune('a'+i)),
			Owner:          "lighthouser-erp",
			Title:          "older",
			Date:           "2026-12-03",
			LastActivityAt: time.Unix(1700000000+int64(i*60), 0),
			IsLanded:       true,
		})
	}
	newest := &TopoNode{
		Key:            "landed:kb:kb-4-slim",
		Owner:          "kb",
		Title:          "知识库 4/5：仓库瘦身",
		Date:           "2026-12-03",
		LastActivityAt: time.Unix(1700009999, 0),
		IsLanded:       true,
	}
	m.topo = &FleetTopology{
		Owners:       []string{"main", "lighthouser-erp", "kb"},
		DirectLanded: []*TopoNode{},
		SecondMates: []*SecondMateGroup{
			{Mate: &TopoNode{Key: "sm:lighthouser-erp", Owner: "lighthouser-erp"}, Landed: landed},
			{Mate: &TopoNode{Key: "sm:kb", Owner: "kb"}, Landed: []*TopoNode{newest}},
		},
	}
	groups := m.listGroups()
	got := groups[SecLanded]
	if len(got) != 13 {
		t.Fatalf("expected all 13 landed items without 10-item cap, got %d", len(got))
	}
	if got[0].Key != "landed:kb:kb-4-slim" {
		t.Fatalf("expected newest same-day landed item first, got %s", got[0].Key)
	}
	if got := windowTitleFor(&FleetTopology{NeedYouItems: []*TopoNode{{Key: "a"}}}); got != "[1!] FirstMate" {
		t.Fatalf("expected alert window title, got %q", got)
	}
	if got := windowTitleFor(&FleetTopology{}); got != "FirstMate" {
		t.Fatalf("expected quiet window title, got %q", got)
	}
}

func TestListViewDedupeSubtitleAndScrollbar(t *testing.T) {
	now := time.Date(2026, 12, 3, 17, 30, 0, 0, time.Local)
	todayItem := &TopoNode{
		Key: "landed:kb:kb-4-slim", ID: "kb-4-slim", Owner: "kb", Title: "仓库瘦身",
		Date: "2026-12-03", LastActivityAt: time.Date(2026, 12, 3, 17, 11, 0, 0, time.Local),
		PRNum: "#43", IsLanded: true,
	}
	prevItem := &TopoNode{
		Key: "landed:main:old", ID: "old", Owner: "main", Title: "昨日任务",
		Date: "2026-12-02", LastActivityAt: time.Date(2026, 12, 2, 16, 0, 0, 0, time.Local),
		IsLanded: true,
	}
	if got := formatLandedTime(todayItem, now); got != "17:11" {
		t.Fatalf("expected today landed time 17:11, got %q", got)
	}
	if got := formatLandedTime(prevItem, now); got != "12-02" {
		t.Fatalf("expected earlier landed time 12-02, got %q", got)
	}
	if got := cleanListSubtitle(&TopoNode{PRNum: "#44", Summary: "PR #44"}); got != "" {
		t.Fatalf("expected redundant PR subtitle stripped, got %q", got)
	}
	if got := cleanListSubtitle(&TopoNode{PRNum: "#44", Summary: "PR #44 · checks green"}); got != "checks green" {
		t.Fatalf("expected leading PR prefix stripped, got %q", got)
	}

	// Verify NEED YOU item is not duplicated in UNDERWAY.
	m := newModel(appConfig{Demo: true})
	m.width = 72
	m.height = 14 // force scrollbar overflow
	sharedAlert := &TopoNode{
		Key: "worker:kb:kb-2", ID: "kb-2", Owner: "kb", Title: "知识库 2/5",
		Badge: BadgeMerge, Status: StatusAlert, PRNum: "#44", Actionable: true, Summary: "checks green",
	}
	activeWorker := &TopoNode{
		Key: "worker:erp:w1", ID: "w1", Owner: "lighthouser-erp", Title: "普通任务",
		Badge: BadgeWorking, Status: StatusActive, Kind: "ship", PRNum: "#2970", Summary: "PR #2970",
	}
	m.topo = &FleetTopology{
		Owners:       []string{"main", "lighthouser-erp", "kb"},
		NeedYouItems: []*TopoNode{sharedAlert},
		SecondMates: []*SecondMateGroup{
			{Mate: &TopoNode{Key: "sm:lighthouser-erp", Owner: "lighthouser-erp"}, Workers: []*TopoNode{activeWorker}},
			{Mate: &TopoNode{Key: "sm:kb", Owner: "kb"}, Workers: []*TopoNode{sharedAlert}, Landed: []*TopoNode{todayItem, prevItem}},
		},
	}
	groups := m.listGroups()
	if len(groups[SecNeedYou]) != 1 || len(groups[SecUnderway]) != 1 {
		t.Fatalf("expected 1 NeedYou and 1 deduped Underway, got need=%d underway=%d", len(groups[SecNeedYou]), len(groups[SecUnderway]))
	}
	m.rebuildListIndex()
	out := m.renderListView()
	for _, want := range []string{"·1", "● 进行中", "●●○○", "┃"} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered list view missing %q", want)
		}
	}
}

// directOnlyTopology turns the demo fleet into one where First Mate owns every worker directly.
func directOnlyTopology() *FleetTopology {
	topo := DemoTopology()
	topo.DirectWorkers = nil
	for _, g := range topo.SecondMates {
		for _, w := range g.Workers {
			w.ParentKey = "firstmate"
			topo.DirectWorkers = append(topo.DirectWorkers, w)
		}
	}
	topo.SecondMates = nil
	return topo
}

func TestFlatLayoutWithoutSecondMates(t *testing.T) {
	topo := directOnlyTopology()
	sc := BuildScene(topo, MakePalette(true), LayoutOptions{ViewWidth: 132, Collapsed: map[string]bool{"sm:main": true}, Now: time.Now()})
	if testing.Verbose() {
		t.Log("\n" + regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(sc.Canvas.RenderFull(), ""))
	}
	if _, ok := sc.ByKey["sm:main"]; ok {
		t.Fatalf("synthetic main (直属) node should not exist without Second Mates")
	}
	rows := map[int]bool{}
	workers := 0
	for i, sn := range sc.Nodes {
		if sn.Level != 3 {
			continue
		}
		workers++
		rows[sn.Row] = true
		for _, o := range sc.Nodes[i+1:] {
			if rectsOverlap(sn.Rect, o.Rect) {
				t.Fatalf("%s overlaps %s", sn.Node.Key, o.Node.Key)
			}
		}
		for _, st := range sc.Stubs {
			if rectsOverlap(sn.Rect, st.Rect) {
				t.Fatalf("%s overlaps stub", sn.Node.Key)
			}
		}
	}
	if workers < 4 || len(rows) < 2 {
		t.Fatalf("expected a multi-row grid, got %d workers in %d rows", workers, len(rows))
	}
	if sc.CanvasW > 132 {
		t.Fatalf("grid should fit the view width, canvas is %d", sc.CanvasW)
	}

	m := &model{scene: sc, selectedKey: "firstmate", collapsed: map[string]bool{}}
	m.moveVertical(1)
	first := m.selectedKey
	if sc.ByKey[first].Row != 0 || sc.ByKey[first].Col != 0 {
		t.Fatalf("down from First Mate should land on the first task, got %s", first)
	}
	m.moveHorizontal(1)
	if sc.ByKey[m.selectedKey].Col != 1 {
		t.Fatalf("right should move to column 1, got %s", m.selectedKey)
	}
	m.moveVertical(-1)
	if m.selectedKey != "firstmate" {
		t.Fatalf("up from a first-row task should return to First Mate, got %s", m.selectedKey)
	}
}
