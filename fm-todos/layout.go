package main

import (
	"fmt"
	"strings"
	"time"
)

type LayoutMode int

const (
	LayoutAuto LayoutMode = iota
	LayoutGraph
	LayoutList
)

func (m LayoutMode) Label(isGraph bool) string {
	switch m {
	case LayoutGraph:
		return "架构图"
	case LayoutList:
		return "清单"
	default:
		if isGraph {
			return "自动·架构图"
		}
		return "自动·清单"
	}
}

type LayoutOptions struct {
	ViewWidth   int
	Collapsed   map[string]bool
	SelectedKey string
	AnimFrame   int
	Now         time.Time
}

type RenderOptions struct {
	SelectedKey string
	Collapsed   map[string]bool
	AnimFrame   int
	Now         time.Time
}

type SceneNode struct {
	Node  *TopoNode
	Rect  Rect
	Col   int // -1 for Captain/FirstMate, 0..N-1 for SecondMate lanes
	Row   int // 0 for SecondMate header, 1..M for Workers in that lane
	Level int // 0 Captain, 1 FirstMate, 2 SecondMate, 3 Worker
}

type EdgeSpec struct {
	FromKey   string
	ToKey     string
	Points    [][2]int
	Status    StatusKind
	Priority  int
	ArrowPos  [2]int
	ArrowRune rune
	Upward    bool
	Animate   bool
	Label     string
	LabelPos  [2]int
	Dep       bool // dotted dependency bracket from a blocked worker to its blocker
}

type StubKind int

const (
	StubEmpty StubKind = iota
	StubCollapsed
	StubQueued
)

type LaneStub struct {
	Kind      StubKind
	ParentKey string
	Rect      Rect
	Text      string
	TrunkX    int
	ConnectY  int
}

type Scene struct {
	Wide             bool
	CanvasW          int
	CanvasH          int
	Nodes            []SceneNode
	ByKey            map[string]*SceneNode
	Edges            []EdgeSpec
	Stubs            []LaneStub
	HasAnimatedEdges bool
	Canvas           *Canvas
}

func (s *Scene) NodeAt(x, y int) *SceneNode {
	for i := len(s.Nodes) - 1; i >= 0; i-- {
		if s.Nodes[i].Rect.Contains(x, y) {
			return &s.Nodes[i]
		}
	}
	return nil
}

func (s *Scene) StubAt(x, y int) *LaneStub {
	for i := len(s.Stubs) - 1; i >= 0; i-- {
		if s.Stubs[i].Rect.Contains(x, y) {
			return &s.Stubs[i]
		}
	}
	return nil
}

type laneData struct {
	Mate         *TopoNode
	Workers      []*TopoNode
	Queued       []*TopoNode
	CollapsedCnt int
	IsCollapsed  bool
}

func collectLanes(topo *FleetTopology, opts LayoutOptions) []laneData {
	if topo == nil {
		return nil
	}
	var lanes []laneData

	for _, grp := range topo.SecondMates {
		vis := grp.Workers
		collapsed := opts.Collapsed[grp.Mate.Key]
		colCnt := 0
		if collapsed {
			colCnt = len(vis)
			vis = nil
		}
		lanes = append(lanes, laneData{
			Mate:         grp.Mate,
			Workers:      vis,
			Queued:       grp.Queued,
			CollapsedCnt: colCnt,
			IsCollapsed:  collapsed,
		})
	}
	return lanes
}

// BuildLayout computes node coordinates and edges for the 2D architecture diagram.
func BuildLayout(topo *FleetTopology, opts LayoutOptions) *Scene {
	if opts.ViewWidth < 48 {
		opts.ViewWidth = 48
	}
	if topo == nil || topo.Captain == nil || topo.FirstMate == nil {
		return &Scene{
			Wide:    true,
			CanvasW: opts.ViewWidth,
			CanvasH: 8,
			ByKey:   make(map[string]*SceneNode),
			Canvas:  NewCanvas(opts.ViewWidth, 8),
		}
	}

	lanes := collectLanes(topo, opts)
	var sc *Scene
	if len(topo.SecondMates) == 0 && len(topo.DirectWorkers)+len(topo.DirectQueued) > 0 {
		sc = layoutFlat(topo, laneData{Workers: topo.DirectWorkers, Queued: topo.DirectQueued}, opts)
	} else {
		sc = layoutWide(topo, lanes, opts)
	}
	for _, e := range sc.Edges {
		if e.Animate {
			sc.HasAnimatedEdges = true
			break
		}
	}
	for i := range sc.Nodes {
		sc.ByKey[sc.Nodes[i].Node.Key] = &sc.Nodes[i]
	}
	addDependencyEdges(sc)
	return sc
}

// layoutAssistants places First Mate's direct tasks in rows of two, left then right of the trunk
// (the org-chart "assistant" position), so they read as First Mate's own work rather than a Second
// Mate. The queued stub takes the next free slot. Returns the last row used.
func layoutAssistants(sc *Scene, topo *FleetTopology, fmRect Rect, trunkX, w int) int {
	const gap = 3
	leftX, rightX := trunkX-gap-w, trunkX+gap+1
	type slot struct {
		node *TopoNode
		h    int
	}
	var slots []slot
	for _, n := range topo.DirectWorkers {
		slots = append(slots, slot{n, workerCardHeight(n)})
	}
	if len(topo.DirectQueued) > 0 {
		slots = append(slots, slot{nil, 3})
	}
	y := fmRect.Bottom() + 2
	for i := 0; i < len(slots); i += 2 {
		rowH := 0
		for k := i; k < i+2 && k < len(slots); k++ {
			s := slots[k]
			rowH = maxInt(rowH, s.h)
			left := k == i
			rect := Rect{X: rightX, Y: y, W: w, H: s.h}
			end := rect.X - 1
			if left {
				rect.X = leftX
				end = rect.Right() + 1
			}
			midY := rect.Y + 1
			status, key := StatusIdle, "firstmate:queued"
			if s.node != nil {
				status, key = s.node.Status, s.node.Key
				sc.Nodes = append(sc.Nodes, SceneNode{Node: s.node, Rect: rect, Col: 0, Row: k, Level: 3})
			} else {
				sc.Stubs = append(sc.Stubs, LaneStub{Kind: StubQueued, ParentKey: "firstmate", Rect: rect, Text: queuedStubText(topo.DirectQueued)})
			}
			sc.Edges = append(sc.Edges, EdgeSpec{
				FromKey:  "firstmate",
				ToKey:    key,
				Points:   [][2]int{{trunkX, fmRect.Bottom() + 1}, {trunkX, midY}, {end, midY}},
				Status:   status,
				Priority: statusPriority(status),
				Upward:   status == StatusAlert,
				Animate:  status == StatusActive || status == StatusAlert,
			})
		}
		y += rowH + 1
	}
	return y
}

func queuedStubText(q []*TopoNode) string {
	ids := make([]string, 0, len(q))
	for _, n := range q {
		ids = append(ids, n.ID)
	}
	return fmt.Sprintf("◷ 排期 %d 项：%s", len(q), strings.Join(ids, ", "))
}

// addDependencyEdges brackets each blocked worker to a blocker stacked directly above or below it.
// shortcut: blockers in another column or not on screen are only named on the card ("⛓ 等"); route across columns if that proves common.
func addDependencyEdges(sc *Scene) {
	for _, sn := range sc.Nodes {
		if sn.Level != 3 || len(sn.Node.BlockedBy) == 0 {
			continue
		}
		for _, id := range sn.Node.BlockedBy {
			for _, other := range sc.Nodes {
				if other.Level != 3 || other.Col != sn.Col || other.Rect.X != sn.Rect.X || other.Node.ID != id || other.Node.Owner != sn.Node.Owner {
					continue
				}
				x := sn.Rect.Right() + 1
				sc.Edges = append(sc.Edges, EdgeSpec{
					FromKey: sn.Node.Key,
					ToKey:   other.Node.Key,
					Points:  [][2]int{{x, sn.Rect.Y + 1}, {x, other.Rect.Y + 1}},
					Status:  StatusWait,
					Dep:     true,
				})
			}
		}
	}
}

// BuildScene builds layout and renders a single frame (for --once and tests).
func BuildScene(topo *FleetTopology, pal Palette, opts LayoutOptions) *Scene {
	sc := BuildLayout(topo, opts)
	RenderScene(sc, pal, RenderOptions{
		SelectedKey: opts.SelectedKey,
		Collapsed:   opts.Collapsed,
		AnimFrame:   opts.AnimFrame,
		Now:         opts.Now,
	})
	return sc
}

func workerCardHeight(w *TopoNode) int {
	if len(w.BlockedBy) > 0 {
		return 5
	}
	return 4
}

// workerStageProgress maps a worker's real lifecycle state into compact progress dots.
// Ship tasks use 4 stages (开发 → 验证/PR → 评审 → 合入); scout tasks use 2 stages (调研 → 交付).
func workerStageProgress(n *TopoNode) (filled, total int) {
	if n.Kind == "scout" {
		if n.Status == StatusDone || n.Badge == BadgeWrapUp || n.Badge == BadgeMerge || n.Badge == BadgeDecide {
			return 2, 2
		}
		return 1, 2
	}
	switch {
	case n.Status == StatusDone || n.Badge == BadgeMerge || n.Badge == BadgeWrapUp:
		return 4, 4
	case n.Badge == BadgeReview || n.Badge == BadgeUpstream:
		return 3, 4
	case n.Badge == BadgeValidating || n.Badge == BadgeCI || n.PRNum != "":
		return 2, 4
	default:
		return 1, 4
	}
}

func statusPriority(s StatusKind) int {
	switch s {
	case StatusAlert:
		return 4
	case StatusActive:
		return 3
	case StatusWait, StatusOffline:
		return 2
	default:
		return 1
	}
}

// layoutHeader places the Captain and First Mate cards centered on centerX and wires them together.
func layoutHeader(topo *FleetTopology, centerX int) (*Scene, Rect) {
	const (
		marginY = 1
		capW    = 49
		fmW     = 49
		capH    = 4
		fmH     = 4
		connH   = 2
	)
	capRect := Rect{X: centerX - capW/2, Y: marginY, W: capW, H: capH}
	fmY := capRect.Bottom() + 1 + connH
	fmRect := Rect{X: centerX - fmW/2, Y: fmY, W: fmW, H: fmH}

	sc := &Scene{
		Wide:  true,
		ByKey: make(map[string]*SceneNode),
	}

	sc.Nodes = append(sc.Nodes,
		SceneNode{Node: topo.Captain, Rect: capRect, Col: -1, Row: 0, Level: 0},
		SceneNode{Node: topo.FirstMate, Rect: fmRect, Col: -1, Row: 1, Level: 1},
	)

	l01Status := StatusIdle
	l01Upward := false
	l01Label := ""
	l01ArrowPos := [2]int{centerX, fmRect.Y - 1}
	l01ArrowRune := '▾'
	if topo.Captain.Status == StatusAlert {
		l01Status = StatusAlert
		l01Upward = true
		l01Label = topo.Captain.EdgeLabel
		if l01Label == "" {
			l01Label = "待你处理"
		}
		l01ArrowPos = [2]int{centerX, capRect.Bottom() + 1}
		l01ArrowRune = '▴'
	} else if topo.FirstMate.Status == StatusActive {
		l01Status = StatusActive
	}
	sc.Edges = append(sc.Edges, EdgeSpec{
		FromKey:   "captain",
		ToKey:     "firstmate",
		Points:    [][2]int{{centerX, capRect.Bottom() + 1}, {centerX, fmRect.Y - 1}},
		Status:    l01Status,
		Priority:  statusPriority(l01Status),
		ArrowPos:  l01ArrowPos,
		ArrowRune: l01ArrowRune,
		Upward:    l01Upward,
		Animate:   l01Status == StatusActive || l01Status == StatusAlert,
		Label:     l01Label,
		LabelPos:  [2]int{centerX + 2, capRect.Bottom() + 1},
	})

	return sc, fmRect
}

func layoutWide(topo *FleetTopology, lanes []laneData, opts LayoutOptions) *Scene {
	const (
		marginX = 2
		marginY = 1
		gapX    = 3
		gapY    = 1
		capH    = 4
		fmH     = 4
		smH     = 4
		connH   = 2
		busH    = 3
		// assistGap is the clearance between the trunk and an assistant card.
		assistGap = 3
	)

	numLanes := len(lanes)
	hasDirect := len(topo.DirectWorkers)+len(topo.DirectQueued) > 0
	colW := 40
	if numLanes > 0 {
		avail := opts.ViewWidth - marginX*2 - gapX*(numLanes-1)
		ideal := avail / numLanes
		if ideal > 48 {
			ideal = 48
		}
		if ideal < 36 {
			ideal = 36
		}
		colW = ideal
	}

	lanesSpan := 0
	if numLanes > 0 {
		lanesSpan = numLanes*colW + (numLanes-1)*gapX
	}
	fmW := 49
	minSpan := maxInt(fmW, lanesSpan)
	if hasDirect {
		minSpan = maxInt(minSpan, 2*(colW+assistGap)+1)
	}
	canvasW := maxInt(opts.ViewWidth, minSpan+marginX*2)

	lanesLeft := (canvasW - lanesSpan) / 2
	if lanesLeft < marginX {
		lanesLeft = marginX
	}
	centerX := canvasW / 2
	if numLanes > 0 {
		firstCenter := lanesLeft + colW/2
		lastCenter := lanesLeft + (numLanes-1)*(colW+gapX) + colW/2
		centerX = (firstCenter + lastCenter) / 2
	}

	sc, fmRect := layoutHeader(topo, centerX)

	// Direct tasks sit in the "assistant" band: both sides of First Mate's trunk, above the Second Mate bus.
	busY := fmRect.Bottom() + 2
	if hasDirect {
		busY = layoutAssistants(sc, topo, fmRect, centerX, colW)
	}
	smY := busY + busH - 1
	maxY := busY

	if numLanes == 0 {
		sc.Stubs = append(sc.Stubs, LaneStub{
			Kind:      StubEmpty,
			ParentKey: "firstmate",
			Rect:      Rect{X: centerX - 16, Y: smY, W: 32, H: 3},
			Text:      "尚未注册 Second Mate",
		})
		maxY = smY + 4
	}

	colOffset := 0 // navigation column 0 is the direct column when present
	if hasDirect {
		colOffset = 1
	}
	for colIdx, lane := range lanes {
		colX := lanesLeft + colIdx*(colW+gapX)
		smRect := Rect{X: colX, Y: smY, W: colW, H: smH}
		sc.Nodes = append(sc.Nodes, SceneNode{
			Node:  lane.Mate,
			Rect:  smRect,
			Col:   colIdx + colOffset,
			Row:   0,
			Level: 2,
		})

		smCX := smRect.CenterX()
		laneEdgeStatus := lane.Mate.Status
		edgePoints := [][2]int{
			{centerX, fmRect.Bottom() + 1},
			{centerX, busY},
			{smCX, busY},
			{smCX, smRect.Y - 1},
		}
		if smCX == centerX {
			edgePoints = [][2]int{
				{centerX, fmRect.Bottom() + 1},
				{centerX, smRect.Y - 1},
			}
		}
		upward := laneEdgeStatus == StatusAlert
		arrowRune := '▾'
		if upward {
			arrowRune = '▴'
		}
		sc.Edges = append(sc.Edges, EdgeSpec{
			FromKey:   "firstmate",
			ToKey:     lane.Mate.Key,
			Points:    edgePoints,
			Status:    laneEdgeStatus,
			Priority:  statusPriority(laneEdgeStatus),
			ArrowPos:  [2]int{smCX, smRect.Y - 1},
			ArrowRune: arrowRune,
			Upward:    upward,
			Animate:   laneEdgeStatus == StatusActive || laneEdgeStatus == StatusAlert,
		})

		trunkX := colX + 2
		workerX := colX + 5
		workerW := colW - 5
		curY := smRect.Bottom() + 2

		if lane.IsCollapsed {
			stubRect := Rect{X: workerX, Y: curY, W: workerW, H: 3}
			sc.Stubs = append(sc.Stubs, LaneStub{
				Kind:      StubCollapsed,
				ParentKey: lane.Mate.Key,
				Rect:      stubRect,
				Text:      fmt.Sprintf("▸ 已折叠 %d 个 Worker（Space 展开）", lane.CollapsedCnt),
				TrunkX:    trunkX,
				ConnectY:  curY + 1,
			})
			sc.Edges = append(sc.Edges, EdgeSpec{
				FromKey:  lane.Mate.Key,
				ToKey:    lane.Mate.Key + ":collapsed",
				Points:   [][2]int{{trunkX, smRect.Bottom() + 1}, {trunkX, curY + 1}, {workerX - 2, curY + 1}},
				Status:   StatusIdle,
				Priority: 1,
			})
			if stubRect.Bottom()+2 > maxY {
				maxY = stubRect.Bottom() + 2
			}
			continue
		}

		for wIdx, w := range lane.Workers {
			wh := workerCardHeight(w)
			wRect := Rect{X: workerX, Y: curY, W: workerW, H: wh}
			sc.Nodes = append(sc.Nodes, SceneNode{
				Node:  w,
				Rect:  wRect,
				Col:   colIdx + colOffset,
				Row:   wIdx + 1,
				Level: 3,
			})
			midY := wRect.Y + 1
			wUpward := w.Status == StatusAlert
			sc.Edges = append(sc.Edges, EdgeSpec{
				FromKey:  lane.Mate.Key,
				ToKey:    w.Key,
				Points:   [][2]int{{trunkX, smRect.Bottom() + 1}, {trunkX, midY}, {workerX - 2, midY}},
				Status:   w.Status,
				Priority: statusPriority(w.Status),
				Upward:   wUpward,
				Animate:  w.Status == StatusActive || w.Status == StatusAlert,
			})
			curY = wRect.Bottom() + 1 + gapY
		}

		if len(lane.Queued) > 0 {
			stubRect := Rect{X: workerX, Y: curY, W: workerW, H: 3}
			sc.Stubs = append(sc.Stubs, LaneStub{
				Kind:      StubQueued,
				ParentKey: lane.Mate.Key,
				Rect:      stubRect,
				Text:      queuedStubText(lane.Queued),
				TrunkX:    trunkX,
				ConnectY:  curY + 1,
			})
			sc.Edges = append(sc.Edges, EdgeSpec{
				FromKey:  lane.Mate.Key,
				ToKey:    lane.Mate.Key + ":queued",
				Points:   [][2]int{{trunkX, smRect.Bottom() + 1}, {trunkX, curY + 1}, {workerX - 2, curY + 1}},
				Status:   StatusIdle,
				Priority: 1,
			})
			curY = stubRect.Bottom() + 2
		} else if len(lane.Workers) == 0 {
			sc.Stubs = append(sc.Stubs, LaneStub{
				Kind:      StubEmpty,
				ParentKey: lane.Mate.Key,
				Rect:      Rect{X: workerX, Y: curY, W: workerW, H: 1},
				Text:      "无活跃任务",
				TrunkX:    trunkX,
				ConnectY:  curY,
			})
			sc.Edges = append(sc.Edges, EdgeSpec{
				FromKey:  lane.Mate.Key,
				ToKey:    lane.Mate.Key + ":empty",
				Points:   [][2]int{{trunkX, smRect.Bottom() + 1}, {trunkX, curY}, {workerX - 2, curY}},
				Status:   StatusIdle,
				Priority: 1,
			})
			curY += 2
		}

		if curY+1 > maxY {
			maxY = curY + 1
		}
	}

	sc.CanvasW = canvasW
	sc.CanvasH = maxY + 1
	sc.Canvas = NewCanvas(sc.CanvasW, sc.CanvasH)
	return sc
}

// flatItem is one grid cell in the flat layout: a worker card or the folded-done stub.
type flatItem struct {
	worker *TopoNode
	stub   StubKind
	h      int
}

// layoutFlat fans First Mate's direct workers out as a grid when no Second Mate exists.
// Row 0 hangs straight below a shared bus; later rows hang off a trunk in the gap left of their column.
func layoutFlat(topo *FleetTopology, lane laneData, opts LayoutOptions) *Scene {
	const (
		marginX = 2
		gapX    = 4
		gapY    = 1
		busH    = 3
		minColW = 36
		maxColW = 48
	)

	var items []flatItem
	for _, w := range lane.Workers {
		items = append(items, flatItem{worker: w, h: workerCardHeight(w)})
	}
	if len(lane.Queued) > 0 {
		items = append(items, flatItem{h: 3, stub: StubQueued})
	}

	avail := opts.ViewWidth - marginX*2 - gapX // leading gap holds column 0's trunk
	cols := maxInt(1, (avail+gapX)/(minColW+gapX))
	if cols > len(items) {
		cols = len(items)
	}
	colW := minInt(maxColW, (avail-gapX*(cols-1))/cols)
	colW = maxInt(colW, minColW)
	span := cols*colW + (cols-1)*gapX
	canvasW := maxInt(opts.ViewWidth, maxInt(span, 49)+marginX*2)
	left := maxInt(marginX+gapX, (canvasW-span+gapX)/2)
	if left+span+marginX > canvasW {
		canvasW = left + span + marginX
	}
	centerX := left + span/2

	sc, fmRect := layoutHeader(topo, centerX)
	busY := fmRect.Bottom() + 2
	curY := fmRect.Bottom() + 1 + busH

	for start := 0; start < len(items); start += cols {
		row := start / cols
		rowH := 0
		for i := start; i < len(items) && i < start+cols; i++ {
			c := i - start
			it := items[i]
			rowH = maxInt(rowH, it.h)
			colX := left + c*(colW+gapX)
			rect := Rect{X: colX, Y: curY, W: colW, H: it.h}

			var status StatusKind
			var key string
			switch {
			case it.worker != nil:
				status, key = it.worker.Status, it.worker.Key
				sc.Nodes = append(sc.Nodes, SceneNode{Node: it.worker, Rect: rect, Col: c, Row: row, Level: 3})
			default:
				status, key = StatusIdle, "firstmate:queued"
				sc.Stubs = append(sc.Stubs, LaneStub{Kind: StubQueued, ParentKey: "firstmate", Rect: rect, Text: queuedStubText(lane.Queued)})
			}

			edge := EdgeSpec{
				FromKey:  "firstmate",
				ToKey:    key,
				Status:   status,
				Priority: statusPriority(status),
				Upward:   status == StatusAlert,
				Animate:  status == StatusActive || status == StatusAlert,
			}
			if row == 0 {
				cx := rect.CenterX()
				edge.Points = [][2]int{{centerX, fmRect.Bottom() + 1}, {centerX, busY}, {cx, busY}, {cx, rect.Y - 1}}
				if cx == centerX {
					edge.Points = [][2]int{{centerX, fmRect.Bottom() + 1}, {centerX, rect.Y - 1}}
				}
				edge.ArrowPos, edge.ArrowRune = [2]int{cx, rect.Y - 1}, '▾'
				if edge.Upward {
					edge.ArrowRune = '▴'
				}
			} else {
				trunkX, midY := colX-3, rect.Y+1
				edge.Points = [][2]int{{centerX, fmRect.Bottom() + 1}, {centerX, busY}, {trunkX, busY}, {trunkX, midY}, {colX - 2, midY}}
			}
			sc.Edges = append(sc.Edges, edge)
		}
		curY += rowH + gapY
	}

	sc.CanvasW = canvasW
	sc.CanvasH = curY + 1
	sc.Canvas = NewCanvas(sc.CanvasW, sc.CanvasH)
	return sc
}

type focusContext struct {
	Active bool
	Chain  map[string]bool
}

func computeFocusContext(sc *Scene, selectedKey string) focusContext {
	fc := focusContext{Chain: make(map[string]bool)}
	if sc == nil || selectedKey == "" {
		return fc
	}
	cur, ok := sc.ByKey[selectedKey]
	if !ok || cur.Node == nil || cur.Node.Role == RoleCaptain || cur.Node.Role == RoleFirstMate {
		return fc
	}
	fc.Active = true
	for k := selectedKey; k != ""; {
		fc.Chain[k] = true
		sn, exists := sc.ByKey[k]
		if !exists || sn.Node == nil {
			break
		}
		k = sn.Node.ParentKey
	}
	for _, e := range sc.Edges {
		if e.Dep && e.FromKey == selectedKey {
			fc.Chain[e.ToKey] = true
		}
	}
	if cur.Node.Role == RoleSecondMate {
		for _, sn := range sc.Nodes {
			if sn.Node.ParentKey == selectedKey {
				fc.Chain[sn.Node.Key] = true
			}
		}
	}
	return fc
}

func wireColorFor(s StatusKind, pal Palette) CellStyle {
	switch s {
	case StatusAlert:
		return CellStyle{FG: pal.WireAlert}
	case StatusActive:
		return CellStyle{FG: pal.WireActive}
	case StatusWait:
		return CellStyle{FG: pal.WireWait}
	case StatusOffline:
		return CellStyle{FG: pal.AccentOffline}
	default:
		return CellStyle{FG: pal.WireQuiet}
	}
}

func pulseStyleFor(s StatusKind, pal Palette) CellStyle {
	if s == StatusAlert {
		return CellStyle{FG: pal.PulseAlert, Bold: true}
	}
	return CellStyle{FG: pal.PulseActive, Bold: true}
}

func cardBorderFor(n *TopoNode, selected, dimmed bool, pal Palette) CellStyle {
	if selected {
		return CellStyle{FG: pal.BorderSel, Bold: true}
	}
	if dimmed {
		return CellStyle{FG: pal.DimBorder, Dim: true}
	}
	if n.Status == StatusAlert {
		return CellStyle{FG: pal.BorderAlert}
	}
	if n.Status == StatusOffline {
		return CellStyle{FG: pal.AccentOffline}
	}
	return CellStyle{FG: pal.BorderNeutral}
}

func pillStyleFor(s StatusKind, dimmed bool, pal Palette) CellStyle {
	if dimmed {
		return CellStyle{FG: pal.DimText, Dim: true}
	}
	switch s {
	case StatusActive:
		return CellStyle{FG: pal.PillActiveFG, BG: pal.PillActiveBG}
	case StatusAlert:
		return CellStyle{FG: pal.PillAlertFG, BG: pal.PillAlertBG, Bold: true}
	case StatusWait:
		return CellStyle{FG: pal.PillWaitFG, BG: pal.PillWaitBG}
	case StatusDone:
		return CellStyle{FG: pal.PillDoneFG, BG: pal.PillDoneBG}
	case StatusOffline:
		return CellStyle{FG: pal.PillOffFG, BG: pal.PillOffBG, Bold: true}
	default:
		return CellStyle{FG: pal.PillMutedFG, BG: pal.PillMutedBG}
	}
}

func statusGlyph(s StatusKind, frame int) rune {
	switch s {
	case StatusActive:
		if (frame/2)%2 == 0 {
			return '●'
		}
		return '◉'
	case StatusAlert:
		return '◆'
	case StatusWait:
		return '◐'
	case StatusDone:
		return '✓'
	case StatusOffline:
		return '×'
	case StatusLoading:
		spin := []rune{'⠋', '⠙', '⠹', '⠸', '⠼', '⠴'}
		return spin[frame%len(spin)]
	default:
		return '○'
	}
}

func expandEdgeCells(pts [][2]int) [][2]int {
	var cells [][2]int
	for i := 0; i+1 < len(pts); i++ {
		x1, y1 := pts[i][0], pts[i][1]
		x2, y2 := pts[i+1][0], pts[i+1][1]
		dx, dy := 0, 0
		if x2 > x1 {
			dx = 1
		} else if x2 < x1 {
			dx = -1
		}
		if y2 > y1 {
			dy = 1
		} else if y2 < y1 {
			dy = -1
		}
		x, y := x1, y1
		if i == 0 {
			cells = append(cells, [2]int{x, y})
		}
		for x != x2 || y != y2 {
			x += dx
			y += dy
			cells = append(cells, [2]int{x, y})
		}
	}
	return cells
}

// RenderScene repaints sc.Canvas in-place using the precomputed layout.
func RenderScene(sc *Scene, pal Palette, opts RenderOptions) {
	if sc == nil || sc.Canvas == nil {
		return
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	c := sc.Canvas
	c.Clear()

	if len(sc.Nodes) == 0 {
		c.DrawText(2, 2, maxInt(10, sc.CanvasW-4), "正在加载 FirstMate 拓扑数据…", CellStyle{FG: pal.Muted})
		return
	}

	fc := computeFocusContext(sc, opts.SelectedKey)

	// 1. Orthogonal hierarchy wires.
	for _, e := range sc.Edges {
		if e.Dep {
			continue
		}
		inChain := !fc.Active || (fc.Chain[e.FromKey] && fc.Chain[e.ToKey])
		var st CellStyle
		prio := e.Priority
		if inChain {
			st = wireColorFor(e.Status, pal)
			if fc.Active {
				st.Bold = true
				prio += 10
			}
		} else {
			st = CellStyle{FG: pal.DimWire, Dim: true}
			prio = 0
		}
		c.DrawOrthogonalEdge(e.Points, prio, st)
	}

	// 2. Single subtle light bead per animated branch + quiet arrowheads and labels.
	for _, e := range sc.Edges {
		if e.Dep {
			continue
		}
		inChain := !fc.Active || (fc.Chain[e.FromKey] && fc.Chain[e.ToKey])
		st := wireColorFor(e.Status, pal)
		if !inChain {
			st = CellStyle{FG: pal.DimWire, Dim: true}
		}
		if e.Animate && inChain {
			cells := expandEdgeCells(e.Points)
			if len(cells) >= 4 {
				// One calm traveling light bead per edge with a gentle pause between sweeps.
				cycle := len(cells) + 6
				idx := opts.AnimFrame % cycle
				if idx > 0 && idx < len(cells)-1 {
					pos := idx
					if e.Upward {
						pos = len(cells) - 1 - idx
					}
					// Only place bead on straight segments (skip corners so junctions stay crisp).
					if pos > 0 && pos < len(cells)-1 {
						dx := cells[pos+1][0] - cells[pos-1][0]
						dy := cells[pos+1][1] - cells[pos-1][1]
						if dx == 0 || dy == 0 {
							c.SetCell(cells[pos][0], cells[pos][1], '•', pulseStyleFor(e.Status, pal))
						}
					}
				}
			}
		}
		if e.ArrowRune != 0 {
			c.SetCell(e.ArrowPos[0], e.ArrowPos[1], e.ArrowRune, st)
		}
		if e.Label != "" {
			c.DrawText(e.LabelPos[0], e.LabelPos[1], 14, e.Label, CellStyle{FG: st.FG, Bold: inChain && e.Status == StatusAlert, Dim: !inChain})
		}
	}

	// 2b. Dotted dependency brackets: ╮ at the blocked card, ╯/╮ at the blocker, ┆ between.
	for _, e := range sc.Edges {
		if !e.Dep {
			continue
		}
		inChain := !fc.Active || (fc.Chain[e.FromKey] && fc.Chain[e.ToKey])
		st := CellStyle{FG: pal.DepFG, Bold: inChain && fc.Active}
		if !inChain {
			st = CellStyle{FG: pal.DimWire, Dim: true}
		}
		x, y1, y2 := e.Points[0][0], e.Points[0][1], e.Points[1][1]
		top, bot := minInt(y1, y2), maxInt(y1, y2)
		for y := top + 1; y < bot; y++ {
			c.SetCell(x, y, '┆', st)
		}
		c.SetCell(x, top, '╮', st)
		c.SetCell(x, bot, '╯', st)
	}

	// 3. Lane stubs.
	for _, stub := range sc.Stubs {
		dimStub := fc.Active && !fc.Chain[stub.ParentKey]
		bSt := CellStyle{FG: pal.BorderNeutral}
		tSt := CellStyle{FG: pal.Muted}
		if dimStub {
			bSt = CellStyle{FG: pal.DimBorder, Dim: true}
			tSt = CellStyle{FG: pal.DimText, Dim: true}
		}
		if stub.Rect.H >= 3 {
			c.DrawBox(stub.Rect, BorderDashed, bSt, CellStyle{})
			c.DrawText(stub.Rect.X+2, stub.Rect.Y+1, stub.Rect.W-4, stub.Text, tSt)
		} else {
			c.DrawText(stub.Rect.X, stub.Rect.Y, stub.Rect.W, stub.Text, CellStyle{FG: pal.Dim, Dim: dimStub})
		}
	}

	// 4. Node cards.
	for _, sn := range sc.Nodes {
		key := sn.Node.Key
		selected := key == opts.SelectedKey
		dimmed := fc.Active && !fc.Chain[key]
		drawNodeCard(c, sn.Node, sn.Rect, selected, dimmed, opts.Collapsed[key], pal, opts)
	}
}

func drawNodeCard(c *Canvas, n *TopoNode, r Rect, selected, dimmed, collapsed bool, pal Palette, opts RenderOptions) {
	bSt := cardBorderFor(n, selected, dimmed, pal)
	c.DrawBox(r, BorderRounded, bSt, CellStyle{})

	innerX := r.X + 2
	innerW := r.W - 4
	if innerW < 8 {
		return
	}
	bg := ""
	titleSt := CellStyle{FG: pal.Text, BG: bg, Bold: selected || n.Role <= RoleSecondMate}
	if selected {
		titleSt.FG = pal.TextBright
	} else if dimmed {
		titleSt.FG = pal.DimText
		titleSt.Dim = true
		titleSt.Bold = false
	}
	mutedSt := CellStyle{FG: pal.SummaryText, BG: bg, Dim: dimmed}
	dimSt := CellStyle{FG: pal.Dim, BG: bg, Dim: dimmed}
	harnessSt := CellStyle{FG: pal.HarnessFG, BG: bg, Dim: dimmed}
	if dimmed {
		mutedSt.FG = pal.DimText
		dimSt.FG = pal.DimText
		harnessSt.FG = pal.DimText
	}
	pillSt := pillStyleFor(n.Status, dimmed, pal)

	glyphFG := pal.Muted
	if !dimmed {
		switch n.Status {
		case StatusActive:
			glyphFG = pal.AccentActive
		case StatusAlert:
			glyphFG = pal.AccentAlert
		case StatusWait:
			glyphFG = pal.AccentWait
		case StatusOffline:
			glyphFG = pal.AccentOffline
		}
	} else {
		glyphFG = pal.DimText
	}
	glyphSt := CellStyle{FG: glyphFG, BG: bg, Dim: dimmed}

	switch n.Role {
	case RoleCaptain:
		// Centered Row 1: <status glyph> CAPTAIN   [Badge]
		label := "CAPTAIN"
		const gapW = 2
		if n.Status == StatusAlert {
			badgeW := minInt(innerW/2, stringDisplayWidth(n.Badge)+2)
			totalW := 2 + stringDisplayWidth(label) + gapW + badgeW
			startX := innerX + maxInt(0, (innerW-totalW)/2)
			c.DrawText(startX, r.Y+1, 2, string(statusGlyph(n.Status, opts.AnimFrame)), glyphSt)
			c.DrawText(startX+2, r.Y+1, stringDisplayWidth(label), label, titleSt)
			c.DrawPill(startX+2+stringDisplayWidth(label)+gapW, r.Y+1, badgeW, n.Badge, pillSt)
		} else {
			badgeW := minInt(innerW/2, stringDisplayWidth(n.Badge))
			totalW := 2 + stringDisplayWidth(label) + gapW + badgeW
			startX := innerX + maxInt(0, (innerW-totalW)/2)
			c.DrawText(startX, r.Y+1, 2, string(statusGlyph(n.Status, opts.AnimFrame)), glyphSt)
			c.DrawText(startX+2, r.Y+1, stringDisplayWidth(label), label, titleSt)
			c.DrawText(startX+2+stringDisplayWidth(label)+gapW, r.Y+1, badgeW, n.Badge, pillSt)
		}
		// Centered Row 2: summary
		sumSt := mutedSt
		if n.Status == StatusAlert && !dimmed {
			sumSt = CellStyle{FG: pal.PillAlertFG, BG: bg}
		}
		sum := truncateCells(n.Summary, innerW)
		sumX := innerX + maxInt(0, (innerW-stringDisplayWidth(sum))/2)
		c.DrawText(sumX, r.Y+2, innerW, sum, sumSt)

	case RoleFirstMate:
		// Centered Row 1: ● FIRST MATE   [Badge]
		dot := string(statusGlyph(n.Status, opts.AnimFrame))
		label := "FIRST MATE"
		const gapW = 2
		if n.Status == StatusAlert || n.Status == StatusOffline {
			badgeW := minInt(innerW/2, stringDisplayWidth(n.Badge)+2)
			totalW := 2 + stringDisplayWidth(label) + gapW + badgeW
			startX := innerX + maxInt(0, (innerW-totalW)/2)
			c.DrawText(startX, r.Y+1, 2, dot, glyphSt)
			c.DrawText(startX+2, r.Y+1, stringDisplayWidth(label), label, titleSt)
			c.DrawPill(startX+2+stringDisplayWidth(label)+gapW, r.Y+1, badgeW, n.Badge, pillSt)
		} else {
			badgeW := minInt(innerW/2, stringDisplayWidth(n.Badge))
			totalW := 2 + stringDisplayWidth(label) + gapW + badgeW
			startX := innerX + maxInt(0, (innerW-totalW)/2)
			c.DrawText(startX, r.Y+1, 2, dot, glyphSt)
			c.DrawText(startX+2, r.Y+1, stringDisplayWidth(label), label, titleSt)
			c.DrawText(startX+2+stringDisplayWidth(label)+gapW, r.Y+1, badgeW, n.Badge, pillSt)
		}
		// Centered Row 2: summary
		sumText := n.Summary
		sumSt := mutedSt
		if n.IsStale(opts.Now) {
			sumText = "⚠ 心跳滞后 · " + sumText
			sumSt = CellStyle{FG: pal.StaleFG, BG: bg}
		}
		sum := truncateCells(sumText, innerW)
		sumX := innerX + maxInt(0, (innerW-stringDisplayWidth(sum))/2)
		c.DrawText(sumX, r.Y+2, innerW, sum, sumSt)

	case RoleSecondMate:
		// Minimal 2-line Second Mate card (full report lives in right Inspector)
		fold := "▾"
		if collapsed {
			fold = "▸"
		}
		glyph := statusGlyph(n.Status, opts.AnimFrame)
		tagW := 0
		if n.Harness != "" {
			tagW = stringDisplayWidth(n.Harness)
		}
		c.DrawText(innerX, r.Y+1, 1, fold, dimSt)
		c.DrawText(innerX+2, r.Y+1, 2, string(glyph), glyphSt)
		nameMax := innerW - 4
		if tagW > 0 {
			nameMax -= tagW + 2
		}
		c.DrawText(innerX+4, r.Y+1, nameMax, n.Title, titleSt)
		if tagW > 0 {
			c.DrawText(r.Right()-1-tagW, r.Y+1, tagW, n.Harness, harnessSt)
		}

		// Row 2: status (highlighted pill only on Alert/Offline, quiet text otherwise) · model   age
		x := innerX + 2
		if n.Status == StatusAlert || n.Status == StatusOffline {
			bw := c.DrawPill(x, r.Y+2, minInt(14, innerW-2), n.Badge, pillSt)
			x += bw + 1
		} else {
			bw := c.DrawText(x, r.Y+2, minInt(14, innerW-2), n.Badge, pillSt)
			x += bw + 1
		}
		age := agoText(n.LastActivityAt, opts.Now)
		ageW := stringDisplayWidth(age)
		rem := r.Right() - 1 - x
		if ageW > 0 && rem > ageW+2 {
			c.DrawText(r.Right()-1-ageW, r.Y+2, ageW, age, dimSt)
			rem -= ageW + 1
		}
		if n.Model != "" && rem > 2 {
			c.DrawText(x, r.Y+2, rem, "· "+n.Model, dimSt)
		}

	case RoleWorker:
		// Minimal 2-line Worker card (GitHub Actions / Paperclip style — logs live in Inspector)
		glyph := statusGlyph(n.Status, opts.AnimFrame)
		tag := n.Harness
		if tag == "" && n.Kind != "" {
			tag = n.Kind
		}
		tagW := 0
		if tag != "" {
			tagW = stringDisplayWidth(tag)
		}

		head := n.Title
		if head == "" {
			head = n.ID
		}
		headMax := innerW - 2
		if tagW > 0 {
			headMax -= tagW + 2
		}
		c.DrawText(innerX, r.Y+1, 2, string(glyph), glyphSt)
		c.DrawText(innerX+2, r.Y+1, headMax, head, titleSt)
		if tagW > 0 {
			c.DrawText(r.Right()-1-tagW, r.Y+1, tagW, tag, harnessSt)
		}

		// Row 2: Alert pill OR quiet stage dots + status word, then #PR · repo, right-aligned age
		x := innerX
		if n.Status == StatusAlert || n.Status == StatusOffline {
			bw := c.DrawPill(x, r.Y+2, minInt(12, innerW), n.Badge, pillSt)
			x += bw + 1
		} else {
			// Compact lifecycle stage dots (e.g. ●●○○)
			filled, total := workerStageProgress(n)
			dotFilledSt := CellStyle{FG: glyphFG, BG: bg, Dim: dimmed}
			dotEmptySt := CellStyle{FG: pal.BorderNeutral, BG: bg, Dim: dimmed}
			if dimmed {
				dotEmptySt.FG = pal.DimBorder
			}
			for i := 0; i < total && x < r.Right()-2; i++ {
				if i < filled {
					c.SetCell(x, r.Y+2, '●', dotFilledSt)
				} else {
					c.SetCell(x, r.Y+2, '○', dotEmptySt)
				}
				x++
			}
			x++ // 1-cell gap after stage dots
			bw := c.DrawText(x, r.Y+2, minInt(10, r.Right()-1-x), n.Badge, pillSt)
			x += bw + 1
		}

		age := agoText(n.LastActivityAt, opts.Now)
		ageSt := dimSt
		if age != "" && n.IsStale(opts.Now) {
			age += "⚠"
			if !dimmed {
				ageSt = CellStyle{FG: pal.StaleFG, BG: bg}
			}
		}
		ageW := stringDisplayWidth(age)
		rightLimit := r.Right() - 1
		if ageW > 0 && rightLimit-x > ageW+2 {
			c.DrawText(rightLimit-ageW, r.Y+2, ageW, age, ageSt)
			rightLimit -= ageW + 1
		}
		if n.PRNum != "" && rightLimit-x > stringDisplayWidth(n.PRNum) {
			prSt := CellStyle{FG: pal.PRFG, BG: bg, Dim: dimmed}
			if dimmed {
				prSt.FG = pal.DimText
			}
			pw := c.DrawText(x, r.Y+2, rightLimit-x, n.PRNum, prSt)
			x += pw + 1
		}
		if n.Repo != "" && rightLimit-x > 0 {
			c.DrawText(x, r.Y+2, rightLimit-x, n.Repo, dimSt)
		} else if n.ID != "" && !strings.Contains(strings.ToLower(head), strings.ToLower(n.ID)) && rightLimit-x > 0 {
			c.DrawText(x, r.Y+2, rightLimit-x, n.ID, dimSt)
		}

		// Optional Row 3 only when explicitly blocked by upstream task IDs
		if len(n.BlockedBy) > 0 && r.H >= 5 {
			depSt := CellStyle{FG: pal.DepFG, BG: bg, Dim: dimmed}
			if dimmed {
				depSt.FG = pal.DimText
			}
			c.DrawText(innerX, r.Y+3, innerW, "⛓ 等: "+strings.Join(n.BlockedBy, ", "), depSt)
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
