package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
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

const badgeColWidth = 8

type listNavNode struct {
	isHeader bool
	sec      SectionKey
	key      string
	node     *TopoNode
}

type listTabZone struct {
	target string
	x0, x1 int
}

type listHeaderZone struct {
	sec    SectionKey
	key    string
	line   int
	x0, x1 int
}

type listCardZone struct {
	itemKey string
	sec     SectionKey
	start   int
	end     int
	x0, x1  int
}

type listLinkZone struct {
	target string
	label  string
	line   int
	x0, x1 int
}

type listState struct {
	selectedTab string
	selectedKey string
	expanded    map[string]bool
	collapsed   map[string]map[SectionKey]bool
	offset      int
	follow      bool
	totalLines  int

	tabZones    []listTabZone
	headerZones []listHeaderZone
	cardZones   []listCardZone
	linkZones   []listLinkZone
	navNodes    []listNavNode
	itemsByKey  map[string]*TopoNode
}

func newListState() listState {
	return listState{
		selectedTab: AllTab,
		expanded:    make(map[string]bool),
		collapsed:   make(map[string]map[SectionKey]bool),
		follow:      true,
		itemsByKey:  make(map[string]*TopoNode),
	}
}

func listHeaderKey(sec SectionKey) string {
	return "header:" + string(sec)
}

func (m *model) listTabs() []string {
	if m.topo == nil || len(m.topo.Owners) <= 1 {
		return []string{AllTab}
	}
	tabs := make([]string, 0, len(m.topo.Owners)+1)
	tabs = append(tabs, AllTab)
	tabs = append(tabs, m.topo.Owners...)
	return tabs
}

func (m *model) listGroups() map[SectionKey][]*TopoNode {
	groups := make(map[SectionKey][]*TopoNode, len(SectionOrder))
	if m.topo == nil {
		return groups
	}
	wantOwner := m.list.selectedTab
	matchOwner := func(owner string) bool {
		return wantOwner == AllTab || wantOwner == "" || owner == wantOwner
	}

	seenNeed := make(map[string]bool)
	needIDs := make(map[string]bool)
	needPRs := make(map[string]bool)
	for _, it := range m.topo.NeedYouItems {
		if !matchOwner(it.Owner) {
			continue
		}
		if !seenNeed[it.Key] {
			groups[SecNeedYou] = append(groups[SecNeedYou], it)
			seenNeed[it.Key] = true
			if it.ID != "" {
				needIDs[it.Owner+":"+it.ID] = true
			}
			if it.PRNum != "" {
				needPRs[it.Owner+":"+it.PRNum] = true
			}
		}
	}

	addWorker := func(w *TopoNode) {
		if !matchOwner(w.Owner) {
			return
		}
		if w.IsContrib || w.Actionable {
			return
		}
		if w.ID != "" && needIDs[w.Owner+":"+w.ID] {
			return
		}
		if w.PRNum != "" && needPRs[w.Owner+":"+w.PRNum] {
			return
		}
		groups[SecUnderway] = append(groups[SecUnderway], w)
	}

	for _, w := range m.topo.DirectWorkers {
		addWorker(w)
	}
	for _, q := range m.topo.DirectQueued {
		if matchOwner(q.Owner) {
			groups[SecCharted] = append(groups[SecCharted], q)
		}
	}
	for _, l := range m.topo.DirectLanded {
		if matchOwner(l.Owner) {
			groups[SecLanded] = append(groups[SecLanded], l)
		}
	}
	for _, grp := range m.topo.SecondMates {
		for _, w := range grp.Workers {
			addWorker(w)
		}
		for _, q := range grp.Queued {
			if matchOwner(q.Owner) {
				groups[SecCharted] = append(groups[SecCharted], q)
			}
		}
		for _, l := range grp.Landed {
			if matchOwner(l.Owner) {
				groups[SecLanded] = append(groups[SecLanded], l)
			}
		}
	}

	sort.SliceStable(groups[SecLanded], func(i, j int) bool {
		a, b := groups[SecLanded][i], groups[SecLanded][j]
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		if !a.LastActivityAt.Equal(b.LastActivityAt) {
			return a.LastActivityAt.After(b.LastActivityAt)
		}
		return false
	})
	return groups
}

func (m *model) listIsCollapsed(sec SectionKey, rows []*TopoNode) bool {
	if ov, ok := m.list.collapsed[m.list.selectedTab]; ok {
		if v, exists := ov[sec]; exists {
			return v
		}
	}
	if len(rows) == 0 {
		return true
	}
	if sec == SecLanded {
		return true
	}
	return false
}

func (m *model) listToggleSection(sec SectionKey, rows []*TopoNode) {
	if m.list.collapsed[m.list.selectedTab] == nil {
		m.list.collapsed[m.list.selectedTab] = make(map[SectionKey]bool)
	}
	m.list.collapsed[m.list.selectedTab][sec] = !m.listIsCollapsed(sec, rows)
}

func (m *model) rebuildListIndex() {
	groups := m.listGroups()
	m.list.navNodes = nil
	m.list.itemsByKey = make(map[string]*TopoNode)
	for _, sec := range SectionOrder {
		rows := groups[sec]
		m.list.navNodes = append(m.list.navNodes, listNavNode{
			isHeader: true,
			sec:      sec,
			key:      listHeaderKey(sec),
		})
		if m.listIsCollapsed(sec, rows) {
			continue
		}
		for _, it := range rows {
			cardKey := string(sec) + ":" + it.Key
			m.list.navNodes = append(m.list.navNodes, listNavNode{
				isHeader: false,
				sec:      sec,
				key:      cardKey,
				node:     it,
			})
			m.list.itemsByKey[cardKey] = it
		}
	}

	// Ensure selectedTab valid.
	tabs := m.listTabs()
	foundTab := false
	for _, t := range tabs {
		if t == m.list.selectedTab {
			foundTab = true
			break
		}
	}
	if !foundTab {
		m.list.selectedTab = tabs[0]
		m.list.offset = 0
	}

	// Ensure selectedKey valid.
	if len(m.list.navNodes) == 0 {
		m.list.selectedKey = ""
		return
	}
	for _, n := range m.list.navNodes {
		if n.key == m.list.selectedKey {
			return
		}
	}
	for _, n := range m.list.navNodes {
		if !n.isHeader {
			m.list.selectedKey = n.key
			return
		}
	}
	m.list.selectedKey = m.list.navNodes[0].key
}

func (m *model) listMove(delta int) {
	if len(m.list.navNodes) == 0 {
		return
	}
	idx := 0
	for i, n := range m.list.navNodes {
		if n.key == m.list.selectedKey {
			idx = i
			break
		}
	}
	idx += delta
	if idx < 0 {
		idx = 0
	}
	if idx >= len(m.list.navNodes) {
		idx = len(m.list.navNodes) - 1
	}
	m.list.selectedKey = m.list.navNodes[idx].key
	m.list.follow = true
}

func (m *model) listSwitchTab(delta int) {
	tabs := m.listTabs()
	if len(tabs) <= 1 {
		return
	}
	idx := 0
	for i, t := range tabs {
		if t == m.list.selectedTab {
			idx = i
			break
		}
	}
	idx = (idx + delta + len(tabs)) % len(tabs)
	m.list.selectedTab = tabs[idx]
	m.list.offset = 0
	m.list.follow = true
	m.rebuildListIndex()
}

func (m *model) listSelectedNode() (listNavNode, bool) {
	for _, n := range m.list.navNodes {
		if n.key == m.list.selectedKey {
			return n, true
		}
	}
	return listNavNode{}, false
}

func (m *model) listSectionStyle(sec SectionKey, empty bool) lipgloss.Style {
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

func (m *model) paintListRow(marker, content string, colW int, selected bool) string {
	if !selected {
		return marker + content
	}
	padded := padRightANSI(content, colW-ansiDisplayWidth(marker))
	if m.st.selBgSeq != "" {
		padded = m.st.selBgSeq + strings.ReplaceAll(padded, "\x1b[0m", "\x1b[0m"+m.st.selBgSeq) + "\x1b[0m"
	}
	return marker + padded
}

func (m *model) ownerTabCounts() (needCnt, activeCnt map[string]int) {
	needCnt = make(map[string]int)
	activeCnt = make(map[string]int)
	if m.topo == nil {
		return needCnt, activeCnt
	}
	for _, it := range m.topo.NeedYouItems {
		needCnt[it.Owner]++
		activeCnt[it.Owner]++
	}
	for _, w := range m.topo.DirectWorkers {
		activeCnt[w.Owner]++
	}
	for _, q := range m.topo.DirectQueued {
		activeCnt[q.Owner]++
	}
	for _, grp := range m.topo.SecondMates {
		for _, w := range grp.Workers {
			activeCnt[w.Owner]++
		}
		for _, q := range grp.Queued {
			activeCnt[q.Owner]++
		}
	}
	return needCnt, activeCnt
}

func (m *model) renderListBadge(sec SectionKey, it *TopoNode) string {
	if sec == SecNeedYou || it.Status == StatusAlert || it.Status == StatusOffline {
		return m.st.badgeAlert.Render(truncateCells(it.Badge, badgeColWidth-2))
	}
	glyph := "◌"
	st := m.st.statusMuted
	if sec != SecCharted {
		switch it.Status {
		case StatusActive:
			glyph = "●"
			st = m.st.statusActive
		case StatusWait:
			glyph = "◐"
			st = m.st.statusWait
		case StatusDone:
			glyph = "✓"
			st = m.st.statusDone
		}
	}
	label := truncateCells(it.Badge, badgeColWidth-2)
	rendered := st.Render(glyph + " " + label)
	return padRightANSI(rendered, badgeColWidth)
}

func formatLandedTime(it *TopoNode, now time.Time) string {
	if !it.LastActivityAt.IsZero() {
		y1, m1, d1 := it.LastActivityAt.Local().Date()
		y2, m2, d2 := now.Local().Date()
		if y1 == y2 && m1 == m2 && d1 == d2 {
			return it.LastActivityAt.Local().Format("15:04")
		}
		return it.LastActivityAt.Local().Format("01-02")
	}
	if len(it.Date) >= 10 {
		return it.Date[5:10]
	}
	return ""
}

func formatStageDots(n *TopoNode) string {
	filled, total := workerStageProgress(n)
	var b strings.Builder
	for i := 0; i < total; i++ {
		if i < filled {
			b.WriteRune('●')
		} else {
			b.WriteRune('○')
		}
	}
	return b.String()
}

func cleanListSubtitle(it *TopoNode) string {
	s := strings.TrimSpace(it.Summary)
	if s == "" {
		return ""
	}
	if it.PRNum != "" {
		stripped := strings.TrimSpace(stripLeadingPR(s, it.PRNum))
		if stripped == "" || strings.EqualFold(s, "PR "+it.PRNum) || strings.EqualFold(s, it.PRNum) {
			return ""
		}
		s = stripped
	}
	return s
}

func (m *model) renderListView() string {
	w := maxInt(40, m.width)
	groups := m.listGroups()
	tabs := m.listTabs()

	// Top header (Row 0: Brand + Status, Row 1: Owner Tabs, Row 2: Rule)
	var topLines []string
	topLines = append(topLines, m.renderHeaderRow(w))

	// Row 1: Owner tabs (when > 1 tab)
	m.list.tabZones = nil
	if len(tabs) > 1 {
		needCnt, activeCnt := m.ownerTabCounts()
		var tabBuf strings.Builder
		tabBuf.WriteByte(' ')
		curX := 1
		for i, t := range tabs {
			if i > 0 {
				tabBuf.WriteByte(' ')
				curX++
			}
			label := t
			if t == AllTab {
				label = "All"
			}
			nc := needCnt[t]
			ac := activeCnt[t]
			var rendered string
			if t == m.list.selectedTab {
				if t != AllTab && nc > 0 {
					rendered = m.st.tabActive.Render(fmt.Sprintf("%s ·%d", label, nc))
				} else {
					rendered = m.st.tabActive.Render(label)
				}
			} else if t != AllTab && nc > 0 {
				rendered = " " + m.st.muted.Render(label) + " " + m.st.secCountHot.Render(fmt.Sprintf("·%d", nc)) + " "
			} else if t != AllTab && ac == 0 {
				rendered = m.st.tabIdle.Render(label)
			} else {
				rendered = m.st.tabInactive.Render(label)
			}
			rw := ansiDisplayWidth(rendered)
			m.list.tabZones = append(m.list.tabZones, listTabZone{target: t, x0: curX, x1: curX + rw})
			tabBuf.WriteString(rendered)
			curX += rw
		}
		topLines = append(topLines, tabBuf.String())
	}
	topLines = append(topLines, m.renderStatusRule(w))

	bodyTop := len(topLines)
	bodyHeight := m.height - bodyTop - 1
	if bodyHeight < 4 {
		bodyHeight = 4
	}

	// Render vertical sections in quiet Swiss-grid style; reserve 1 right col for scrollbar.
	var bodyLines []string
	m.list.headerZones = nil
	m.list.cardZones = nil
	m.list.linkZones = nil
	colW := w - 3
	if colW < 24 {
		colW = 24
	}
	showOwner := m.list.selectedTab == AllTab && len(tabs) > 1
	now := time.Now()

	for sIdx, sec := range SectionOrder {
		if sIdx > 0 {
			bodyLines = append(bodyLines, "")
		}
		rows := groups[sec]
		collapsed := m.listIsCollapsed(sec, rows)
		arrow := "▾"
		if collapsed {
			arrow = "▸"
		}
		hk := listHeaderKey(sec)
		hSel := m.list.selectedKey == hk
		hStyle := m.listSectionStyle(sec, len(rows) == 0)
		if hSel {
			hStyle = m.st.titleSelected
		}
		leftText := fmt.Sprintf("%s %s", arrow, strings.ToUpper(SectionLabels[sec]))
		countStr := fmt.Sprintf("%d", len(rows))
		cStyle := m.st.secCount
		if sec == SecNeedYou && len(rows) > 0 {
			cStyle = m.st.secCountHot
		}
		leftR := hStyle.Render(leftText)
		countR := cStyle.Render(countStr)
		hGap := maxInt(1, colW-2-ansiDisplayWidth(leftR)-ansiDisplayWidth(countR))
		hMarker := "  "
		if hSel {
			hMarker = m.st.cursorBar.Render("▎") + " "
		}
		m.list.headerZones = append(m.list.headerZones, listHeaderZone{
			sec: sec, key: hk, line: len(bodyLines), x0: 1, x1: 1 + colW,
		})
		bodyLines = append(bodyLines, " "+m.paintListRow(hMarker, leftR+strings.Repeat(" ", hGap)+countR, colW, hSel))

		if collapsed {
			continue
		}
		if len(rows) == 0 {
			bodyLines = append(bodyLines, "   "+m.st.dim.Render("Nothing here"))
			continue
		}
		bodyLines = append(bodyLines, "")

		for idx, it := range rows {
			if idx > 0 && sec != SecLanded {
				bodyLines = append(bodyLines, "")
			}
			cardKey := string(sec) + ":" + it.Key
			cardStart := len(bodyLines)
			selected := m.list.selectedKey == cardKey
			expanded := m.list.expanded[cardKey]

			marker := "  "
			if selected {
				if it.Actionable || sec == SecNeedYou {
					marker = m.st.cursorHot.Render("▎") + " "
				} else {
					marker = m.st.cursorBar.Render("▎") + " "
				}
			}
			emitRow := func(content string) {
				bodyLines = append(bodyLines, " "+m.paintListRow(marker, content, colW, selected))
			}

			innerW := maxInt(16, colW-2)
			prW := 0
			prStr := ""
			if it.PRNum != "" {
				prW = stringDisplayWidth(it.PRNum)
				ps := m.st.prQuiet
				if selected {
					ps = m.st.prLink
				}
				prStr = ps.Render(it.PRNum)
			}

			if sec == SecLanded {
				tStyle := m.st.titleDone
				if selected {
					tStyle = m.st.titleSelected
				}
				if expanded {
					for i, tl := range wrapProse(it.Title, innerW-2) {
						if i == 0 {
							emitRow(m.st.dim.Render("✓ ") + tStyle.Render(tl))
						} else {
							emitRow("  " + tStyle.Render(tl))
						}
					}
					m.emitListInlineDetail(emitRow, it, 2, innerW-2, 3, &bodyLines)
				} else {
					timeStr := formatLandedTime(it, now)
					timeW := stringDisplayWidth(timeStr)
					rightW := 0
					if prW > 0 {
						rightW += prW
					}
					if timeW > 0 {
						if rightW > 0 {
							rightW += 2
						}
						rightW += timeW
					}
					titleW := maxInt(8, innerW-2-rightW-2)
					leftPart := m.st.dim.Render("✓ ") + tStyle.Render(truncateCells(it.Title, titleW))
					if rightW > 0 {
						pGap := maxInt(2, innerW-ansiDisplayWidth(leftPart)-rightW)
						prX := 3 + ansiDisplayWidth(leftPart) + pGap
						var rightPart strings.Builder
						if prW > 0 {
							if it.PRURL != "" {
								m.list.linkZones = append(m.list.linkZones, listLinkZone{
									target: it.PRURL, label: "PR " + it.PRNum, line: len(bodyLines), x0: prX, x1: prX + prW,
								})
							}
							rightPart.WriteString(prStr)
						}
						if timeW > 0 {
							if prW > 0 {
								rightPart.WriteString("  ")
							}
							rightPart.WriteString(m.st.dim.Render(timeStr))
						}
						emitRow(leftPart + strings.Repeat(" ", pGap) + rightPart.String())
					} else {
						emitRow(leftPart)
					}
				}
			} else {
				const textIndent = badgeColWidth + 2
				textW := maxInt(10, innerW-textIndent)
				badgeStr := m.renderListBadge(sec, it)
				tStyle := m.st.title
				if selected {
					tStyle = m.st.titleSelected
				}

				if expanded {
					for i, tl := range wrapProse(it.Title, textW) {
						if i == 0 {
							emitRow(badgeStr + "  " + tStyle.Render(tl))
						} else {
							emitRow(strings.Repeat(" ", textIndent) + tStyle.Render(tl))
						}
					}
					m.emitListInlineDetail(emitRow, it, textIndent, textW, 3, &bodyLines)
				} else {
					availW := textW
					if prW > 0 {
						availW -= prW + 2
					}
					leftPart := badgeStr + "  " + tStyle.Render(truncateCells(it.Title, maxInt(8, availW)))
					if prW > 0 {
						pGap := maxInt(2, innerW-ansiDisplayWidth(leftPart)-prW)
						prX := 3 + ansiDisplayWidth(leftPart) + pGap
						if it.PRURL != "" {
							m.list.linkZones = append(m.list.linkZones, listLinkZone{
								target: it.PRURL, label: "PR " + it.PRNum, line: len(bodyLines), x0: prX, x1: prX + prW,
							})
						}
						emitRow(leftPart + strings.Repeat(" ", pGap) + prStr)
					} else {
						emitRow(leftPart)
					}

					// Line 2: aligned subtitle (deduped PR + stage dots for Underway) + right-aligned age
					var subParts []string
					if showOwner && it.Owner != "" {
						subParts = append(subParts, it.Owner)
					}
					cleanSum := cleanListSubtitle(it)
					if sec == SecUnderway && it.Status != StatusAlert && it.Status != StatusOffline {
						dots := formatStageDots(it)
						if cleanSum != "" {
							subParts = append(subParts, dots+" "+cleanSum)
						} else {
							subParts = append(subParts, dots)
						}
					} else if cleanSum != "" {
						subParts = append(subParts, cleanSum)
					}
					subText := strings.Join(subParts, " · ")

					ageStr := ""
					if sec == SecUnderway || sec == SecNeedYou {
						ageStr = agoText(it.LastActivityAt, now)
						if ageStr != "" && it.IsStale(now) {
							ageStr += "⚠"
						}
					}
					ageW := stringDisplayWidth(ageStr)
					indentPad := strings.Repeat(" ", textIndent)
					if subText != "" || ageW > 0 {
						if ageW > 0 && textW-ageW-2 >= 6 {
							ageSt := m.st.dim
							if it.IsStale(now) {
								ageSt = m.st.warn
							}
							leftSub := m.st.sub.Render(truncateCells(subText, textW-ageW-2))
							sGap := maxInt(2, textW-ansiDisplayWidth(leftSub)-ageW)
							emitRow(indentPad + leftSub + strings.Repeat(" ", sGap) + ageSt.Render(ageStr))
						} else {
							emitRow(indentPad + m.st.sub.Render(truncateCells(subText, textW)))
						}
					}
				}
			}

			m.list.cardZones = append(m.list.cardZones, listCardZone{
				itemKey: cardKey, sec: sec, start: cardStart, end: len(bodyLines) - 1, x0: 1, x1: 1 + colW,
			})
		}
	}

	m.list.totalLines = len(bodyLines)
	if m.list.follow {
		m.scrollListSelectedIntoView(bodyHeight)
	}
	maxOff := maxInt(0, m.list.totalLines-bodyHeight)
	if m.list.offset > maxOff {
		m.list.offset = maxOff
	}
	if m.list.offset < 0 {
		m.list.offset = 0
	}

	needScroll := m.list.totalLines > bodyHeight
	thumbStart, thumbLen := 0, bodyHeight
	if needScroll {
		thumbLen = maxInt(1, bodyHeight*bodyHeight/m.list.totalLines)
		if maxOff > 0 {
			thumbStart = (bodyHeight - thumbLen) * m.list.offset / maxOff
		}
	}

	visible := make([]string, 0, bodyHeight)
	for i := 0; i < bodyHeight; i++ {
		idx := m.list.offset + i
		rowStr := ""
		if idx < len(bodyLines) {
			rowStr = bodyLines[idx]
		}
		if needScroll {
			padded := padRightANSI(rowStr, w-1)
			bar := m.st.scrollTrack.Render("│")
			if i >= thumbStart && i < thumbStart+thumbLen {
				bar = m.st.scrollThumb.Render("┃")
			}
			visible = append(visible, padded+bar)
		} else {
			visible = append(visible, rowStr)
		}
	}

	footer := m.renderFooter()
	return strings.Join(topLines, "\n") + "\n" + strings.Join(visible, "\n") + "\n" + footer
}

func (m *model) emitListInlineDetail(emitRow func(string), it *TopoNode, indent, width, contentX int, lines *[]string) {
	padStr := strings.Repeat(" ", indent)
	body := it.FullDetail
	if body == "" {
		body = it.Summary
	}
	if body != "" {
		for _, para := range strings.Split(body, "\n") {
			para = strings.TrimSpace(para)
			if para == "" {
				continue
			}
			for _, dl := range wrapProse(para, width) {
				emitRow(padStr + m.st.drawerBody.Render(dl))
			}
		}
		emitRow(padStr)
	}

	emitMeta := func(k, v string) {
		if v == "" {
			return
		}
		prefix := k + "  "
		pw := stringDisplayWidth(prefix)
		for i, wl := range wrapProse(v, maxInt(8, width-pw)) {
			if i == 0 {
				emitRow(padStr + m.st.drawerKey.Render(prefix) + m.st.drawerVal.Render(wl))
			} else {
				emitRow(padStr + strings.Repeat(" ", pw) + m.st.drawerVal.Render(wl))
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
	if it.Harness != "" {
		metaParts = append(metaParts, it.Harness)
	}
	if it.Repo != "" {
		metaParts = append(metaParts, it.Repo)
	}
	emitMeta("任务", strings.Join(metaParts, " · "))
	if it.IsLanded {
		doneAt := it.Date
		if !it.LastActivityAt.IsZero() {
			doneAt = it.LastActivityAt.Format("2006-01-02 15:04")
		}
		emitMeta("完成", doneAt)
	}
	if len(it.BlockedBy) > 0 {
		emitMeta("阻塞", strings.Join(it.BlockedBy, ", "))
	}
	if it.PRURL != "" {
		prefix := "PR   "
		pw := stringDisplayWidth(prefix)
		urlDisp := truncateCells(strings.TrimPrefix(it.PRURL, "https://"), maxInt(8, width-pw))
		m.list.linkZones = append(m.list.linkZones, listLinkZone{
			target: it.PRURL, label: "PR " + it.PRNum, line: len(*lines), x0: contentX + indent + pw, x1: contentX + indent + pw + stringDisplayWidth(urlDisp),
		})
		emitRow(padStr + m.st.drawerKey.Render(prefix) + m.st.prLink.Render(urlDisp))
	}
	if it.WorktreePath != "" {
		emitMeta("路径", shortenPath(it.WorktreePath))
	}
	if it.ReportPath != "" {
		emitMeta("报告", shortenPath(it.ReportPath))
	}

	if len(it.Timeline) > 0 {
		emitRow(padStr)
		emitRow(padStr + m.st.drawerKey.Render("动态"))
		now := time.Now()
		for i, ev := range it.Timeline {
			if i >= 5 {
				break
			}
			age := formatAge(ev.At, now)
			prefix := ""
			if age != "" {
				prefix = age + " "
			}
			if ev.Verb != "" {
				prefix += ev.Verb
			}
			if prefix != "" {
				prefix += " · "
			}
			avail := maxInt(8, width-stringDisplayWidth(prefix))
			for j, wl := range wrapProse(ev.Body, avail) {
				if j == 0 {
					emitRow(padStr + m.st.dim.Render(prefix) + m.st.sub.Render(wl))
				} else {
					emitRow(padStr + strings.Repeat(" ", stringDisplayWidth(prefix)) + m.st.sub.Render(wl))
				}
			}
		}
	}

	var hints []string
	if it.PRURL != "" {
		hints = append(hints, "o 打开 PR")
	} else if it.ReportAbsPath != "" {
		hints = append(hints, "o 打开报告")
	}
	hints = append(hints, "Enter 收起")
	emitRow(padStr + m.st.dim.Render(strings.Join(hints, " · ")))
}

func (m *model) scrollListSelectedIntoView(bodyHeight int) {
	if bodyHeight <= 0 {
		return
	}
	for _, hz := range m.list.headerZones {
		if hz.key == m.list.selectedKey {
			if hz.line < m.list.offset {
				m.list.offset = hz.line
			} else if hz.line >= m.list.offset+bodyHeight {
				m.list.offset = hz.line - bodyHeight + 1
			}
			return
		}
	}
	for _, cz := range m.list.cardZones {
		if cz.itemKey == m.list.selectedKey {
			top := cz.start
			if top <= 2 {
				top = 0
			}
			if top < m.list.offset {
				m.list.offset = top
			} else if cz.end >= m.list.offset+bodyHeight {
				if cz.end-top+1 > bodyHeight {
					m.list.offset = top
				} else {
					m.list.offset = cz.end - bodyHeight + 1
				}
			}
			return
		}
	}
}
