package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestTermTargetFromMeta(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"rx.meta":   "window=s:b\nbackend=rex\nrex_server=unix:///tmp/rex.sock\nrex_session_id=session:1\nrex_block_id=block:9\n",
		"hd.meta":   "window=x\nbackend=herdr\nherdr_session=fm\nherdr_tab_id=tab-3\nherdr_pane_id=p\n",
		"tm.meta":   "window=fm:lig-1\n",
		"gone.meta": "window=leftover:fm-gone\n",
		"odd.meta":  "window=w\nbackend=zellij\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(state, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := readMetaDir(dir)
	want := map[string]TermTarget{
		"rx":   {Backend: "rex", Server: "unix:///tmp/rex.sock", Session: "session:1", Target: "block:9"},
		"hd":   {Backend: "herdr", Session: "fm", Target: "tab-3"},
		"tm":   {Backend: "tmux", Target: "fm:lig-1"},
		"gone": {},
		"odd":  {},
	}
	for id, w := range want {
		if got := m[id].Term; got != w {
			t.Errorf("%s: Term = %+v, want %+v", id, got, w)
		}
	}
}

func TestFilterTopology(t *testing.T) {
	topo := DemoTopology()
	if filterTopology(topo, "  ") != topo {
		t.Fatal("blank query must return the original topology")
	}
	f := filterTopology(topo, "NAPCAT codex")
	if got := matchCount(f); got != 1 {
		t.Fatalf("expected one NapCat task, got %d", got)
	}
	if len(f.SecondMates) != 1 || f.SecondMates[0].Mate.ID != "lighthouser-erp" {
		t.Fatalf("only the lane holding the match should survive, got %d lanes", len(f.SecondMates))
	}
	if len(topo.SecondMates[0].Workers) < 2 {
		t.Fatal("filtering must not mutate the source topology")
	}
	// A matching Second Mate keeps its whole lane.
	if g := filterTopology(topo, "icsuper"); len(g.SecondMates) != 1 || g.SecondMates[0].Mate.ID != "icsuper" {
		t.Fatalf("mate match should keep its lane: %+v", g.SecondMates)
	}
}

func TestQueuedStubAndDependencyBracket(t *testing.T) {
	sc := BuildLayout(DemoTopology(), LayoutOptions{ViewWidth: 150, Now: time.Now()})
	queued := false
	for _, st := range sc.Stubs {
		if st.Kind == StubQueued && strings.Contains(st.Text, "排期") {
			queued = true
		}
	}
	if !queued {
		t.Fatal("expected a queued stub for lanes with scheduled tasks")
	}
	var dep *EdgeSpec
	for i := range sc.Edges {
		if sc.Edges[i].Dep {
			dep = &sc.Edges[i]
		}
	}
	if dep == nil {
		t.Fatal("expected a dependency bracket between same-lane blocked and blocker workers")
	}
	fc := computeFocusContext(sc, dep.FromKey)
	if !fc.Chain[dep.ToKey] {
		t.Fatal("selecting a blocked worker should keep its blocker highlighted")
	}
}

func TestFooterAndKeys(t *testing.T) {
	m := newModel(appConfig{Demo: true})
	m.topo, m.rawTopo = directOnlyTopology(), directOnlyTopology()
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m.moveVertical(1) // first direct task
	foot := m.renderFooter()
	if strings.Contains(foot, "Space") {
		t.Fatalf("direct tasks cannot fold, footer should not offer Space: %q", foot)
	}
	if !strings.Contains(foot, "? 帮助") || !strings.Contains(foot, "f 过滤") {
		t.Fatalf("footer should always advertise help and filter: %q", foot)
	}

	key := func(s string) tea.KeyMsg {
		switch s {
		case "esc":
			return tea.KeyMsg{Type: tea.KeyEsc}
		case "enter":
			return tea.KeyMsg{Type: tea.KeyEnter}
		}
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
	m.Update(key("f"))
	for _, r := range "napcat" {
		m.Update(key(string(r)))
	}
	if !m.filtering || matchCount(m.topo) != 1 {
		t.Fatalf("live filter should narrow to 1 task, got %d", matchCount(m.topo))
	}
	m.Update(key("enter"))
	if m.filtering || m.filter != "napcat" {
		t.Fatal("enter keeps the filter and leaves input mode")
	}
	m.Update(key("esc"))
	if m.filter != "" || matchCount(m.topo) != matchCount(m.rawTopo) {
		t.Fatal("esc clears the filter")
	}

	m.Update(key("?"))
	if !m.showHelp || !strings.Contains(m.View(), "快捷键") {
		t.Fatal("? opens the help overlay")
	}
	m.Update(key("q"))
	if m.showHelp {
		t.Fatal("any key closes help without quitting")
	}
}

func TestHealthWarning(t *testing.T) {
	m := newModel(appConfig{})
	topo := DemoTopology()
	topo.Errors = []SourceError{{Owner: "kb", Message: "ssh: timeout\nmore"}}
	m.setTopo(topo)
	m.lastFullAt = time.Now().Add(-10 * time.Minute)
	w := m.healthWarning()
	for _, want := range []string{"1 个数据源读取失败（kb: ssh: timeout）", "未刷新"} {
		if !strings.Contains(w, want) {
			t.Fatalf("warning %q missing %q", w, want)
		}
	}
	m.rawTopo.Errors = nil
	m.lastFullAt = time.Now()
	if w := m.healthWarning(); w != "" {
		t.Fatalf("healthy data should have no warning, got %q", w)
	}
}

func TestCopyTarget(t *testing.T) {
	cases := []struct {
		n    *TopoNode
		want string
	}{
		{&TopoNode{Role: RoleWorker, ID: "a", PRURL: "https://x/pull/1"}, "https://x/pull/1"},
		{&TopoNode{Role: RoleWorker, ID: "a", ReportAbsPath: "/r.md"}, "/r.md"},
		{&TopoNode{Role: RoleWorker, ID: "a"}, "a"},
		{&TopoNode{Role: RoleCaptain, ID: "captain"}, ""},
	}
	for _, c := range cases {
		if got, _ := copyTarget(c.n); got != c.want {
			t.Errorf("copyTarget(%+v) = %q, want %q", c.n, got, c.want)
		}
	}
}

// Mac mini case: a bridge script merged the PR and tore the task down, the backlog says
// [x] merged, but the contribution ledger still holds a pre-merge "merge approval needed" row.
func TestLandedTaskIsNotCaptainMergeItem(t *testing.T) {
	const js = `{
	  "backlog": {"present": true, "records": [
	    {"id":"lig-2331","state":"done","title":"按钮大小","kind":"ship","structured":true,
	     "pr_url":"https://github.com/o/r/pull/3039","completion":{"date":"2026-12-03","verb":"merged"}},
	    {"id":"lig-2400","state":"in_flight","title":"还在做","kind":"ship","structured":true}
	  ]},
	  "tasks": [],
	  "contributions": {"captain": [
	    {"task":"lig-2331","url":"https://github.com/o/r/pull/3039","reason":"checks green; merge approval needed"},
	    {"url":"https://github.com/o/r/pull/3039#issuecomment-1","reason":"checks green; merge approval needed"},
	    {"task":"lig-2400","url":"https://github.com/o/r/pull/3041","reason":"checks green; merge approval needed"}
	  ]}
	}`
	var snap rawSnapshot
	if err := json.Unmarshal([]byte(js), &snap); err != nil {
		t.Fatal(err)
	}
	_, _, landed, needYou := buildWorkersFromHome("main", "firstmate", cachedHome{Snap: &snap}, false, nil)
	if len(needYou) != 1 || needYou[0].ID != "lig-2400" {
		ids := []string{}
		for _, n := range needYou {
			ids = append(ids, n.ID+"/"+n.PRNum)
		}
		t.Fatalf("only the unmerged PR should need the captain, got %v", ids)
	}
	if len(landed) != 1 || landed[0].ID != "lig-2331" {
		t.Fatalf("lig-2331 should be listed as landed, got %d", len(landed))
	}
}

// Direct tasks belong to First Mate: assistant band on both sides of its trunk, above the Second Mates.
func TestDirectTasksHangOffFirstMate(t *testing.T) {
	topo := DemoTopology()
	w := *topo.SecondMates[0].Workers[0]
	w.Key, w.ID, w.Owner, w.ParentKey = "worker:main:d1", "d1", "main", "firstmate"
	topo.DirectWorkers = []*TopoNode{&w}
	topo.DirectQueued = []*TopoNode{{Key: "queued:main:q1", ID: "q1", Owner: "main", Title: "排队"}}

	for _, width := range []int{132, 220} {
		sc := BuildLayout(topo, LayoutOptions{ViewWidth: width, Now: time.Now()})
		if _, ok := sc.ByKey["sm:main"]; ok {
			t.Fatalf("w=%d: no synthetic main lane", width)
		}
		d := sc.ByKey["worker:main:d1"]
		if d == nil || d.Col != 0 {
			t.Fatalf("w=%d: direct task should be navigation column 0: %+v", width, d)
		}
		fm := sc.ByKey["firstmate"]
		for _, sn := range sc.Nodes {
			if sn.Level == 2 && sn.Rect.Y <= d.Rect.Bottom() {
				t.Fatalf("w=%d: direct tasks must sit above every Second Mate (%s at y=%d)", width, sn.Node.Key, sn.Rect.Y)
			}
		}
		if d.Rect.Y <= fm.Rect.Bottom() || d.Rect.Right() >= fm.Rect.CenterX() {
			t.Fatalf("w=%d: first direct task goes below First Mate, left of its trunk: %+v", width, d.Rect)
		}
		for i, a := range sc.Nodes {
			for _, b := range sc.Nodes[i+1:] {
				if rectsOverlap(a.Rect, b.Rect) {
					t.Fatalf("w=%d: %s overlaps %s", width, a.Node.Key, b.Node.Key)
				}
			}
			for _, st := range sc.Stubs {
				if rectsOverlap(a.Rect, st.Rect) {
					t.Fatalf("w=%d: %s overlaps a stub", width, a.Node.Key)
				}
			}
		}
		m := &model{scene: sc, selectedKey: "firstmate", collapsed: map[string]bool{}}
		m.moveVertical(1)
		if m.selectedKey != "worker:main:d1" {
			t.Fatalf("w=%d: down from First Mate lands on the direct column first, got %s", width, m.selectedKey)
		}
		m.moveHorizontal(1)
		if sn := sc.ByKey[m.selectedKey]; sn == nil || sn.Col != 1 {
			t.Fatalf("w=%d: right from the direct column reaches the first Second Mate lane, got %s", width, m.selectedKey)
		}
	}
}
