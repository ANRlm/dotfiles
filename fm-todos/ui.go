package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type fastTopoMsg struct{ topo *FleetTopology }
type fullTopoMsg struct{ topo *FleetTopology }
type tickPollMsg struct{}
type animTickMsg struct{}
type clearToastMsg struct{ id int }
type actionResultMsg struct {
	text string
	err  error
}

type uiStyles struct {
	brand         lipgloss.Style
	demoBadge     lipgloss.Style
	muted         lipgloss.Style
	dim           lipgloss.Style
	rule          lipgloss.Style
	tabActive     lipgloss.Style
	tabInactive   lipgloss.Style
	tabIdle       lipgloss.Style
	secNeedYou    lipgloss.Style
	secUnderway   lipgloss.Style
	secCharted    lipgloss.Style
	secLanded     lipgloss.Style
	secEmpty      lipgloss.Style
	secCount      lipgloss.Style
	secCountHot   lipgloss.Style
	cursorBar     lipgloss.Style
	cursorHot     lipgloss.Style
	badgeActive   lipgloss.Style
	badgeWait     lipgloss.Style
	badgeAlert    lipgloss.Style
	badgeMuted    lipgloss.Style
	badgeLoading  lipgloss.Style
	statusActive  lipgloss.Style
	statusWait    lipgloss.Style
	statusDone    lipgloss.Style
	statusMuted   lipgloss.Style
	prQuiet       lipgloss.Style
	prLink        lipgloss.Style
	title         lipgloss.Style
	titleSelected lipgloss.Style
	titleDone     lipgloss.Style
	sub           lipgloss.Style
	selBgSeq      string
	chipActive    lipgloss.Style
	chipAlert     lipgloss.Style
	chipMuted     lipgloss.Style
	drawerHead    lipgloss.Style
	drawerKey     lipgloss.Style
	drawerVal     lipgloss.Style
	drawerBody    lipgloss.Style
	footer        lipgloss.Style
	toast         lipgloss.Style
	warn          lipgloss.Style
	warnBar       lipgloss.Style
	scrollTrack   lipgloss.Style
	scrollThumb   lipgloss.Style
}

func makeUIStyles() uiStyles {
	selBg := lipgloss.AdaptiveColor{Light: "#F3F2F8", Dark: "#1E1C2A"}
	selProbe := lipgloss.NewStyle().Background(selBg).Render("X")
	selPrefix, _, _ := strings.Cut(selProbe, "X")

	return uiStyles{
		brand:         lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#ECEAF4"}),
		demoBadge:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#5B21B6", Dark: "#DDD6FE"}).Background(lipgloss.AdaptiveColor{Light: "#EDE9FE", Dark: "#2E1F47"}).Padding(0, 1),
		muted:         lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#8A86A0"}),
		dim:           lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#A1A1AA", Dark: "#5C5872"}),
		rule:          lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#E4E4E7", Dark: "#282636"}),
		tabActive:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#F4F2FA"}).Background(lipgloss.AdaptiveColor{Light: "#E4E4E7", Dark: "#292638"}).Padding(0, 1),
		tabInactive:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#8E8AA3"}).Padding(0, 1),
		tabIdle:       lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#A1A1AA", Dark: "#4E4B60"}).Padding(0, 1),
		secNeedYou:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#E8B663"}),
		secUnderway:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#3F3F46", Dark: "#A6A3B8"}),
		secCharted:    lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#7D7A92"}),
		secLanded:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#6C6980"}),
		secEmpty:      lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#A1A1AA", Dark: "#4E4B60"}),
		secCount:      lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#5C5870"}),
		secCountHot:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#E8B663"}),
		cursorBar:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#6366F1", Dark: "#9C8DF0"}),
		cursorHot:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#E8B663"}),
		badgeActive:   lipgloss.NewStyle().Width(badgeColWidth).Align(lipgloss.Center).Foreground(lipgloss.AdaptiveColor{Light: "#166534", Dark: "#6EE7B7"}).Background(lipgloss.AdaptiveColor{Light: "#DCFCE7", Dark: "#142922"}),
		badgeWait:     lipgloss.NewStyle().Width(badgeColWidth).Align(lipgloss.Center).Foreground(lipgloss.AdaptiveColor{Light: "#075985", Dark: "#7DD3FC"}).Background(lipgloss.AdaptiveColor{Light: "#E0F2FE", Dark: "#152534"}),
		badgeAlert:    lipgloss.NewStyle().Width(badgeColWidth).Align(lipgloss.Center).Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#92400E", Dark: "#FCD34D"}).Background(lipgloss.AdaptiveColor{Light: "#FEF3C7", Dark: "#2D2212"}),
		badgeMuted:    lipgloss.NewStyle().Width(badgeColWidth).Align(lipgloss.Center).Foreground(lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#8E8AA3"}).Background(lipgloss.AdaptiveColor{Light: "#F4F4F5", Dark: "#201E2B"}),
		badgeLoading:  lipgloss.NewStyle().Width(badgeColWidth).Align(lipgloss.Center).Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#807C96"}).Background(lipgloss.AdaptiveColor{Light: "#F4F4F5", Dark: "#1D1B27"}),
		statusActive:  lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#52C598"}),
		statusWait:    lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#0369A1", Dark: "#6CAFD8"}),
		statusDone:    lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#15803D", Dark: "#5BA888"}),
		statusMuted:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#7C7991"}),
		prQuiet:       lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#69779B"}),
		prLink:        lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#2563EB", Dark: "#93B4F5"}),
		title:         lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#E2DFEE"}),
		titleSelected: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#09090B", Dark: "#FFFFFF"}),
		titleDone:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#7C7991"}),
		sub:           lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#6C6980"}),
		selBgSeq:      selPrefix,
		chipActive:    lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#166534", Dark: "#6EE7B7"}).Background(lipgloss.AdaptiveColor{Light: "#DCFCE7", Dark: "#132B23"}).Padding(0, 1),
		chipAlert:     lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#92400E", Dark: "#FCD34D"}).Background(lipgloss.AdaptiveColor{Light: "#FEF3C7", Dark: "#2F2312"}).Padding(0, 1),
		chipMuted:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#A6A2BC"}).Background(lipgloss.AdaptiveColor{Light: "#F4F4F5", Dark: "#211F2E"}).Padding(0, 1),
		drawerHead:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#F4F2FA"}),
		drawerKey:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#76738A"}),
		drawerVal:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#27272A", Dark: "#D4D0E5"}),
		drawerBody:    lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#3F3F46", Dark: "#C5C1D8"}),
		footer:        lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#6C6980"}),
		toast:         lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#059669", Dark: "#6EE7B7"}),
		warn:          lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FCD34D"}),
		warnBar:       lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#92400E", Dark: "#FCD34D"}).Background(lipgloss.AdaptiveColor{Light: "#FEF3C7", Dark: "#2D2212"}),
		scrollTrack:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#E4E4E7", Dark: "#242232"}),
		scrollThumb:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#A1A1AA", Dark: "#625E7A"}),
	}
}

type model struct {
	st          uiStyles
	pal         Palette
	width       int
	height      int
	demoMode    bool
	topo        *FleetTopology
	hasFull     bool
	syncing     bool
	lastTitle   string
	refreshNeed bool
	lastFullAt  time.Time
	lastFP      string

	layoutMode   LayoutMode
	showDetail   bool
	inspectorOff int
	inspectorMax int
	collapsed    map[string]bool
	selectedKey  string
	lastCol      int

	viewX        int
	viewY        int
	followCursor bool
	animFrame    int
	animRunning  bool
	scene        *Scene

	list listState

	spinner spinner.Model
	toast   string
	toastID int

	watcher   *homeWatcher
	pollArmed bool
	rawTopo   *FleetTopology // unfiltered data; topo is the filtered view every renderer reads
	filter    string
	filtering bool
	showHelp  bool
}

type appConfig struct {
	Demo     bool
	ListMode bool
}

func newModel(cfg appConfig) model {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#A1A1AA", Dark: "#5C5872"})

	mode := LayoutAuto
	if cfg.ListMode {
		mode = LayoutList
	}

	m := model{
		st:           makeUIStyles(),
		pal:          DefaultPalette(),
		demoMode:     cfg.Demo,
		syncing:      !cfg.Demo,
		layoutMode:   mode,
		collapsed:    make(map[string]bool),
		selectedKey:  "firstmate",
		followCursor: true,
		list:         newListState(),
		spinner:      sp,
	}
	if cfg.Demo {
		m.setTopo(DemoTopology())
		m.hasFull = true
		m.lastFullAt = m.topo.UpdatedAt
		m.rebuildListIndex()
	}
	return m
}

func cmdCollectFast() tea.Cmd {
	return func() tea.Msg { return fastTopoMsg{topo: Collect(true)} }
}

func cmdCollectFull() tea.Cmd {
	return func() tea.Msg { return fullTopoMsg{topo: Collect(false)} }
}

func cmdCollectIncremental(prev *FleetTopology) tea.Cmd {
	snap := prev
	return func() tea.Msg { return fullTopoMsg{topo: CollectIncremental(snap)} }
}

// cmdTickPoll is the heartbeat; with a file watcher running it only needs to catch remote homes and clock-based staleness.
func (m *model) cmdTickPoll() tea.Cmd {
	// Refreshes can start from ticks, file events or r; keep exactly one tick pending.
	if m.pollArmed {
		return nil
	}
	m.pollArmed = true
	every := 3 * time.Second
	if m.watcher != nil && m.watcher.alive {
		every = 15 * time.Second
	}
	return tea.Tick(every, func(time.Time) tea.Msg { return tickPollMsg{} })
}

func cmdAnimTick() tea.Cmd {
	return tea.Tick(450*time.Millisecond, func(time.Time) tea.Msg { return animTickMsg{} })
}

func cmdClearToast(id int) tea.Cmd {
	return tea.Tick(2500*time.Millisecond, func(time.Time) tea.Msg { return clearToastMsg{id: id} })
}

func cmdOpenURL(target, label string) tea.Cmd {
	return func() tea.Msg {
		if err := exec.Command("open", target).Start(); err != nil {
			return actionResultMsg{err: fmt.Errorf("打开失败: %w", err)}
		}
		return actionResultMsg{text: "已打开 " + label + " ↗"}
	}
}

func (m *model) setToast(msg string) tea.Cmd {
	m.toastID++
	m.toast = msg
	return cmdClearToast(m.toastID)
}

// setTopo stores fresh data and re-applies the active filter.
func (m *model) setTopo(t *FleetTopology) {
	m.rawTopo = t
	m.topo = filterTopology(t, m.filter)
}

// applyFilter re-filters the current data and refreshes whichever view is showing.
func (m *model) applyFilter() tea.Cmd {
	m.topo = filterTopology(m.rawTopo, m.filter)
	m.rebuildListIndex()
	if m.isGraphMode() {
		m.followCursor = true
		m.rebuildLayout()
	}
	return m.ensureAnimRunning()
}

func windowTitleFor(topo *FleetTopology) string {
	if topo != nil && len(topo.NeedYouItems) > 0 {
		return fmt.Sprintf("[%d!] FirstMate", len(topo.NeedYouItems))
	}
	return "FirstMate"
}

func (m *model) syncWindowTitle() tea.Cmd {
	desired := windowTitleFor(m.topo)
	if desired == m.lastTitle {
		return nil
	}
	m.lastTitle = desired
	return tea.SetWindowTitle(desired)
}

func (m *model) isGraphMode() bool {
	switch m.layoutMode {
	case LayoutGraph:
		return true
	case LayoutList:
		return false
	default:
		return m.width == 0 || m.width >= 100
	}
}

func (m *model) useRightInspector() bool {
	return m.showDetail && m.width >= 108
}

func (m *model) graphPaneDims() (graphW, graphH, inspW, inspH int) {
	bodyH := m.height - 3 // 2 header rows + 1 footer row
	if bodyH < 6 {
		bodyH = 6
	}
	if !m.showDetail {
		return maxInt(40, m.width), bodyH, 0, 0
	}
	if m.useRightInspector() {
		iw := m.width * 38 / 100
		if iw < 38 {
			iw = 38
		}
		if iw > 56 {
			iw = 56
		}
		gw := m.width - iw - 1
		if gw < 40 {
			gw = 40
		}
		return gw, bodyH, iw, bodyH
	}
	// Stacked bottom inspector when terminal is 100..107 cols or forced graph on narrow terminal.
	ih := bodyH / 2
	if ih < 8 {
		ih = 8
	}
	gh := bodyH - ih - 1
	if gh < 4 {
		gh = 4
	}
	return maxInt(40, m.width), gh, maxInt(40, m.width), ih
}

func (m *model) needsAnimation() bool {
	return m.isGraphMode() && m.scene != nil && m.scene.HasAnimatedEdges
}

func (m *model) ensureAnimRunning() tea.Cmd {
	if m.animRunning || !m.needsAnimation() {
		return nil
	}
	m.animRunning = true
	return cmdAnimTick()
}

func (m *model) Init() tea.Cmd {
	if m.demoMode {
		m.animRunning = true
		return tea.Batch(m.syncWindowTitle(), cmdAnimTick())
	}
	m.watcher = newHomeWatcher()
	m.watcher.sync(firstmateHome(), nil)
	return tea.Batch(m.syncWindowTitle(), m.spinner.Tick, cmdCollectFast(), cmdCollectFull(), m.watcher.wait())
}

func (m *model) rebuildLayout() {
	gw, _, _, _ := m.graphPaneDims()
	m.scene = BuildLayout(m.topo, LayoutOptions{
		ViewWidth: gw,
		Collapsed: m.collapsed,
	})
	m.ensureSelectionValid()
	if m.followCursor {
		m.ensureSelectedVisible()
	}
	m.clampCamera()
	m.repaintCanvas()
}

func (m *model) repaintCanvas() {
	if m.scene == nil {
		m.rebuildLayout()
		return
	}
	RenderScene(m.scene, m.pal, RenderOptions{
		SelectedKey: m.selectedKey,
		Collapsed:   m.collapsed,
		AnimFrame:   m.animFrame,
		Now:         time.Now(),
	})
}

func (m *model) ensureSelectionValid() {
	if m.scene == nil || len(m.scene.Nodes) == 0 {
		return
	}
	if _, ok := m.scene.ByKey[m.selectedKey]; ok {
		return
	}
	if _, ok := m.scene.ByKey["firstmate"]; ok {
		m.selectedKey = "firstmate"
		return
	}
	m.selectedKey = m.scene.Nodes[0].Node.Key
}

func (m *model) clampCamera() {
	if m.scene == nil {
		return
	}
	vw, vh, _, _ := m.graphPaneDims()
	maxX := m.scene.CanvasW - vw
	if maxX < 0 {
		maxX = 0
	}
	maxY := m.scene.CanvasH - vh
	if maxY < 0 {
		maxY = 0
	}
	if m.viewX < 0 {
		m.viewX = 0
	}
	if m.viewX > maxX {
		m.viewX = maxX
	}
	if m.viewY < 0 {
		m.viewY = 0
	}
	if m.viewY > maxY {
		m.viewY = maxY
	}
}

func (m *model) ensureSelectedVisible() {
	if m.scene == nil {
		return
	}
	sn, ok := m.scene.ByKey[m.selectedKey]
	if !ok {
		return
	}
	vw, vh, _, _ := m.graphPaneDims()
	padX, padY := 3, 2

	if sn.Rect.X-padX < m.viewX {
		m.viewX = sn.Rect.X - padX
	} else if sn.Rect.Right()+padX >= m.viewX+vw {
		m.viewX = sn.Rect.Right() + padX - vw + 1
	}

	if sn.Rect.Y-padY < m.viewY {
		m.viewY = sn.Rect.Y - padY
	} else if sn.Rect.Bottom()+padY >= m.viewY+vh {
		m.viewY = sn.Rect.Bottom() + padY - vh + 1
	}
	m.clampCamera()
}

func (m *model) selectedNode() *TopoNode {
	if m.scene == nil {
		return nil
	}
	if sn, ok := m.scene.ByKey[m.selectedKey]; ok {
		return sn.Node
	}
	return nil
}

func (m *model) laneCount() int {
	if m.scene == nil {
		return 0
	}
	maxCol := -1
	for _, sn := range m.scene.Nodes {
		if sn.Col > maxCol {
			maxCol = sn.Col
		}
	}
	return maxCol + 1
}

func (m *model) nodesInCol(col int) []*SceneNode {
	var out []*SceneNode
	for i := range m.scene.Nodes {
		if m.scene.Nodes[i].Col == col {
			out = append(out, &m.scene.Nodes[i])
		}
	}
	return out
}

func (m *model) focusNode(key string) {
	if m.scene == nil {
		return
	}
	if sn, ok := m.scene.ByKey[key]; ok {
		if m.selectedKey != key {
			m.inspectorOff = 0
		}
		m.selectedKey = key
		if sn.Col >= 0 {
			m.lastCol = sn.Col
		}
		m.followCursor = true
		m.ensureSelectedVisible()
		m.repaintCanvas()
	}
}

func (m *model) moveVertical(delta int) {
	if m.scene == nil || len(m.scene.Nodes) == 0 {
		return
	}
	cur, ok := m.scene.ByKey[m.selectedKey]
	if !ok {
		return
	}
	prevKey := m.selectedKey
	m.followCursor = true

	if delta < 0 {
		switch cur.Level {
		case 0:
			return
		case 1:
			m.selectedKey = "captain"
		case 2:
			m.lastCol = cur.Col
			m.selectedKey = "firstmate"
		case 3:
			m.lastCol = cur.Col
			colNodes := m.nodesInCol(cur.Col)
			for i, cn := range colNodes {
				if cn.Node.Key != cur.Node.Key {
					continue
				}
				if i > 0 {
					m.selectedKey = colNodes[i-1].Node.Key
				} else if cur.Node.ParentKey == "firstmate" {
					m.selectedKey = "firstmate"
				}
				break
			}
		}
	} else {
		switch cur.Level {
		case 0:
			m.selectedKey = "firstmate"
		case 1:
			lanes := m.laneCount()
			if lanes == 0 {
				return
			}
			targetCol := m.lastCol
			if targetCol < 0 || targetCol >= lanes {
				targetCol = 0
			}
			colNodes := m.nodesInCol(targetCol)
			if len(colNodes) > 0 {
				m.selectedKey = colNodes[0].Node.Key
			}
		case 2, 3:
			m.lastCol = cur.Col
			colNodes := m.nodesInCol(cur.Col)
			for i, cn := range colNodes {
				if cn.Node.Key == cur.Node.Key && i+1 < len(colNodes) {
					m.selectedKey = colNodes[i+1].Node.Key
					break
				}
			}
		}
	}
	if m.selectedKey != prevKey {
		m.inspectorOff = 0
	}
}

func (m *model) moveHorizontal(delta int) {
	if m.scene == nil {
		return
	}
	cur, ok := m.scene.ByKey[m.selectedKey]
	if !ok {
		return
	}
	lanes := m.laneCount()
	if lanes <= 1 {
		return
	}
	prevKey := m.selectedKey
	m.followCursor = true
	if cur.Col < 0 {
		target := 0
		if delta < 0 {
			target = lanes - 1
		}
		colNodes := m.nodesInCol(target)
		if len(colNodes) > 0 {
			m.lastCol = target
			m.selectedKey = colNodes[0].Node.Key
		}
	} else {
		nextCol := cur.Col + delta
		if nextCol < 0 {
			nextCol = 0
		}
		if nextCol >= lanes {
			nextCol = lanes - 1
		}
		if nextCol != cur.Col {
			m.lastCol = nextCol
			colNodes := m.nodesInCol(nextCol)
			if len(colNodes) > 0 {
				idx := cur.Row
				if idx >= len(colNodes) {
					idx = len(colNodes) - 1
				}
				m.selectedKey = colNodes[idx].Node.Key
			}
		}
	}
	if m.selectedKey != prevKey {
		m.inspectorOff = 0
	}
}

func (m *model) toggleCurrentBranchFold() bool {
	n := m.selectedNode()
	if n == nil {
		return false
	}
	targetKey := ""
	if n.Role == RoleSecondMate {
		targetKey = n.Key
	} else if n.Role == RoleWorker && strings.HasPrefix(n.ParentKey, "sm:") {
		targetKey = n.ParentKey
	}
	if targetKey == "" {
		return false
	}
	m.collapsed[targetKey] = !m.collapsed[targetKey]
	if m.collapsed[targetKey] {
		m.selectedKey = targetKey
		m.inspectorOff = 0
	}
	m.followCursor = true
	return true
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.isGraphMode() {
			m.rebuildLayout()
		} else {
			m.rebuildListIndex()
		}
		return m, m.ensureAnimRunning()

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if m.syncing {
			return m, cmd
		}
		return m, nil

	case animTickMsg:
		if !m.needsAnimation() {
			m.animRunning = false
			if m.isGraphMode() {
				m.repaintCanvas()
			}
			return m, nil
		}
		m.animFrame = (m.animFrame + 1) % 240
		if m.width > 0 && m.isGraphMode() {
			m.repaintCanvas()
		}
		return m, cmdAnimTick()

	case fastTopoMsg:
		if !m.hasFull && msg.topo != nil {
			m.setTopo(msg.topo)
			m.rebuildListIndex()
			if m.isGraphMode() {
				m.rebuildLayout()
			}
			return m, tea.Batch(m.syncWindowTitle(), m.ensureAnimRunning())
		}
		return m, nil

	case fullTopoMsg:
		var cmds []tea.Cmd
		if msg.topo != nil {
			m.setTopo(msg.topo)
			// Edits made before a newly discovered home was watched would otherwise wait for the heartbeat.
			if m.watcher != nil && m.watcher.sync(firstmateHome(), msg.topo.LocalHomes) &&
				computeLocalFingerprint(firstmateHome(), msg.topo.LocalHomes) != msg.topo.Fingerprint {
				m.refreshNeed = true
			}
			m.hasFull = true
			m.syncing = false
			m.lastFullAt = msg.topo.UpdatedAt
			m.lastFP = msg.topo.Fingerprint
			m.rebuildListIndex()
			if m.isGraphMode() {
				m.rebuildLayout()
			}
			if cmd := m.syncWindowTitle(); cmd != nil {
				cmds = append(cmds, cmd)
			}
			if cmd := m.ensureAnimRunning(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		if m.refreshNeed {
			m.refreshNeed = false
			m.syncing = true
			cmds = append(cmds, m.spinner.Tick, cmdCollectFull())
			return m, tea.Batch(cmds...)
		}
		cmds = append(cmds, m.cmdTickPoll())
		return m, tea.Batch(cmds...)

	case tickPollMsg:
		m.pollArmed = false
		if m.demoMode || m.syncing || m.topo == nil {
			return m, m.cmdTickPoll()
		}
		fp := computeLocalFingerprint(firstmateHome(), m.topo.LocalHomes)
		heartbeat := 60 * time.Second
		if m.topo.HasRemote {
			heartbeat = 15 * time.Second
		}
		if fp != m.lastFP || time.Since(m.lastFullAt) >= heartbeat {
			m.syncing = true
			return m, tea.Batch(m.spinner.Tick, cmdCollectIncremental(m.rawTopo))
		}
		return m, m.cmdTickPoll()

	case fsChangedMsg:
		next := m.watcher.wait()
		if m.syncing {
			// The running collect may have read the files before this change; collect again when it lands.
			m.refreshNeed = true
			return m, next
		}
		if m.rawTopo == nil {
			return m, next
		}
		if computeLocalFingerprint(firstmateHome(), m.rawTopo.LocalHomes) != m.lastFP {
			m.syncing = true
			return m, tea.Batch(next, m.spinner.Tick, cmdCollectIncremental(m.rawTopo))
		}
		return m, next

	case clearToastMsg:
		if msg.id == m.toastID {
			m.toast = ""
		}
		return m, nil

	case actionResultMsg:
		if msg.err != nil {
			return m, m.setToast(msg.err.Error())
		}
		return m, m.setToast(msg.text)

	case tea.MouseMsg:
		if !m.isGraphMode() {
			return m.handleListMouse(msg)
		}
		return m.handleGraphMouse(msg)

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.showHelp {
			m.showHelp = false
			return m, nil
		}
		if m.filtering {
			return m, m.handleFilterKey(msg)
		}
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "?":
			m.showHelp = true
			return m, nil
		case "f", "/":
			m.filtering = true
			return m, nil
		case "y":
			text, label := copyTarget(m.currentNode())
			if text == "" {
				return m, m.setToast("当前节点没有可复制的内容")
			}
			return m, cmdCopy(text, label)
		case "t":
			n := m.currentNode()
			if n == nil || n.Term.Backend == "" {
				return m, m.setToast("当前节点没有记录终端位置")
			}
			return m, cmdJumpTerminal(n.Term, n.ID)
		case "esc":
			if m.filter != "" && !(m.isGraphMode() && m.showDetail) {
				m.filter = ""
				return m, m.applyFilter()
			}
		case "m":
			if m.isGraphMode() {
				m.layoutMode = LayoutList
				m.rebuildListIndex()
			} else {
				m.layoutMode = LayoutGraph
				m.followCursor = true
				m.rebuildLayout()
			}
			return m, m.ensureAnimRunning()
		case "r":
			if m.demoMode {
				m.setTopo(DemoTopology())
				m.rebuildListIndex()
				if m.isGraphMode() {
					m.rebuildLayout()
				}
				return m, m.setToast("已刷新")
			}
			if m.syncing {
				m.refreshNeed = true
				return m, nil
			}
			m.syncing = true
			return m, tea.Batch(m.spinner.Tick, cmdCollectFull())
		}
		if !m.isGraphMode() {
			return m.handleListKey(msg)
		}
		return m.handleGraphKey(msg)
	}
	return m, nil
}

func (m *model) handleGraphMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	gw, gh, _, _ := m.graphPaneDims()
	inInspector := m.showDetail && ((m.useRightInspector() && msg.X > gw) || (!m.useRightInspector() && msg.Y >= 2+gh+1))

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if inInspector {
			m.inspectorOff -= 3
			if m.inspectorOff < 0 {
				m.inspectorOff = 0
			}
			return m, nil
		}
		m.followCursor = false
		if msg.Shift {
			m.viewX -= 6
		} else {
			m.viewY -= 3
		}
		m.clampCamera()
		return m, nil
	case tea.MouseButtonWheelDown:
		if inInspector {
			m.inspectorOff += 3
			if m.inspectorOff > m.inspectorMax {
				m.inspectorOff = m.inspectorMax
			}
			return m, nil
		}
		m.followCursor = false
		if msg.Shift {
			m.viewX += 6
		} else {
			m.viewY += 3
		}
		m.clampCamera()
		return m, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress || m.scene == nil || inInspector {
			return m, nil
		}
		if msg.Y >= 2 && msg.Y < 2+gh && msg.X < gw {
			cx := m.viewX + msg.X
			cy := m.viewY + (msg.Y - 2)
			if hit := m.scene.NodeAt(cx, cy); hit != nil {
				if hit.Node.Key == m.selectedKey {
					if hit.Node.Role == RoleSecondMate {
						m.toggleCurrentBranchFold()
						m.rebuildLayout()
						return m, m.ensureAnimRunning()
					}
					m.showDetail = !m.showDetail
					m.inspectorOff = 0
					m.rebuildLayout()
					return m, nil
				}
				m.focusNode(hit.Node.Key)
				return m, nil
			}
			if stub := m.scene.StubAt(cx, cy); stub != nil {
				if stub.Kind == StubCollapsed && stub.ParentKey != "" {
					m.collapsed[stub.ParentKey] = false
					m.rebuildLayout()
					return m, m.ensureAnimRunning()
				}
			}
		}
	}
	return m, nil
}

func (m *model) scrollInspector(delta int) {
	_, _, iw, ih := m.graphPaneDims()
	if iw > 0 && ih > 0 {
		_, m.inspectorMax = m.renderInspectorPane(m.selectedNode(), iw, ih)
	}
	m.inspectorOff += delta
	if m.inspectorOff < 0 {
		m.inspectorOff = 0
	}
	if m.inspectorOff > m.inspectorMax {
		m.inspectorOff = m.inspectorMax
	}
}

func (m *model) handleGraphKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Existing keys, plus yazi's where fm-todos has the same action: Tab = spot, J/K = scroll the preview.
	if m.showDetail {
		switch msg.String() {
		case "esc", "tab", "enter":
			m.showDetail = false
			m.inspectorOff = 0
			m.rebuildLayout()
			return m, nil
		case "K":
			m.scrollInspector(-5)
			return m, nil
		case "J":
			m.scrollInspector(5)
			return m, nil
		case "pgup", "ctrl+u":
			m.scrollInspector(-8)
			return m, nil
		case "pgdown", "ctrl+d":
			m.scrollInspector(8)
			return m, nil
		}
	}

	switch msg.String() {
	case "up", "k":
		m.moveVertical(-1)
	case "down", "j":
		m.moveVertical(1)
	case "left", "h":
		m.moveHorizontal(-1)
	case "right", "l":
		m.moveHorizontal(1)
	case " ":
		if m.toggleCurrentBranchFold() {
			m.rebuildLayout()
			return m, m.ensureAnimRunning()
		}
		return m, nil
	case "tab", "enter":
		m.showDetail = true
		m.inspectorOff = 0
		m.rebuildLayout()
		return m, nil
	case "o":
		return m, openCmd(m.selectedNode())
	default:
		return m, nil
	}
	m.inspectorOff = 0
	m.ensureSelectedVisible()
	m.repaintCanvas()
	return m, nil
}

func (m *model) handleListMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	tabs := m.listTabs()
	bodyTop := 2
	if len(tabs) > 1 {
		bodyTop = 3
	}
	bodyHeight := maxInt(4, m.height-bodyTop-1)

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.list.follow = false
		m.list.offset -= 3
		if m.list.offset < 0 {
			m.list.offset = 0
		}
		return m, nil
	case tea.MouseButtonWheelDown:
		m.list.follow = false
		m.list.offset += 3
		maxOff := maxInt(0, m.list.totalLines-bodyHeight)
		if m.list.offset > maxOff {
			m.list.offset = maxOff
		}
		return m, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		if len(tabs) > 1 && msg.Y == 1 {
			for _, tz := range m.list.tabZones {
				if msg.X >= tz.x0 && msg.X < tz.x1 {
					if m.list.selectedTab != tz.target {
						m.list.selectedTab = tz.target
						m.list.offset = 0
						m.list.follow = true
						m.rebuildListIndex()
					}
					return m, nil
				}
			}
		}
		if msg.Y >= bodyTop && msg.Y < bodyTop+bodyHeight {
			absLine := m.list.offset + (msg.Y - bodyTop)
			for _, lz := range m.list.linkZones {
				if absLine == lz.line && msg.X >= lz.x0 && msg.X < lz.x1 {
					return m, cmdOpenURL(lz.target, lz.label)
				}
			}
			for _, hz := range m.list.headerZones {
				if absLine == hz.line && msg.X >= hz.x0 && msg.X < hz.x1 {
					groups := m.listGroups()
					m.listToggleSection(hz.sec, groups[hz.sec])
					m.list.selectedKey = hz.key
					m.list.follow = true
					m.rebuildListIndex()
					return m, nil
				}
			}
			for _, cz := range m.list.cardZones {
				if absLine >= cz.start && absLine <= cz.end && msg.X >= cz.x0 && msg.X < cz.x1 {
					if m.list.selectedKey == cz.itemKey {
						m.list.expanded[cz.itemKey] = !m.list.expanded[cz.itemKey]
					} else {
						m.list.selectedKey = cz.itemKey
						m.list.expanded[cz.itemKey] = true
					}
					m.list.follow = true
					return m, nil
				}
			}
		}
	}
	return m, nil
}

func (m *model) handleListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		m.listMove(-1)
	case "down", "j":
		m.listMove(1)
	case "left", "h", "[":
		m.listSwitchTab(-1)
	case "right", "l", "]":
		m.listSwitchTab(1)
	case "enter", "tab":
		if cur, ok := m.listSelectedNode(); ok {
			if cur.isHeader {
				groups := m.listGroups()
				m.listToggleSection(cur.sec, groups[cur.sec])
				m.rebuildListIndex()
			} else {
				m.list.expanded[cur.key] = !m.list.expanded[cur.key]
				m.list.follow = true
			}
		}
	case " ":
		if cur, ok := m.listSelectedNode(); ok {
			groups := m.listGroups()
			m.listToggleSection(cur.sec, groups[cur.sec])
			m.list.selectedKey = listHeaderKey(cur.sec)
			m.rebuildListIndex()
		}
	case "esc":
		if cur, ok := m.listSelectedNode(); ok && !cur.isHeader && m.list.expanded[cur.key] {
			m.list.expanded[cur.key] = false
		}
	case "o":
		if cur, ok := m.listSelectedNode(); ok {
			return m, openCmd(cur.node)
		}
	}
	return m, nil
}

// openCmd opens a node's PR, else its report; nil when there is nothing to open.
func openCmd(n *TopoNode) tea.Cmd {
	switch {
	case n == nil:
		return nil
	case n.PRURL != "":
		return cmdOpenURL(n.PRURL, "PR "+n.PRNum)
	case n.ReportAbsPath != "":
		return cmdOpenURL(n.ReportAbsPath, "报告")
	}
	return nil
}

type overflowCounts struct {
	Above, Below, Left, Right int
}

func (m *model) computeOverflow() overflowCounts {
	var ov overflowCounts
	if m.scene == nil {
		return ov
	}
	vw, vh, _, _ := m.graphPaneDims()
	for _, sn := range m.scene.Nodes {
		if sn.Rect.Bottom() < m.viewY {
			ov.Above++
		}
		if sn.Rect.Y >= m.viewY+vh {
			ov.Below++
		}
		if sn.Rect.Right() < m.viewX {
			ov.Left++
		}
		if sn.Rect.X >= m.viewX+vw {
			ov.Right++
		}
	}
	return ov
}

func (m *model) renderHeaderRight() string {
	ago := ""
	if !m.lastFullAt.IsZero() {
		ago = m.st.dim.Render(agoText(m.lastFullAt, time.Now())+"更新") + " "
	}
	if m.syncing {
		return m.spinner.View() + " " + ago
	}
	return ago
}

// renderHeaderLeft is the brand plus fleet-wide counts, so the state reads without finding the Captain card.
func (m *model) renderHeaderLeft(withCounts bool) string {
	left := " " + m.st.brand.Render("FirstMate")
	if m.demoMode {
		left += " " + m.st.demoBadge.Render("DEMO")
	}
	t := m.rawTopo
	if t == nil || !withCounts {
		return left
	}
	working, queued := 0, len(t.DirectQueued)
	for _, w := range t.DirectWorkers {
		if w.Status == StatusActive {
			working++
		}
	}
	for _, g := range t.SecondMates {
		queued += len(g.Queued)
		for _, w := range g.Workers {
			if w.Status == StatusActive {
				working++
			}
		}
	}
	need := fmt.Sprintf("待你处理 %d", len(t.NeedYouItems))
	if len(t.NeedYouItems) > 0 {
		need = m.st.secCountHot.Render(need)
	} else {
		need = m.st.muted.Render(need)
	}
	return left + "   " + need + m.st.muted.Render(fmt.Sprintf(" · 进行中 %d · 排期 %d", working, queued))
}

func (m *model) renderGraphHeader() string {
	w := maxInt(40, m.width)
	return m.renderHeaderRow(w) + "\n" + m.renderStatusRule(w)
}

// renderHeaderRow lays out brand+counts on the left and sync state on the right, dropping the counts when narrow.
func (m *model) renderHeaderRow(w int) string {
	left, right := m.renderHeaderLeft(true), m.renderHeaderRight()
	if ansiDisplayWidth(left)+ansiDisplayWidth(right)+1 > w {
		left = m.renderHeaderLeft(false)
	}
	gap := maxInt(1, w-ansiDisplayWidth(left)-ansiDisplayWidth(right))
	return left + strings.Repeat(" ", gap) + right
}

func (m *model) renderFooter() string {
	if m.filtering {
		return " " + m.st.warn.Render("过滤: "+m.filter+"▌") + m.st.footer.Render(fmt.Sprintf("  %d 项匹配 · Enter 确定 · Esc 取消", matchCount(m.topo)))
	}
	if m.toast != "" {
		return " " + m.st.toast.Render(m.toast)
	}
	var hints []string
	if m.filter != "" {
		hints = append(hints, fmt.Sprintf("过滤「%s」%d 项 · Esc 清除", m.filter, matchCount(m.topo)))
	}
	n := m.currentNode()
	switch {
	case m.isGraphMode() && m.showDetail:
		hints = append(hints, "Esc 收起详情 · J/K 滚动")
	case m.isGraphMode():
		hints = append(hints, "Enter 详情")
	default:
		hints = append(hints, "Enter 展开")
	}
	if n != nil && (n.PRURL != "" || n.ReportAbsPath != "") {
		hints = append(hints, "o 打开")
	}
	if m.isGraphMode() && n != nil && (n.Role == RoleSecondMate || (n.Role == RoleWorker && strings.HasPrefix(n.ParentKey, "sm:"))) {
		hints = append(hints, "Space 折叠")
	}
	if n != nil && n.Term.Backend != "" {
		hints = append(hints, "t 终端")
	}
	hints = append(hints, "f 过滤", "? 帮助")
	return " " + m.st.footer.Render(truncateCells(strings.Join(hints, " · "), maxInt(20, m.width-2)))
}

// healthWarning explains why the board may not reflect reality, or returns "".
func (m *model) healthWarning() string {
	if m.demoMode || m.rawTopo == nil {
		return ""
	}
	now := time.Now()
	var parts []string
	if errs := m.rawTopo.Errors; len(errs) > 0 {
		msg := fmt.Sprintf("%d 个数据源读取失败（%s: %s）", len(errs), errs[0].Owner, firstLine(errs[0].Message))
		parts = append(parts, msg)
	}
	if fm := m.rawTopo.FirstMate; fm != nil {
		switch {
		case fm.Status == StatusOffline:
			parts = append(parts, "FirstMate 未运行")
		case fm.IsStale(now):
			parts = append(parts, "FirstMate 心跳 "+formatAge(fm.LastActivityAt, now)+"前")
		}
	}
	if !m.lastFullAt.IsZero() && now.Sub(m.lastFullAt) > 5*time.Minute {
		parts = append(parts, "数据 "+formatAge(m.lastFullAt, now)+"前未刷新")
	}
	return strings.Join(parts, " · ")
}

// renderStatusRule is the divider under the header; it turns into a warning bar when data is suspect.
func (m *model) renderStatusRule(w int) string {
	if warn := m.healthWarning(); warn != "" {
		return m.st.warnBar.Render(truncateCells(" ⚠ "+warn, w) + strings.Repeat(" ", maxInt(0, w-ansiDisplayWidth(truncateCells(" ⚠ "+warn, w)))))
	}
	return m.st.rule.Render(strings.Repeat("─", w))
}

func (m *model) renderHelp() string {
	// Where yazi has the same action, its key works too (Tab, J/K, f, [ ]).
	keys := [][2]string{
		{"↑↓←→ / hjkl", "移动选择"},
		{"Enter / Tab", "详情（清单：展开）"},
		{"J / K", "详情打开时滚动详情；j/k 照常移动"},
		{"Esc", "收起详情 / 清除过滤"},
		{"Space", "折叠 / 展开 Second Mate 分组"},
		{"f 或 /", "过滤（ID、标题、仓库、状态、agent，空格分隔多个词）"},
		{"o", "打开 PR 或报告"},
		{"y", "复制 PR 链接、报告路径或 ID"},
		{"t", "跳到任务所在终端（rex / herdr / tmux）"},
		{"[ ] 或 h l", "清单：切换分组标签"},
		{"m", "切换架构图 / 清单"},
		{"r", "立即刷新"},
		{"鼠标", "点选；再点打开详情；滚轮平移，Shift+滚轮横移"},
		{"?", "帮助"},
		{"q", "退出"},
	}
	var b strings.Builder
	b.WriteString(m.st.drawerHead.Render("快捷键") + "\n\n")
	for _, k := range keys {
		pad := strings.Repeat(" ", maxInt(1, 14-ansiDisplayWidth(k[0])))
		b.WriteString(m.st.drawerKey.Render(k[0]+pad) + m.st.drawerVal.Render(k[1]) + "\n")
	}
	b.WriteString("\n" + m.st.dim.Render("fm-todos "+buildVersion()+" · 按任意键关闭"))
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(m.st.rule.GetForeground()).Padding(1, 3).Render(b.String())
	return lipgloss.Place(maxInt(40, m.width), maxInt(10, m.height), lipgloss.Center, lipgloss.Center, box)
}

func (m *model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return "加载中…"
	}
	if m.showHelp {
		return m.renderHelp()
	}
	if !m.isGraphMode() {
		return m.renderListView()
	}
	if m.scene == nil {
		m.rebuildLayout()
	}

	gw, gh, iw, ih := m.graphPaneDims()
	graphOut := m.scene.Canvas.RenderViewport(m.viewX, m.viewY, gw, gh)

	var body string
	if !m.showDetail {
		body = graphOut
	} else if m.useRightInspector() {
		inspLines, maxOff := m.renderInspectorPane(m.selectedNode(), iw, ih)
		m.inspectorMax = maxOff
		gLines := strings.Split(graphOut, "\n")
		div := m.st.rule.Render("│")
		merged := make([]string, gh)
		for i := 0; i < gh; i++ {
			gl := ""
			if i < len(gLines) {
				gl = gLines[i]
			}
			il := ""
			if i < len(inspLines) {
				il = inspLines[i]
			}
			merged[i] = gl + div + il
		}
		body = strings.Join(merged, "\n")
	} else {
		inspLines, maxOff := m.renderInspectorPane(m.selectedNode(), iw, ih)
		m.inspectorMax = maxOff
		body = graphOut + "\n" + m.st.rule.Render(strings.Repeat("─", m.width)) + "\n" + strings.Join(inspLines, "\n")
	}

	return m.renderGraphHeader() + "\n" + body + "\n" + m.renderFooter()
}

func shortenPath(p string) string {
	if p == "" {
		return ""
	}
	home, _ := os.UserHomeDir()
	if home != "" && strings.HasPrefix(p, home+"/") {
		return "~/" + strings.TrimPrefix(p, home+"/")
	}
	return p
}

// currentNode is the selected node in whichever view is showing.
func (m *model) currentNode() *TopoNode {
	if m.isGraphMode() {
		return m.selectedNode()
	}
	if cur, ok := m.listSelectedNode(); ok {
		return cur.node
	}
	return nil
}

func (m *model) handleFilterKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.Type {
	case tea.KeyEsc:
		m.filtering = false
		m.filter = ""
	case tea.KeyEnter:
		m.filtering = false
		return nil
	case tea.KeyBackspace:
		r := []rune(m.filter)
		if len(r) == 0 {
			m.filtering = false
			return nil
		}
		m.filter = string(r[:len(r)-1])
	case tea.KeyCtrlU:
		m.filter = ""
	case tea.KeySpace:
		m.filter += " "
	case tea.KeyRunes:
		m.filter += string(msg.Runes)
	default:
		return nil
	}
	return m.applyFilter()
}
