package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

const badgeColWidth = 8 // 3 CJK chars (6 cells) + 1 space each side

type fastDataMsg struct{ data FleetData }
type fullDataMsg struct{ data FleetData }
type tickPollMsg struct{}
type clearToastMsg struct{ id int }
type openTargetMsg struct {
	label string
	err   error
}
type copyMsg struct {
	label string
	err   error
}

type navNode struct {
	isHeader bool
	sec      SectionKey
	key      string // "header:<sec>" or item.Key
}

type tabZone struct {
	target string
	x0, x1 int
}

type headerZone struct {
	sec    SectionKey
	key    string
	line   int
	x0, x1 int
}

type cardZone struct {
	itemKey string
	sec     SectionKey
	start   int
	end     int
	x0, x1  int
}

type linkZone struct {
	target string // URL or absolute file path
	label  string
	line   int
	x0, x1 int
}

type viewLayout struct {
	topLines    []string
	bodyLines   []string
	bodyTop     int
	bodyHeight  int
	totalLines  int
	tabZones    []tabZone
	headerZones []headerZone
	cardZones   []cardZone
	linkZones   []linkZone
	footerLine  string
	emptyState  bool
}

type styles struct {
	brand        lipgloss.Style
	muted        lipgloss.Style
	dim          lipgloss.Style
	rule         lipgloss.Style
	tabActive    lipgloss.Style
	tabInactive  lipgloss.Style
	secNeedYou   lipgloss.Style
	secUnderway  lipgloss.Style
	secCharted   lipgloss.Style
	secLanded    lipgloss.Style
	secEmpty     lipgloss.Style
	secCount     lipgloss.Style
	secCountHot  lipgloss.Style
	cursorBar    lipgloss.Style
	cursorHot    lipgloss.Style
	badgeActive  lipgloss.Style
	badgeWait    lipgloss.Style
	badgeAlert   lipgloss.Style
	badgeMuted   lipgloss.Style
	badgeLoading lipgloss.Style
	prQuiet      lipgloss.Style
	prActive     lipgloss.Style
	title        lipgloss.Style
	titleSelected lipgloss.Style
	titleDone    lipgloss.Style
	sub          lipgloss.Style
	ageStale     lipgloss.Style
	detailBody   lipgloss.Style
	detailKey    lipgloss.Style
	detailVal    lipgloss.Style
	selBgSeq     string
	warning      lipgloss.Style
	footer       lipgloss.Style
	toast        lipgloss.Style
	searchBox    lipgloss.Style
	scrollTrack  lipgloss.Style
	scrollThumb  lipgloss.Style
}

func makeStyles() styles {
	selBg := lipgloss.AdaptiveColor{Light: "#F3F2F8", Dark: "#1E1C2A"}
	selProbe := lipgloss.NewStyle().Background(selBg).Render("X")
	selPrefix, _, _ := strings.Cut(selProbe, "X")

	return styles{
		brand: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#ECEAF4"}),
		muted: lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#76738A"}),
		dim:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#A1A1AA", Dark: "#524F64"}),
		rule:  lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#E4E4E7", Dark: "#282636"}),

		tabActive:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#F4F2FA"}).Background(lipgloss.AdaptiveColor{Light: "#E4E4E7", Dark: "#292638"}).Padding(0, 1),
		tabInactive: lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#6D6A80"}).Padding(0, 1),

		secNeedYou:  lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#E8B663"}),
		secUnderway: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#3F3F46", Dark: "#A6A3B8"}),
		secCharted:  lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#7D7A92"}),
		secLanded:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#6C6980"}),
		secEmpty:    lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#A1A1AA", Dark: "#4E4B60"}),
		secCount:    lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#5C5870"}),
		secCountHot: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#E8B663"}),

		cursorBar: lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#6366F1", Dark: "#9C8DF0"}),
		cursorHot: lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#E8B663"}),

		// Restrained dark-tinted pills (15% opacity tint aesthetic, fixed 8-cell grid width)
		badgeActive: lipgloss.NewStyle().
			Width(badgeColWidth).Align(lipgloss.Center).
			Foreground(lipgloss.AdaptiveColor{Light: "#166534", Dark: "#6EE7B7"}).
			Background(lipgloss.AdaptiveColor{Light: "#DCFCE7", Dark: "#142922"}),
		badgeWait: lipgloss.NewStyle().
			Width(badgeColWidth).Align(lipgloss.Center).
			Foreground(lipgloss.AdaptiveColor{Light: "#075985", Dark: "#7DD3FC"}).
			Background(lipgloss.AdaptiveColor{Light: "#E0F2FE", Dark: "#152534"}),
		badgeAlert: lipgloss.NewStyle().
			Width(badgeColWidth).Align(lipgloss.Center).Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#92400E", Dark: "#FCD34D"}).
			Background(lipgloss.AdaptiveColor{Light: "#FEF3C7", Dark: "#2D2212"}),
		badgeMuted: lipgloss.NewStyle().
			Width(badgeColWidth).Align(lipgloss.Center).
			Foreground(lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#8E8AA3"}).
			Background(lipgloss.AdaptiveColor{Light: "#F4F4F5", Dark: "#201E2B"}),
		badgeLoading: lipgloss.NewStyle().
			Width(badgeColWidth).Align(lipgloss.Center).
			Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#807C96"}).
			Background(lipgloss.AdaptiveColor{Light: "#F4F4F5", Dark: "#1D1B27"}),

		prQuiet:       lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#69779B"}),
		prActive:      lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#2563EB", Dark: "#93B4F5"}),
		title:         lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#E2DFEE"}),
		titleSelected: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#09090B", Dark: "#FFFFFF"}),
		titleDone:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#7C7991"}),
		sub:           lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#6C6980"}),
		ageStale:      lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#D49B54"}),
		detailBody:    lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#3F3F46", Dark: "#B9B5CE"}),
		detailKey:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#625E75"}),
		detailVal:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#27272A", Dark: "#CECAE0"}),
		selBgSeq:      selPrefix,
		warning:       lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#E8B663"}),
		footer:        lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#71717A", Dark: "#5C5870"}),
		toast:         lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#059669", Dark: "#6EE7B7"}),
		searchBox:     lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#18181B", Dark: "#E2DFEE"}).Background(lipgloss.AdaptiveColor{Light: "#F4F4F5", Dark: "#1E1C2A"}).Padding(0, 1),
		scrollTrack:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#E4E4E7", Dark: "#242232"}),
		scrollThumb:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#A1A1AA", Dark: "#56526B"}),
	}
}

type model struct {
	st             styles
	width          int
	height         int
	data            *FleetData
	hasFull         bool
	syncing         bool
	refreshQueued   bool
	lastFullAt      time.Time
	lastFingerprint string
	lastTitle       string
	selectedTab     string
	selectedKey    string
	expanded       map[string]bool
	collapsed      map[string]map[SectionKey]bool // per-tab manual fold overrides
	offset         int
	followSelected bool
	bodyTop        int
	bodyHeight     int
	totalLines     int

	spinner   spinner.Model
	search    textinput.Model
	searching bool
	query     string

	toast   string
	toastID int

	tabZones    []tabZone
	headerZones []headerZone
	cardZones   []cardZone
	linkZones   []linkZone
	navNodes    []navNode
	itemsByKey  map[string]Item
}

func headerKey(sec SectionKey) string {
	return "header:" + string(sec)
}

func newModel() model {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#52525B", Dark: "#7D7A92"})

	ti := textinput.New()
	ti.Placeholder = "搜索标题、状态、PR 或归属队…"
	ti.Prompt = "/ "
	ti.CharLimit = 80

	return model{
		st:         makeStyles(),
		syncing:    true,
		expanded:   make(map[string]bool),
		collapsed:  make(map[string]map[SectionKey]bool),
		spinner:    sp,
		search:     ti,
		itemsByKey: make(map[string]Item),
	}
}

func cmdCollectFast() tea.Cmd {
	return func() tea.Msg {
		return fastDataMsg{data: Collect(true)}
	}
}

func cmdCollectFull() tea.Cmd {
	return func() tea.Msg {
		return fullDataMsg{data: Collect(false)}
	}
}

func cmdCollectIncremental(prev *FleetData) tea.Cmd {
	// Shallow copy pointer snapshot metadata for safe read-only access in background goroutine.
	snapshot := prev
	return func() tea.Msg {
		return fullDataMsg{data: CollectIncremental(snapshot)}
	}
}

func cmdTickPoll() tea.Cmd {
	return tea.Tick(3*time.Second, func(time.Time) tea.Msg {
		return tickPollMsg{}
	})
}

func cmdClearToast(id int) tea.Cmd {
	return tea.Tick(2500*time.Millisecond, func(time.Time) tea.Msg {
		return clearToastMsg{id: id}
	})
}

func cmdOpenTarget(target, label string) tea.Cmd {
	return func() tea.Msg {
		err := exec.Command("open", target).Start()
		return openTargetMsg{label: label, err: err}
	}
}

func yankPayload(it Item, full bool) (text, label string) {
	if full {
		var b strings.Builder
		if it.Owner != "" {
			fmt.Fprintf(&b, "[%s] ", it.Owner)
		}
		if it.ID != "" {
			b.WriteString(it.ID)
		} else {
			b.WriteString(it.Title)
		}
		if it.PRNum != "" {
			fmt.Fprintf(&b, " (PR %s)", it.PRNum)
		}
		if it.ID != "" && it.Title != "" && it.Title != it.ID {
			fmt.Fprintf(&b, ": %s", it.Title)
		}
		if it.PRURL != "" {
			fmt.Fprintf(&b, " %s", it.PRURL)
		}
		return b.String(), "任务上下文"
	}
	if it.PRURL != "" {
		return it.PRURL, "PR " + it.PRNum
	}
	if it.ID != "" {
		return it.ID, it.ID
	}
	return it.Title, "任务标题"
}

func cmdCopyText(text, label string) tea.Cmd {
	return func() tea.Msg {
		cmd := exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(text)
		err := cmd.Run()
		return copyMsg{label: label, err: err}
	}
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, cmdCollectFast(), cmdCollectFull())
}

func tabList(owners []string) []string {
	if len(owners) > 1 {
		out := make([]string, 0, len(owners)+1)
		out = append(out, AllTab)
		out = append(out, owners...)
		return out
	}
	if len(owners) == 0 {
		return []string{"main"}
	}
	return owners
}

func (m *model) setToast(msg string) tea.Cmd {
	m.toastID++
	m.toast = msg
	return cmdClearToast(m.toastID)
}

func windowTitleFor(data *FleetData) string {
	if data != nil {
		if n := len(data.Groups[SecNeedYou]); n > 0 {
			return fmt.Sprintf("[%d!] FirstMate", n)
		}
	}
	return "FirstMate"
}

func (m *model) syncWindowTitle() tea.Cmd {
	desired := windowTitleFor(m.data)
	if desired == m.lastTitle {
		return nil
	}
	m.lastTitle = desired
	return tea.SetWindowTitle(desired)
}

func (m *model) applyData(d FleetData, isFull bool) tea.Cmd {
	if !isFull && m.hasFull {
		return nil
	}
	m.data = &d
	if isFull {
		m.hasFull = true
		m.syncing = false
		m.lastFullAt = d.UpdatedAt
		m.lastFingerprint = d.Fingerprint
	}
	tabs := tabList(d.Owners)
	found := false
	for _, t := range tabs {
		if t == m.selectedTab {
			found = true
			break
		}
	}
	if !found {
		m.selectedTab = tabs[0]
		m.offset = 0
	}
	m.rebuildViewIndex()
	m.ensureSelectionValid()
	return m.syncWindowTitle()
}

func (m *model) isWide() bool {
	return m.width >= 104
}

func (m *model) isCollapsed(sec SectionKey, rows []Item) bool {
	if m.query != "" {
		return len(rows) == 0
	}
	if ov, ok := m.collapsed[m.selectedTab]; ok {
		if v, exists := ov[sec]; exists {
			return v
		}
	}
	if len(rows) == 0 {
		return true
	}
	// In vertical sidebar mode, fold Landed by default so active work owns the viewport.
	if sec == SecLanded && !m.isWide() {
		return true
	}
	return false
}

func (m *model) toggleSection(sec SectionKey, rows []Item) {
	if m.collapsed[m.selectedTab] == nil {
		m.collapsed[m.selectedTab] = make(map[SectionKey]bool)
	}
	m.collapsed[m.selectedTab][sec] = !m.isCollapsed(sec, rows)
}

func matchesQuery(it Item, q string) bool {
	if q == "" {
		return true
	}
	low := strings.ToLower(q)
	for _, field := range []string{it.Title, it.Detail, it.FullDetail, it.Badge, it.Owner, it.PRNum, it.ID, it.Repo} {
		if strings.Contains(strings.ToLower(field), low) {
			return true
		}
	}
	return false
}

func (m *model) filteredView() (map[SectionKey][]Item, []string, int, int) {
	groups := make(map[SectionKey][]Item, len(SectionOrder))
	var errs []string
	totalAll := 0
	matchedAll := 0
	if m.data == nil {
		return groups, errs, 0, 0
	}
	for _, e := range m.data.Errors {
		if m.selectedTab == AllTab || e.Owner == "" || e.Owner == m.selectedTab {
			if m.selectedTab == AllTab && e.Owner != "" {
				errs = append(errs, e.Owner+" · "+e.Message)
			} else {
				errs = append(errs, e.Message)
			}
		}
	}
	for _, sec := range SectionOrder {
		var rows []Item
		for _, it := range m.data.Groups[sec] {
			if m.selectedTab != AllTab && it.Owner != m.selectedTab {
				continue
			}
			rows = append(rows, it)
		}
		if sec == SecLanded && len(rows) > 10 {
			rows = rows[:10]
		}
		totalAll += len(rows)
		var kept []Item
		for _, it := range rows {
			if matchesQuery(it, m.query) {
				kept = append(kept, it)
			}
		}
		matchedAll += len(kept)
		groups[sec] = kept
	}
	return groups, errs, matchedAll, totalAll
}

func (m *model) rebuildViewIndex() {
	groups, _, _, _ := m.filteredView()
	m.navNodes = m.navNodes[:0]
	m.itemsByKey = make(map[string]Item)
	for _, sec := range SectionOrder {
		rows := groups[sec]
		m.navNodes = append(m.navNodes, navNode{isHeader: true, sec: sec, key: headerKey(sec)})
		if m.isCollapsed(sec, rows) {
			continue
		}
		for _, it := range rows {
			m.navNodes = append(m.navNodes, navNode{isHeader: false, sec: sec, key: it.Key})
			m.itemsByKey[it.Key] = it
		}
	}
}

func (m *model) ensureSelectionValid() {
	if len(m.navNodes) == 0 {
		m.selectedKey = ""
		return
	}
	for _, n := range m.navNodes {
		if n.key == m.selectedKey {
			return
		}
	}
	// Prefer landing on the first visible item card; fallback to first header.
	for _, n := range m.navNodes {
		if !n.isHeader {
			m.selectedKey = n.key
			return
		}
	}
	m.selectedKey = m.navNodes[0].key
}

func (m *model) selectedNode() (navNode, bool) {
	for _, n := range m.navNodes {
		if n.key == m.selectedKey {
			return n, true
		}
	}
	return navNode{}, false
}

func (m *model) moveSelection(delta int) {
	if len(m.navNodes) == 0 {
		return
	}
	idx := 0
	for i, n := range m.navNodes {
		if n.key == m.selectedKey {
			idx = i
			break
		}
	}
	idx += delta
	if idx < 0 {
		idx = 0
	}
	if idx >= len(m.navNodes) {
		idx = len(m.navNodes) - 1
	}
	m.selectedKey = m.navNodes[idx].key
	m.followSelected = true
}

func (m *model) scrollSelectedIntoView() {
	if m.bodyHeight <= 0 {
		return
	}
	for _, hz := range m.headerZones {
		if hz.key == m.selectedKey {
			if hz.line < m.offset {
				m.offset = hz.line
			} else if hz.line >= m.offset+m.bodyHeight {
				m.offset = hz.line - m.bodyHeight + 1
			}
			m.clampOffset()
			return
		}
	}
	for _, z := range m.cardZones {
		if z.itemKey == m.selectedKey {
			top := z.start
			// If this is the very top card near line 0..2, keep the section header visible above it.
			if top <= 2 {
				top = 0
			}
			if top < m.offset {
				m.offset = top
			} else if z.end >= m.offset+m.bodyHeight {
				if z.end-top+1 > m.bodyHeight {
					m.offset = top
				} else {
					m.offset = z.end - m.bodyHeight + 1
				}
			}
			m.clampOffset()
			return
		}
	}
}

func (m *model) clampOffset() {
	maxOff := m.totalLines - m.bodyHeight
	if maxOff < 0 {
		maxOff = 0
	}
	if m.offset < 0 {
		m.offset = 0
	}
	if m.offset > maxOff {
		m.offset = maxOff
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		wasWide := m.isWide()
		m.width = msg.Width
		m.height = msg.Height
		if wasWide != m.isWide() {
			m.rebuildViewIndex()
			m.ensureSelectionValid()
		}
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if m.syncing {
			return m, cmd
		}
		return m, nil

	case fastDataMsg:
		return m, m.applyData(msg.data, false)

	case fullDataMsg:
		titleCmd := m.applyData(msg.data, true)
		if m.refreshQueued {
			m.refreshQueued = false
			m.syncing = true
			return m, tea.Batch(titleCmd, m.spinner.Tick, cmdCollectFull())
		}
		return m, tea.Batch(titleCmd, cmdTickPoll())

	case tickPollMsg:
		if m.syncing || m.data == nil {
			return m, cmdTickPoll()
		}
		fp := computeLocalFingerprint(firstmateHome(), m.data.LocalHomes)
		heartbeat := 60 * time.Second
		if m.data.HasRemote {
			heartbeat = 15 * time.Second
		}
		if fp != m.lastFingerprint || time.Since(m.lastFullAt) >= heartbeat {
			m.syncing = true
			return m, tea.Batch(m.spinner.Tick, cmdCollectIncremental(m.data))
		}
		return m, cmdTickPoll()

	case clearToastMsg:
		if msg.id == m.toastID {
			m.toast = ""
		}
		return m, nil

	case openTargetMsg:
		if msg.err != nil {
			return m, m.setToast("打开失败: " + msg.err.Error())
		}
		return m, m.setToast("已打开 " + msg.label + " ↗")

	case copyMsg:
		if msg.err != nil {
			return m, m.setToast("复制失败: " + msg.err.Error())
		}
		return m, m.setToast("已复制 " + msg.label)

	case tea.MouseMsg:
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			m.followSelected = false
			m.offset -= 3
			m.clampOffset()
			return m, nil
		case tea.MouseButtonWheelDown:
			m.followSelected = false
			m.offset += 3
			m.clampOffset()
			return m, nil
		case tea.MouseButtonLeft:
			if msg.Action != tea.MouseActionPress {
				return m, nil
			}
			// Tab clicks on row 1
			if msg.Y == 1 {
				for _, tz := range m.tabZones {
					if msg.X >= tz.x0 && msg.X < tz.x1 {
						if m.selectedTab != tz.target {
							m.selectedTab = tz.target
							m.offset = 0
							m.rebuildViewIndex()
							m.ensureSelectionValid()
						}
						return m, nil
					}
				}
			}
			// Body clicks
			if msg.Y >= m.bodyTop && msg.Y < m.bodyTop+m.bodyHeight {
				absLine := m.offset + (msg.Y - m.bodyTop)
				// Check PR / report link clicks first
				for _, lz := range m.linkZones {
					if absLine == lz.line && msg.X >= lz.x0 && msg.X < lz.x1 {
						return m, cmdOpenTarget(lz.target, lz.label)
					}
				}
				// Section header clicks: toggle collapse
				groups, _, _, _ := m.filteredView()
				for _, hz := range m.headerZones {
					if absLine == hz.line && msg.X >= hz.x0 && msg.X < hz.x1 {
						m.toggleSection(hz.sec, groups[hz.sec])
						m.selectedKey = hz.key
						m.rebuildViewIndex()
						m.ensureSelectionValid()
						return m, nil
					}
				}
				// Card clicks: select and toggle expand
				for _, cz := range m.cardZones {
					if absLine >= cz.start && absLine <= cz.end && msg.X >= cz.x0 && msg.X < cz.x1 {
						if m.selectedKey == cz.itemKey {
							m.expanded[cz.itemKey] = !m.expanded[cz.itemKey]
						} else {
							m.selectedKey = cz.itemKey
							m.expanded[cz.itemKey] = true
						}
						m.followSelected = true
						return m, nil
					}
				}
			}
		}
		return m, nil

	case tea.KeyMsg:
		if m.searching {
			switch msg.String() {
			case "esc":
				m.searching = false
				m.query = ""
				m.search.SetValue("")
				m.search.Blur()
				m.offset = 0
				m.rebuildViewIndex()
				m.ensureSelectionValid()
				return m, nil
			case "enter":
				m.searching = false
				m.search.Blur()
				return m, nil
			default:
				var cmd tea.Cmd
				m.search, cmd = m.search.Update(msg)
				newQ := strings.TrimSpace(m.search.Value())
				if newQ != m.query {
					m.query = newQ
					m.offset = 0
					m.rebuildViewIndex()
					m.ensureSelectionValid()
				}
				return m, cmd
			}
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "esc":
			if m.selectedKey != "" && m.expanded[m.selectedKey] {
				delete(m.expanded, m.selectedKey)
				return m, nil
			}
			if m.query != "" {
				m.query = ""
				m.search.SetValue("")
				m.offset = 0
				m.rebuildViewIndex()
				m.ensureSelectionValid()
				return m, nil
			}
			return m, tea.Quit
		case "/":
			m.searching = true
			m.search.Focus()
			return m, textinput.Blink
		case "r":
			if !m.syncing {
				m.syncing = true
				return m, tea.Batch(m.spinner.Tick, cmdCollectFull(), m.setToast("正在刷新…"))
			}
			m.refreshQueued = true
			return m, m.setToast("将在当前同步完成后刷新…")
		case "j", "down":
			m.moveSelection(1)
			return m, nil
		case "k", "up":
			m.moveSelection(-1)
			return m, nil
		case "pgdown", "ctrl+d":
			m.followSelected = false
			step := m.bodyHeight / 2
			if step < 3 {
				step = 3
			}
			m.offset += step
			m.clampOffset()
			return m, nil
		case "pgup", "ctrl+u":
			m.followSelected = false
			step := m.bodyHeight / 2
			if step < 3 {
				step = 3
			}
			m.offset -= step
			m.clampOffset()
			return m, nil
		case "g":
			m.followSelected = false
			m.offset = 0
			if len(m.navNodes) > 0 {
				m.selectedKey = m.navNodes[0].key
			}
			return m, nil
		case "G":
			m.followSelected = false
			if len(m.navNodes) > 0 {
				m.selectedKey = m.navNodes[len(m.navNodes)-1].key
			}
			m.offset = m.totalLines
			m.clampOffset()
			return m, nil
		case "enter", " ":
			if node, ok := m.selectedNode(); ok {
				if node.isHeader {
					groups, _, _, _ := m.filteredView()
					m.toggleSection(node.sec, groups[node.sec])
					m.rebuildViewIndex()
					m.ensureSelectionValid()
					m.followSelected = true
				} else {
					m.expanded[node.key] = !m.expanded[node.key]
					m.followSelected = true
				}
			}
			return m, nil
		case "c", "z":
			// Fold/unfold the current section from either a header or any card inside it.
			if node, ok := m.selectedNode(); ok {
				groups, _, _, _ := m.filteredView()
				m.toggleSection(node.sec, groups[node.sec])
				m.selectedKey = headerKey(node.sec)
				m.rebuildViewIndex()
				m.ensureSelectionValid()
				m.followSelected = true
			}
			return m, nil
		case "o":
			if it, ok := m.itemsByKey[m.selectedKey]; ok {
				if it.PRURL != "" {
					return m, cmdOpenTarget(it.PRURL, "PR "+it.PRNum)
				}
				if it.ReportAbsPath != "" {
					if _, err := os.Stat(it.ReportAbsPath); err == nil {
						return m, cmdOpenTarget(it.ReportAbsPath, "报告")
					}
				}
			}
			return m, m.setToast("当前任务无 PR 或报告")
		case "y":
			if it, ok := m.itemsByKey[m.selectedKey]; ok {
				txt, label := yankPayload(it, false)
				return m, cmdCopyText(txt, label)
			}
			return m, nil
		case "Y":
			if it, ok := m.itemsByKey[m.selectedKey]; ok {
				txt, label := yankPayload(it, true)
				return m, cmdCopyText(txt, label)
			}
			return m, nil
		case "h", "left", "shift+tab":
			if m.data != nil {
				tabs := tabList(m.data.Owners)
				for i, t := range tabs {
					if t == m.selectedTab {
						m.selectedTab = tabs[(i-1+len(tabs))%len(tabs)]
						m.offset = 0
						m.rebuildViewIndex()
						m.ensureSelectionValid()
						break
					}
				}
			}
			return m, nil
		case "l", "right", "tab":
			if m.data != nil {
				tabs := tabList(m.data.Owners)
				for i, t := range tabs {
					if t == m.selectedTab {
						m.selectedTab = tabs[(i+1)%len(tabs)]
						m.offset = 0
						m.rebuildViewIndex()
						m.ensureSelectionValid()
						break
					}
				}
			}
			return m, nil
		case "1", "2", "3", "4":
			idx := int(msg.String()[0] - '1')
			if idx >= 0 && idx < len(SectionOrder) {
				sec := SectionOrder[idx]
				groups, _, _, _ := m.filteredView()
				m.toggleSection(sec, groups[sec])
				m.selectedKey = headerKey(sec)
				m.rebuildViewIndex()
				m.ensureSelectionValid()
				m.followSelected = true
			}
			return m, nil
		}
	}

	return m, tea.Batch(cmds...)
}

var proseTokRe = regexp.MustCompile(`[（【「『《(]*(?:PR #?[0-9]+|[A-Za-z0-9_]+(?:[./-][A-Za-z0-9_]+)*|.)(?:[，。；：、！？）】」』》)]+)?`)

func wrapProse(text string, width int) []string {
	if width <= 0 || text == "" {
		return nil
	}
	tokens := proseTokRe.FindAllString(text, -1)
	var lines []string
	var cur strings.Builder
	used := 0
	for _, tok := range tokens {
		w := runewidth.StringWidth(tok)
		if used > 0 && used+w > width {
			lines = append(lines, strings.TrimRight(cur.String(), " "))
			cur.Reset()
			used = 0
		}
		if used == 0 {
			tok = strings.TrimLeft(tok, " ")
			w = runewidth.StringWidth(tok)
		}
		if w > width {
			for _, r := range tok {
				rw := runewidth.RuneWidth(r)
				if used+rw > width && used > 0 {
					lines = append(lines, cur.String())
					cur.Reset()
					used = 0
				}
				cur.WriteRune(r)
				used += rw
			}
			continue
		}
		cur.WriteString(tok)
		used += w
	}
	if cur.Len() > 0 {
		lines = append(lines, strings.TrimRight(cur.String(), " "))
	}
	return lines
}

func truncateWidth(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if runewidth.StringWidth(text) <= width {
		return text
	}
	if width == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	limit := width - 1
	for _, r := range text {
		rw := runewidth.RuneWidth(r)
		if used+rw > limit {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	return strings.TrimRight(b.String(), " ") + "…"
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

func (m *model) renderBadge(it Item) string {
	label := it.Badge
	var style lipgloss.Style
	switch it.BadgeKind {
	case BadgeActive:
		style = m.st.badgeActive
	case BadgeWait:
		style = m.st.badgeWait
	case BadgeAlert:
		style = m.st.badgeAlert
	case BadgeLoading:
		label = m.spinner.View() + " " + label
		style = m.st.badgeLoading
	default:
		style = m.st.badgeMuted
	}
	return style.Render(label)
}

func (m *model) sectionStyle(sec SectionKey, empty bool) lipgloss.Style {
	if empty {
		return m.st.secEmpty
	}
	switch sec {
	case SecNeedYou:
		return m.st.secNeedYou
	case SecUnderway:
		return m.st.secUnderway
	case SecCharted:
		return m.st.secCharted
	default:
		return m.st.secLanded
	}
}

func padRight(s string, targetWidth int) string {
	w := lipgloss.Width(s)
	if w >= targetWidth {
		return s
	}
	return s + strings.Repeat(" ", targetWidth-w)
}

func (m *model) paintRow(marker, content string, colW int, selected bool) string {
	if !selected {
		return marker + content
	}
	padded := padRight(content, colW-lipgloss.Width(marker))
	if m.st.selBgSeq != "" {
		padded = m.st.selBgSeq + strings.ReplaceAll(padded, "\x1b[0m", "\x1b[0m"+m.st.selBgSeq) + "\x1b[0m"
	}
	return marker + padded
}

func dominantActiveOwner(groups map[SectionKey][]Item) string {
	counts := make(map[string]int)
	total := 0
	for _, sec := range []SectionKey{SecNeedYou, SecUnderway, SecCharted} {
		for _, it := range groups[sec] {
			if it.Owner != "" {
				counts[it.Owner]++
				total++
			}
		}
	}
	if total < 3 {
		return ""
	}
	for owner, n := range counts {
		if n*2 > total {
			return owner
		}
	}
	return ""
}

func (m *model) renderSectionLines(sec SectionKey, rows []Item, colX, colW int, startLine int, showOwner bool, dominantOwner string) ([]string, []headerZone, []cardZone, []linkZone) {
	var lines []string
	var hZones []headerZone
	var cZones []cardZone
	var lZones []linkZone

	collapsed := m.isCollapsed(sec, rows)
	arrow := "▾"
	if collapsed {
		arrow = "▸"
	}
	hk := headerKey(sec)
	hSelected := m.selectedKey == hk
	hStyle := m.sectionStyle(sec, len(rows) == 0)
	if hSelected {
		hStyle = m.st.titleSelected
	}

	leftText := fmt.Sprintf("%s %s", arrow, strings.ToUpper(SectionLabels[sec]))
	countStr := fmt.Sprintf("%d", len(rows))
	cStyle := m.st.secCount
	if sec == SecNeedYou && len(rows) > 0 {
		cStyle = m.st.secCountHot
	}
	leftRendered := hStyle.Render(leftText)
	countRendered := cStyle.Render(countStr)
	hInner := colW - 2
	hGap := maxInt(1, hInner-lipgloss.Width(leftRendered)-lipgloss.Width(countRendered))
	hMarker := "  "
	if hSelected {
		hMarker = m.st.cursorBar.Render("▎") + " "
	}
	hZones = append(hZones, headerZone{sec: sec, key: hk, line: startLine + len(lines), x0: colX, x1: colX + colW})
	lines = append(lines, m.paintRow(hMarker, leftRendered+strings.Repeat(" ", hGap)+countRendered, colW, hSelected))
	if collapsed {
		return lines, hZones, cZones, lZones
	}

	if len(rows) == 0 {
		lines = append(lines, "  "+m.st.dim.Render("Nothing here"))
		return lines, hZones, cZones, lZones
	}

	lines = append(lines, "")

	for idx, it := range rows {
		if idx > 0 && sec != SecLanded {
			lines = append(lines, "")
		}
		cardStart := startLine + len(lines)
		selected := it.Key == m.selectedKey
		expanded := m.expanded[it.Key]

		marker := "  "
		if selected {
			if it.Actionable || sec == SecNeedYou {
				marker = m.st.cursorHot.Render("▎") + " "
			} else {
				marker = m.st.cursorBar.Render("▎") + " "
			}
		}

		emitRow := func(content string) {
			lines = append(lines, m.paintRow(marker, content, colW, selected))
		}

		innerW := colW - 2
		if innerW < 14 {
			innerW = 14
		}

		if sec == SecLanded {
			// Crisp 1-line landed rows: ✓ Title ... #2851
			prW := 0
			prStr := ""
			if it.PRNum != "" {
				prW = runewidth.StringWidth(it.PRNum)
				ps := m.st.prQuiet
				if selected {
					ps = m.st.prActive
				}
				prStr = ps.Render(it.PRNum)
			}
			titleW := innerW - 2
			if prW > 0 {
				titleW -= prW + 2
			}
			if titleW < 8 {
				titleW = 8
			}
			tStyle := m.st.titleDone
			if selected {
				tStyle = m.st.titleSelected
			}
			if expanded {
				tLines := wrapProse(it.Title, innerW-2)
				for i, tl := range tLines {
					if i == 0 {
						emitRow(m.st.dim.Render("✓ ") + tStyle.Render(tl))
					} else {
						emitRow("  " + tStyle.Render(tl))
					}
				}
			} else {
				tDisp := truncateWidth(it.Title, titleW)
				leftPart := m.st.dim.Render("✓ ") + tStyle.Render(tDisp)
				if prW > 0 {
					gap := maxInt(2, innerW-lipgloss.Width(leftPart)-prW)
					prX := colX + 2 + lipgloss.Width(leftPart) + gap
					if it.PRURL != "" {
						lZones = append(lZones, linkZone{
							target: it.PRURL, label: "PR " + it.PRNum,
							line: startLine + len(lines), x0: prX, x1: prX + prW,
						})
					}
					emitRow(leftPart + strings.Repeat(" ", gap) + prStr)
				} else {
					emitRow(leftPart)
				}
			}

			if expanded {
				m.renderDetailDrawer(emitRow, it, 2, innerW-2, colX+2, startLine, &lines, &lZones)
			}
		} else {
			// Swiss-grid 2-line card:
			// Line 1: [8-cell tinted badge]  Title ...  #2864
			// Line 2:                         subtitle / progress
			const textIndent = badgeColWidth + 2 // 10 cells -> exact vertical alignment!
			textW := innerW - textIndent
			if textW < 10 {
				textW = 10
			}

			badgeStr := m.renderBadge(it)
			prW := 0
			prStr := ""
			if it.PRNum != "" {
				prW = runewidth.StringWidth(it.PRNum)
				ps := m.st.prQuiet
				if selected {
					ps = m.st.prActive
				}
				prStr = ps.Render(it.PRNum)
			}
			tStyle := m.st.title
			if selected {
				tStyle = m.st.titleSelected
			}

			if expanded {
				tLines := wrapProse(it.Title, textW)
				for i, tl := range tLines {
					if i == 0 {
						emitRow(badgeStr + "  " + tStyle.Render(tl))
					} else {
						emitRow(strings.Repeat(" ", textIndent) + tStyle.Render(tl))
					}
				}
			} else {
				availTitleW := textW
				if prW > 0 {
					availTitleW -= prW + 2
				}
				if availTitleW < 8 {
					availTitleW = 8
				}
				tDisp := truncateWidth(it.Title, availTitleW)
				leftPart := badgeStr + "  " + tStyle.Render(tDisp)
				if prW > 0 {
					gap := maxInt(2, innerW-lipgloss.Width(leftPart)-prW)
					prX := colX + 2 + lipgloss.Width(leftPart) + gap
					if it.PRURL != "" {
						lZones = append(lZones, linkZone{
							target: it.PRURL, label: "PR " + it.PRNum,
							line: startLine + len(lines), x0: prX, x1: prX + prW,
						})
					}
					emitRow(leftPart + strings.Repeat(" ", gap) + prStr)
				} else {
					emitRow(leftPart)
				}
			}

			// Line 2: aligned subtitle + right-aligned staleness age (warm amber when >=1h)
			if !expanded {
				subText := it.Detail
				if showOwner && it.Owner != "" && it.Owner != dominantOwner {
					if subText != "" {
						subText = it.Owner + " · " + subText
					} else {
						subText = it.Owner
					}
				} else if subText == "" && showOwner {
					subText = it.Owner
				}
				ageStr, stale := "", false
				if sec == SecUnderway || sec == SecNeedYou {
					ageStr, stale = formatAge(it.LastActivityAt, time.Now())
				}
				ageW := runewidth.StringWidth(ageStr)
				if subText != "" || ageW > 0 {
					indentPad := strings.Repeat(" ", textIndent)
					if ageW > 0 {
						ageStyle := m.st.dim
						if stale && sec == SecUnderway {
							ageStyle = m.st.ageStale
						}
						subAvail := textW - ageW - 2
						if subAvail < 6 {
							emitRow(indentPad + m.st.sub.Render(truncateWidth(subText, textW)))
						} else {
							leftSub := m.st.sub.Render(truncateWidth(subText, subAvail))
							gap := maxInt(2, textW-lipgloss.Width(leftSub)-ageW)
							emitRow(indentPad + leftSub + strings.Repeat(" ", gap) + ageStyle.Render(ageStr))
						}
					} else {
						emitRow(indentPad + m.st.sub.Render(truncateWidth(subText, textW)))
					}
				}
			} else {
				m.renderDetailDrawer(emitRow, it, textIndent, textW, colX+2, startLine, &lines, &lZones)
			}
		}

		cardEnd := startLine + len(lines) - 1
		cZones = append(cZones, cardZone{
			itemKey: it.Key,
			sec:     sec,
			start:   cardStart,
			end:     cardEnd,
			x0:      colX,
			x1:      colX + colW,
		})
	}

	return lines, hZones, cZones, lZones
}

func (m *model) renderDetailDrawer(emitRow func(string), it Item, indent, width, contentX, startLine int, lines *[]string, lZones *[]linkZone) {
	padStr := strings.Repeat(" ", indent)
	body := it.FullDetail
	if body == "" {
		body = it.Detail
	}
	if body != "" {
		for _, para := range strings.Split(body, "\n") {
			para = strings.TrimSpace(para)
			if para == "" {
				continue
			}
			for _, dl := range wrapProse(para, width) {
				emitRow(padStr + m.st.detailBody.Render(dl))
			}
		}
		emitRow(padStr)
	}

	emitMeta := func(k, v string) {
		if v == "" {
			return
		}
		prefix := k + "  "
		pw := runewidth.StringWidth(prefix)
		wrapped := wrapProse(v, maxInt(8, width-pw))
		for i, wl := range wrapped {
			if i == 0 {
				emitRow(padStr + m.st.detailKey.Render(prefix) + m.st.detailVal.Render(wl))
			} else {
				emitRow(padStr + strings.Repeat(" ", pw) + m.st.detailVal.Render(wl))
			}
		}
	}

	var metaParts []string
	if it.Owner != "" {
		metaParts = append(metaParts, it.Owner)
	}
	if it.ID != "" {
		metaParts = append(metaParts, it.ID)
	}
	if it.Kind != "" {
		metaParts = append(metaParts, it.Kind)
	}
	if it.Repo != "" {
		metaParts = append(metaParts, it.Repo)
	}
	emitMeta("任务", strings.Join(metaParts, " · "))

	if it.RawState != "" {
		stTxt := it.RawState
		if it.StateSource != "" {
			stTxt += " (" + it.StateSource + ")"
		}
		if age, _ := formatAge(it.LastActivityAt, time.Now()); age != "" {
			stTxt += " · " + age + " 前"
		}
		emitMeta("状态", stTxt)
	}
	if len(it.BlockedBy) > 0 {
		emitMeta("阻塞", strings.Join(it.BlockedBy, ", "))
	}
	if it.Date != "" && it.Section == SecLanded {
		emitMeta("完成", it.Date)
	}
	if it.PRURL != "" {
		prefix := "PR   "
		pw := runewidth.StringWidth(prefix)
		urlDisp := truncateWidth(strings.TrimPrefix(it.PRURL, "https://"), maxInt(8, width-pw))
		*lZones = append(*lZones, linkZone{
			target: it.PRURL, label: "PR " + it.PRNum,
			line: startLine + len(*lines), x0: contentX + indent + pw, x1: contentX + indent + pw + runewidth.StringWidth(urlDisp),
		})
		emitRow(padStr + m.st.detailKey.Render(prefix) + m.st.prActive.Render(urlDisp))
	}
	if it.WorktreePath != "" {
		emitMeta("路径", shortenPath(it.WorktreePath))
	}
	if it.ReportPath != "" {
		prefix := "报告  "
		pw := runewidth.StringWidth(prefix)
		repDisp := truncateWidth(shortenPath(it.ReportPath), maxInt(8, width-pw))
		if it.ReportAbsPath != "" {
			*lZones = append(*lZones, linkZone{
				target: it.ReportAbsPath, label: "报告",
				line: startLine + len(*lines), x0: contentX + indent + pw, x1: contentX + indent + pw + runewidth.StringWidth(repDisp),
			})
			emitRow(padStr + m.st.detailKey.Render(prefix) + m.st.prActive.Render(repDisp))
		} else {
			emitMeta("报告", shortenPath(it.ReportPath))
		}
	}

	if len(it.Timeline) > 0 {
		emitRow(padStr)
		emitRow(padStr + m.st.detailKey.Render("动态"))
		now := time.Now()
		for _, ev := range it.Timeline {
			age, _ := formatAge(ev.At, now)
			if age == "" && !ev.At.IsZero() {
				age = "刚刚"
			}
			var headParts []string
			if age != "" {
				headParts = append(headParts, age)
			}
			if ev.Verb != "" {
				headParts = append(headParts, ev.Verb)
			}
			prefix := strings.Join(headParts, " ")
			if prefix != "" {
				prefix += " · "
			}
			avail := maxInt(8, width-runewidth.StringWidth(prefix))
			bodyDisp := truncateWidth(ev.Body, avail)
			emitRow(padStr + m.st.dim.Render(prefix) + m.st.sub.Render(bodyDisp))
		}
	}

	var hints []string
	if it.PRURL != "" {
		hints = append(hints, "o 打开 PR")
	} else if it.ReportAbsPath != "" {
		hints = append(hints, "o 打开报告")
	}
	hints = append(hints, "y 复制", "Enter 收起")
	emitRow(padStr + m.st.dim.Render(truncateWidth(strings.Join(hints, " · "), width)))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (m *model) buildLayout() viewLayout {
	var lay viewLayout
	if m.width <= 0 || m.height <= 0 {
		return lay
	}
	margin := 2
	if m.width < 36 {
		margin = 1
	}
	space := maxInt(10, m.width-margin*2)
	pad := strings.Repeat(" ", margin)

	// Row 0: Minimal brand + right timestamp or sync spinner
	brand := m.st.brand.Render("FirstMate")
	right := ""
	if m.syncing {
		if m.data == nil {
			right = m.st.muted.Render(m.spinner.View() + " 加载中")
		} else {
			right = m.st.muted.Render(m.spinner.View() + " 同步中")
		}
	} else if m.data != nil {
		right = m.st.dim.Render(m.data.UpdatedAt.Format("15:04"))
	}
	gapW := space - lipgloss.Width(brand) - lipgloss.Width(right)
	if gapW < 1 {
		lay.topLines = append(lay.topLines, pad+brand)
	} else {
		lay.topLines = append(lay.topLines, pad+brand+strings.Repeat(" ", gapW)+right)
	}

	if m.data == nil {
		lay.topLines = append(lay.topLines, pad+m.st.muted.Render(m.spinner.View()+" Loading fleet…"))
		return lay
	}

	// Row 1: Calm minimal tabs
	tabs := tabList(m.data.Owners)
	var tabRow strings.Builder
	curX := margin
	for i, t := range tabs {
		label := t
		if t == AllTab {
			label = "All"
		}
		var rendered string
		if t == m.selectedTab {
			rendered = m.st.tabActive.Render(label)
		} else {
			rendered = m.st.tabInactive.Render(label)
		}
		w := lipgloss.Width(rendered)
		if curX+w > m.width-margin && i > 0 {
			break
		}
		lay.tabZones = append(lay.tabZones, tabZone{target: t, x0: curX, x1: curX + w})
		tabRow.WriteString(rendered)
		curX += w
		if i < len(tabs)-1 && curX+1 < m.width-margin {
			tabRow.WriteString(" ")
			curX++
		}
	}
	lay.topLines = append(lay.topLines, pad+tabRow.String())

	groups, errs, matchedCount, totalCount := m.filteredView()

	// Optional search bar
	if m.searching || m.query != "" {
		var sLine string
		if m.searching {
			m.search.Width = maxInt(10, space-14)
			sLine = m.search.View()
		} else {
			sLine = "/ " + m.query
		}
		cnt := fmt.Sprintf(" %d/%d", matchedCount, totalCount)
		sGap := maxInt(1, space-lipgloss.Width(sLine)-lipgloss.Width(cnt)-2)
		box := m.st.searchBox.Width(space).Render(sLine + strings.Repeat(" ", sGap) + m.st.muted.Render(cnt))
		lay.topLines = append(lay.topLines, pad+box)
	}

	// Single hairline separating pinned header from scrolling content
	if m.height >= 10 {
		lay.topLines = append(lay.topLines, pad+m.st.rule.Render(strings.Repeat("─", space)))
	}

	if len(errs) > 0 {
		for _, el := range wrapProse("⚠ "+strings.Join(errs, " · "), space) {
			lay.topLines = append(lay.topLines, pad+m.st.warning.Render(el))
		}
	}

	lay.bodyTop = len(lay.topLines)
	footerH := 1
	lay.bodyHeight = maxInt(1, m.height-lay.bodyTop-footerH)

	showOwner := m.selectedTab == AllTab
	domOwner := ""
	if showOwner {
		domOwner = dominantActiveOwner(groups)
	}
	wide := m.isWide()

	if wide {
		colGap := 4
		avail := space - 2
		leftW := (avail - colGap) / 2
		rightW := avail - colGap - leftW
		leftX := margin
		rightX := margin + leftW + colGap

		var leftCol, rightCol []string
		for i, sec := range []SectionKey{SecNeedYou, SecUnderway} {
			if i > 0 {
				leftCol = append(leftCol, "")
			}
			l, hz, cz, lz := m.renderSectionLines(sec, groups[sec], leftX, leftW, len(leftCol), showOwner, domOwner)
			leftCol = append(leftCol, l...)
			lay.headerZones = append(lay.headerZones, hz...)
			lay.cardZones = append(lay.cardZones, cz...)
			lay.linkZones = append(lay.linkZones, lz...)
		}
		for i, sec := range []SectionKey{SecCharted, SecLanded} {
			if i > 0 {
				rightCol = append(rightCol, "")
			}
			l, hz, cz, lz := m.renderSectionLines(sec, groups[sec], rightX, rightW, len(rightCol), showOwner, domOwner)
			rightCol = append(rightCol, l...)
			lay.headerZones = append(lay.headerZones, hz...)
			lay.cardZones = append(lay.cardZones, cz...)
			lay.linkZones = append(lay.linkZones, lz...)
		}
		total := maxInt(len(leftCol), len(rightCol))
		sep := strings.Repeat(" ", colGap)
		for i := 0; i < total; i++ {
			ls, rs := "", ""
			if i < len(leftCol) {
				ls = leftCol[i]
			}
			if i < len(rightCol) {
				rs = rightCol[i]
			}
			lay.bodyLines = append(lay.bodyLines, padRight(ls, leftW)+sep+padRight(rs, rightW))
		}
	} else {
		colW := space - 2
		if colW < 18 {
			colW = space
		}
		for i, sec := range SectionOrder {
			if i > 0 {
				prevSec := SectionOrder[i-1]
				if !m.isCollapsed(prevSec, groups[prevSec]) {
					lay.bodyLines = append(lay.bodyLines, "")
				}
			}
			l, hz, cz, lz := m.renderSectionLines(sec, groups[sec], margin, colW, len(lay.bodyLines), showOwner, domOwner)
			lay.bodyLines = append(lay.bodyLines, l...)
			lay.headerZones = append(lay.headerZones, hz...)
			lay.cardZones = append(lay.cardZones, cz...)
			lay.linkZones = append(lay.linkZones, lz...)
		}
	}

	if matchedCount == 0 && len(errs) == 0 {
		msg := "No tasks yet"
		if m.query != "" {
			msg = fmt.Sprintf("未找到匹配「%s」的任务（按 Esc 清除）", m.query)
		}
		lay.bodyLines = []string{"", m.st.muted.Render(truncateWidth(msg, space))}
		lay.emptyState = true
	}

	lay.totalLines = len(lay.bodyLines)
	return lay
}

func (m *model) View() string {
	lay := m.buildLayout()
	if len(lay.topLines) == 0 {
		return ""
	}
	if m.data == nil {
		return strings.Join(lay.topLines, "\n")
	}

	m.tabZones = lay.tabZones
	m.headerZones = lay.headerZones
	m.cardZones = lay.cardZones
	m.linkZones = lay.linkZones
	m.bodyTop = lay.bodyTop
	m.bodyHeight = lay.bodyHeight
	m.totalLines = lay.totalLines

	if lay.emptyState {
		m.offset = 0
	} else {
		if m.followSelected {
			m.scrollSelectedIntoView()
			m.followSelected = false
		}
		m.clampOffset()
	}

	margin := 2
	if m.width < 36 {
		margin = 1
	}
	space := maxInt(10, m.width-margin*2)
	pad := strings.Repeat(" ", margin)

	scrollable := lay.totalLines > lay.bodyHeight
	thumbStart, thumbSize := 0, lay.bodyHeight
	if scrollable {
		thumbSize = maxInt(1, (lay.bodyHeight*lay.bodyHeight)/lay.totalLines)
		maxOff := lay.totalLines - lay.bodyHeight
		if maxOff > 0 {
			thumbStart = (m.offset * (lay.bodyHeight - thumbSize)) / maxOff
		}
	}

	var out []string
	out = append(out, lay.topLines...)
	contentW := space
	if scrollable && space >= 20 {
		contentW = space - 2
	}
	for r := 0; r < lay.bodyHeight; r++ {
		idx := m.offset + r
		line := ""
		if idx < len(lay.bodyLines) {
			line = lay.bodyLines[idx]
		}
		if scrollable && space >= 20 {
			bar := m.st.scrollTrack.Render("│")
			if r >= thumbStart && r < thumbStart+thumbSize {
				bar = m.st.scrollThumb.Render("┃")
			}
			out = append(out, pad+padRight(line, contentW)+" "+bar)
		} else {
			out = append(out, pad+line)
		}
	}

	// Quiet minimal footer
	var leftFoot string
	if m.toast != "" {
		leftFoot = m.st.toast.Render(truncateWidth(m.toast, space-8))
	} else if m.searching {
		leftFoot = m.st.footer.Render(truncateWidth("⏎ 确认 · Esc 清除", space))
	} else {
		hint := "⏎ 详情 · c 折叠 · y 复制 · o 打开 · / 搜"
		if space < 44 {
			hint = "⏎ 详情 · c 折 · y 复 · o 开 · / 搜"
		}
		if space < 32 {
			hint = "⏎ 详情 · c 折 · y 复"
		}
		leftFoot = m.st.footer.Render(truncateWidth(hint, space-8))
	}
	rightFoot := ""
	if scrollable {
		end := m.offset + lay.bodyHeight
		if end > lay.totalLines {
			end = lay.totalLines
		}
		rightFoot = m.st.footer.Render(fmt.Sprintf("%d–%d/%d", m.offset+1, end, lay.totalLines))
	}
	fgap := space - lipgloss.Width(leftFoot) - lipgloss.Width(rightFoot)
	if fgap < 1 {
		out = append(out, pad+leftFoot)
	} else {
		out = append(out, pad+leftFoot+strings.Repeat(" ", fgap)+rightFoot)
	}

	return strings.Join(out, "\n")
}
