package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

var proseTokRe = regexp.MustCompile(`[（【「『《(]*(?:PR #?[0-9]+|[A-Za-z0-9_]+(?:[./-][A-Za-z0-9_]+)*|.)(?:[，。；：、！？）】」』》)]+)?`)

// wrapProse wraps mixed CJK/ASCII text cleanly to display-cell width.
func wrapProse(text string, width int) []string {
	if width <= 0 || text == "" {
		return nil
	}
	tokens := proseTokRe.FindAllString(text, -1)
	var lines []string
	var cur strings.Builder
	used := 0
	for _, tok := range tokens {
		w := stringDisplayWidth(tok)
		if used > 0 && used+w > width {
			lines = append(lines, strings.TrimRight(cur.String(), " "))
			cur.Reset()
			used = 0
		}
		if used == 0 {
			tok = strings.TrimLeft(tok, " ")
			w = stringDisplayWidth(tok)
		}
		if w > width {
			for _, r := range tok {
				rw := runeDisplayWidth(r)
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

func ansiDisplayWidth(s string) int {
	var plain strings.Builder
	plain.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && ((s[i] >= '0' && s[i] <= '9') || s[i] == ';' || s[i] == '?') {
				i++
			}
			continue
		}
		plain.WriteByte(s[i])
	}
	return stringDisplayWidth(plain.String())
}

func padRightANSI(s string, targetWidth int) string {
	w := ansiDisplayWidth(s)
	if w >= targetWidth {
		return s
	}
	return s + strings.Repeat(" ", targetWidth-w)
}

func (m *model) statusBadgeStyle(st StatusKind) lipgloss.Style {
	switch st {
	case StatusActive:
		return m.st.badgeActive
	case StatusAlert:
		return m.st.badgeAlert
	case StatusWait:
		return m.st.badgeWait
	case StatusLoading:
		return m.st.badgeLoading
	case StatusOffline:
		return m.st.badgeAlert
	default:
		return m.st.badgeMuted
	}
}

// buildInspectorLines constructs rich, full-text, wrapped detail content for the selected node.
func (m *model) buildInspectorLines(n *TopoNode, width int) []string {
	innerW := width - 3 // 2 left padding + 1 right margin
	if innerW < 16 {
		innerW = 16
	}
	var lines []string
	pad := "  "
	emit := func(s string) {
		lines = append(lines, pad+s)
	}
	emitSection := func(title string) {
		if len(lines) > 0 && lines[len(lines)-1] != "" {
			lines = append(lines, "")
		}
		ruleLen := innerW - stringDisplayWidth(title) - 1
		if ruleLen < 2 {
			ruleLen = 2
		}
		emit(m.st.secUnderway.Render(title) + " " + m.st.rule.Render(strings.Repeat("─", ruleLen)))
	}
	emitKV := func(k, v string, valStyle lipgloss.Style) {
		if v == "" {
			return
		}
		prefix := k + "  "
		pw := stringDisplayWidth(prefix)
		wrapped := wrapProse(v, maxInt(8, innerW-pw))
		for i, wl := range wrapped {
			if i == 0 {
				emit(m.st.drawerKey.Render(prefix) + valStyle.Render(wl))
			} else {
				emit(strings.Repeat(" ", pw) + valStyle.Render(wl))
			}
		}
	}

	if n == nil {
		emit(m.st.muted.Render("未选中节点"))
		return lines
	}

	now := time.Now()

	// Header block: Role + Status badge + full wrapped Title
	roleStr := m.st.dim.Render(n.Role.Label())
	badgeStr := m.statusBadgeStyle(n.Status).Render(truncateCells(n.Badge, 8))
	emit(roleStr + "  " + badgeStr)
	for _, tl := range wrapProse(n.Title, innerW) {
		emit(m.st.drawerHead.Render(tl))
	}
	if n.ID != "" && n.ID != n.Title {
		emit(m.st.dim.Render("id: " + n.ID))
	}

	// Role-specific rich sections
	switch n.Role {
	case RoleCaptain:
		emitSection("舰队总览")
		st := n.Stats
		emitKV("二副", fmt.Sprintf("%d/%d 在线", st.OnlineMates, st.TotalMates), m.st.drawerVal)
		emitKV("执行", fmt.Sprintf("%d 进行中 · %d 等待 · %d 待收尾 · %d 排期", st.Working, st.Waiting, st.Done, st.Queued), m.st.drawerVal)
		needWord := n.AlertLabel
		if needWord == "" {
			needWord = "待处理"
		}
		if st.NeedYou > 0 {
			emitKV("待办", fmt.Sprintf("%d 项%s", st.NeedYou, needWord), m.st.warn)
		} else {
			emitKV("待办", "0 项", m.st.drawerVal)
		}

		if m.topo != nil && len(m.topo.NeedYouItems) > 0 {
			emitSection(fmt.Sprintf("待处理清单 (%d)", len(m.topo.NeedYouItems)))
			for _, it := range m.topo.NeedYouItems {
				head := fmt.Sprintf("• [%s · %s] %s", it.Owner, it.Badge, it.Title)
				if it.PRNum != "" {
					head += " " + it.PRNum
				}
				for _, l := range wrapProse(head, innerW) {
					emit(m.st.warn.Render(l))
				}
				if it.FullDetail != "" {
					for _, l := range wrapProse(it.FullDetail, innerW-2) {
						emit("  " + m.st.drawerBody.Render(l))
					}
				}
			}
		} else {
			emitSection("当前状态")
			emit(m.st.toast.Render("✓ 所有队列自主推进中，暂无需要介入的事项"))
		}

	case RoleFirstMate:
		emitSection("运行状态")
		aliveStr := "未知"
		if n.AgentAlive == "alive" {
			aliveStr = fmt.Sprintf("在线 (PID %d)", n.PID)
		} else if n.Status == StatusOffline {
			aliveStr = "未运行"
		}
		emitKV("进程", aliveStr, m.st.drawerVal)
		if !n.LastActivityAt.IsZero() {
			hb := formatAge(n.LastActivityAt, now) + "前"
			if n.BeatSource != "" {
				hb += " (" + n.BeatSource + ")"
			}
			stStyle := m.st.drawerVal
			if n.IsStale(now) {
				hb = "⚠ " + hb + "（心跳滞后）"
				stStyle = m.st.warn
			}
			emitKV("心跳", hb, stStyle)
		}
		emitKV("Home", shortenPath(n.HomePath), m.st.dim)

		if m.topo != nil && len(m.topo.SecondMates) > 0 {
			emitSection(fmt.Sprintf("二副状态 (%d)", len(m.topo.SecondMates)))
			for _, grp := range m.topo.SecondMates {
				sm := grp.Mate
				line := fmt.Sprintf("• %s [%s] — %s", sm.Title, sm.Badge, sm.Summary)
				for _, l := range wrapProse(line, innerW) {
					emit(m.st.drawerBody.Render(l))
				}
			}
		}
		if m.topo != nil && len(m.topo.Errors) > 0 {
			emitSection(fmt.Sprintf("采集异常 (%d)", len(m.topo.Errors)))
			for _, e := range m.topo.Errors {
				msg := e.Message
				if e.Owner != "" {
					msg = e.Owner + " · " + msg
				}
				for _, l := range wrapProse(msg, innerW) {
					emit(m.st.warn.Render(l))
				}
			}
		}

	case RoleSecondMate:
		emitSection("配置与职责")
		if n.Harness != "" || n.Model != "" {
			hm := n.Harness
			if n.Model != "" {
				if hm != "" {
					hm += " / "
				}
				hm += n.Model
			}
			if n.Effort != "" {
				hm += " (" + n.Effort + ")"
			}
			emitKV("运行", hm, m.st.drawerVal)
		}
		if n.AgentAlive != "" {
			emitKV("存活", n.AgentAlive, m.st.drawerVal)
		}
		if !n.LastActivityAt.IsZero() {
			emitKV("活跃", formatAge(n.LastActivityAt, now)+"前", m.st.drawerVal)
		}
		if n.Scope != "" {
			emitKV("职责", n.Scope, m.st.drawerBody)
		}
		if len(n.Projects) > 0 {
			emitKV("仓库", strings.Join(n.Projects, ", "), m.st.drawerVal)
		}
		emitKV("Home", shortenPath(n.HomePath), m.st.dim)

		// Show current report / detail untruncated
		if n.FullDetail != "" {
			emitSection("最新汇报")
			for _, para := range strings.Split(n.FullDetail, "\n") {
				para = strings.TrimSpace(para)
				if para == "" {
					continue
				}
				for _, l := range wrapProse(para, innerW) {
					emit(m.st.drawerBody.Render(l))
				}
			}
		}

		// Show child workers roster for this Second Mate
		if m.topo != nil {
			for _, grp := range m.topo.SecondMates {
				if grp.Mate.Key == n.Key {
					if len(grp.Workers) > 0 {
						emitSection(fmt.Sprintf("旗下 Worker (%d)", len(grp.Workers)))
						for _, w := range grp.Workers {
							head := fmt.Sprintf("• [%s] %s", w.Badge, w.Title)
							if w.PRNum != "" {
								head += " " + w.PRNum
							}
							for _, l := range wrapProse(head, innerW) {
								emit(m.st.drawerVal.Render(l))
							}
						}
					}
					if len(grp.Queued) > 0 {
						emitSection(fmt.Sprintf("待排期 (%d)", len(grp.Queued)))
						for _, q := range grp.Queued {
							for _, l := range wrapProse("• "+q.Title, innerW) {
								emit(m.st.muted.Render(l))
							}
						}
					}
					break
				}
			}
		}

	case RoleWorker:
		emitSection("任务信息")
		emitKV("二副", n.Owner, m.st.drawerVal)
		var runParts []string
		if n.Kind != "" {
			runParts = append(runParts, n.Kind)
		}
		if n.Harness != "" {
			hm := n.Harness
			if n.Model != "" {
				hm += "/" + n.Model
			}
			if n.Effort != "" {
				hm += " (" + n.Effort + ")"
			}
			runParts = append(runParts, hm)
		}
		emitKV("执行", strings.Join(runParts, " · "), m.st.drawerVal)
		emitKV("仓库", n.Repo, m.st.drawerVal)
		if n.RawState != "" {
			stTxt := n.RawState
			if n.StateSource != "" {
				stTxt += " (" + n.StateSource + ")"
			}
			emitKV("探针", stTxt, m.st.drawerVal)
		}
		if !n.LastActivityAt.IsZero() {
			age := formatAge(n.LastActivityAt, now) + "前"
			if n.IsStale(now) {
				emitKV("活跃", "⚠ "+age+"（超过 30m 无新事件）", m.st.warn)
			} else {
				emitKV("活跃", age, m.st.drawerVal)
			}
		}
		if len(n.BlockedBy) > 0 {
			emitKV("阻塞", strings.Join(n.BlockedBy, ", "), m.st.warn)
		}
		if n.PRURL != "" {
			emitKV("PR", strings.TrimPrefix(n.PRURL, "https://")+" (按 o 打开)", m.st.prLink)
		}
		if n.WorktreePath != "" {
			emitKV("路径", shortenPath(n.WorktreePath), m.st.dim)
		}
		if n.ReportPath != "" {
			rep := shortenPath(n.ReportPath)
			if n.ReportAbsPath != "" && n.PRURL == "" {
				rep += " (按 o 打开)"
			}
			emitKV("报告", rep, m.st.prLink)
		}

		// Untruncated current work detail
		detail := n.FullDetail
		if detail == "" {
			detail = n.Summary
		}
		if detail != "" {
			emitSection("当前进展")
			for _, para := range strings.Split(detail, "\n") {
				para = strings.TrimSpace(para)
				if para == "" {
					continue
				}
				for _, l := range wrapProse(para, innerW) {
					emit(m.st.drawerBody.Render(l))
				}
			}
		}

		// Report preview when a scout/review report exists on disk
		if len(n.ReportExcerpt) > 0 {
			emitSection("报告摘录")
			for _, rl := range n.ReportExcerpt {
				for _, wl := range wrapProse(rl, innerW) {
					emit(m.st.muted.Render(wl))
				}
			}
		}
	}

	// True vertical timeline with node dots & connecting spine (for Second Mate and Worker)
	if len(n.Timeline) > 0 {
		emitSection(fmt.Sprintf("动态时间线 (%d)", len(n.Timeline)))
		for i, ev := range n.Timeline {
			age := formatAge(ev.At, now)
			if age != "" {
				age += "前"
			} else if !ev.At.IsZero() {
				age = "刚刚"
			}
			verb := ev.Verb
			if verb == "" {
				verb = "event"
			}
			isLast := i == len(n.Timeline)-1
			dot := "○"
			dotSt := m.st.dim
			verbSt := m.st.drawerKey
			if i == 0 {
				dot = "●"
				dotSt = m.st.cursorBar
			}
			switch verb {
			case "working", "resolved":
				if i == 0 {
					dotSt = m.st.toast
				}
				verbSt = m.st.toast
			case "needs-decision", "blocked", "failed":
				if i == 0 {
					dotSt = m.st.warn
				}
				verbSt = m.st.warn
			}
			emit(dotSt.Render(dot) + " " + verbSt.Render(verb) + "  " + m.st.dim.Render(age))
			spine := m.st.rule.Render("│") + " "
			if isLast {
				spine = "  "
			}
			if ev.Body != "" {
				for _, wl := range wrapProse(ev.Body, maxInt(8, innerW-2)) {
					emit(spine + m.st.drawerBody.Render(wl))
				}
			}
			if !isLast {
				emit(m.st.rule.Render("│"))
			}
		}
	}

	lines = append(lines, "")
	return lines
}

// renderInspectorPane renders the scrollable inspector with a sleek hairline header and right-edge scrollbar.
func (m *model) renderInspectorPane(n *TopoNode, width, height int) ([]string, int) {
	if width < 20 || height < 4 {
		return nil, 0
	}
	contentW := width - 1 // reserve 1 cell on far right for scrollbar track
	contentLines := m.buildInspectorLines(n, contentW)
	bodyH := height - 2 // top title bar + subtle hairline separator
	if bodyH < 1 {
		bodyH = 1
	}
	maxOff := len(contentLines) - bodyH
	if maxOff < 0 {
		maxOff = 0
	}
	if m.inspectorOff > maxOff {
		m.inspectorOff = maxOff
	}
	if m.inspectorOff < 0 {
		m.inspectorOff = 0
	}

	// Sleek header bar
	title := "  详情"
	if n != nil {
		title = "  " + truncateCells(n.Role.Label(), 12) + " · " + truncateCells(n.ID, maxInt(8, width-24))
	}
	closeHint := "Esc 收起 "
	gap := width - stringDisplayWidth(title) - stringDisplayWidth(closeHint)
	if gap < 1 {
		gap = 1
	}
	topLine := m.st.drawerHead.Render(title) + strings.Repeat(" ", gap) + m.st.dim.Render(closeHint)
	sepLine := "  " + m.st.rule.Render(strings.Repeat("─", maxInt(4, width-3)))

	out := make([]string, 0, height)
	out = append(out, padRightANSI(topLine, width))
	out = append(out, padRightANSI(sepLine, width))

	// Compute sleek scrollbar thumb geometry when content overflows.
	showScroll := len(contentLines) > bodyH
	thumbStart, thumbEnd := 0, 0
	if showScroll {
		thumbH := maxInt(1, bodyH*bodyH/len(contentLines))
		if thumbH > bodyH {
			thumbH = bodyH
		}
		if maxOff > 0 {
			thumbStart = m.inspectorOff * (bodyH - thumbH) / maxOff
		}
		thumbEnd = thumbStart + thumbH
	}

	for i := 0; i < bodyH; i++ {
		idx := m.inspectorOff + i
		var row string
		if idx < len(contentLines) {
			row = padRightANSI(contentLines[idx], contentW)
		} else {
			row = strings.Repeat(" ", contentW)
		}
		if showScroll {
			if i >= thumbStart && i < thumbEnd {
				row += m.st.scrollThumb.Render("┃")
			} else {
				row += m.st.scrollTrack.Render("│")
			}
		} else {
			row += " "
		}
		out = append(out, row)
	}

	return out, maxOff
}
