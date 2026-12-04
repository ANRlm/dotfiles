package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

type Rect struct {
	X, Y, W, H int
}

func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

func (r Rect) CenterX() int { return r.X + r.W/2 }
func (r Rect) Right() int   { return r.X + r.W - 1 }
func (r Rect) Bottom() int  { return r.Y + r.H - 1 }

type CellStyle struct {
	FG   string // hex like "#ECEAF4", or "" for default
	BG   string // hex like "#181624", or "" for default
	Bold bool
	Dim  bool
}

func (s CellStyle) ansiSeq() string {
	if s.FG == "" && s.BG == "" && !s.Bold && !s.Dim {
		return ""
	}
	var parts []string
	if s.Bold {
		parts = append(parts, "1")
	}
	if s.Dim {
		parts = append(parts, "2")
	}
	if s.FG != "" {
		if r, g, b, ok := parseHex(s.FG); ok {
			parts = append(parts, fmt.Sprintf("38;2;%d;%d;%d", r, g, b))
		}
	}
	if s.BG != "" {
		if r, g, b, ok := parseHex(s.BG); ok {
			parts = append(parts, fmt.Sprintf("48;2;%d;%d;%d", r, g, b))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(parts, ";") + "m"
}

func parseHex(h string) (int, int, int, bool) {
	h = strings.TrimPrefix(h, "#")
	if len(h) != 6 {
		return 0, 0, 0, false
	}
	r, err1 := strconv.ParseInt(h[0:2], 16, 32)
	g, err2 := strconv.ParseInt(h[2:4], 16, 32)
	b, err3 := strconv.ParseInt(h[4:6], 16, 32)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return int(r), int(g), int(b), true
}

type Palette struct {
	Dark          bool
	Text          string
	TextBright    string
	Muted         string
	Dim           string
	BorderNeutral string
	BorderAlert   string
	BorderSel     string
	AccentActive  string
	AccentAlert   string
	AccentWait    string
	AccentDone    string
	AccentOffline string
	AccentMuted   string
	WireQuiet     string
	WireActive    string
	WireAlert     string
	WireWait      string
	PulseActive   string
	PulseAlert    string
	PillActiveFG  string
	PillActiveBG  string
	PillAlertFG   string
	PillAlertBG   string
	PillWaitFG    string
	PillWaitBG    string
	PillDoneFG    string
	PillDoneBG    string
	PillMutedFG   string
	PillMutedBG   string
	PillOffFG     string
	PillOffBG     string
	HarnessFG     string
	PRFG          string
	DepFG         string
	StaleFG       string
	DimBorder     string
	DimText       string
	DimWire       string
	SummaryActive string
	SummaryText   string
}

func DefaultPalette() Palette {
	dark := lipgloss.HasDarkBackground()
	return MakePalette(dark)
}

func MakePalette(dark bool) Palette {
	if !dark {
		return Palette{
			Dark:          false,
			Text:          "#18181B",
			TextBright:    "#09090B",
			Muted:         "#71717A",
			Dim:           "#A1A1AA",
			BorderNeutral: "#9393A9",
			BorderAlert:   "#D97706",
			BorderSel:     "#4F46E5",
			AccentActive:  "#15803D",
			AccentAlert:   "#D97706",
			AccentWait:    "#0369A1",
			AccentDone:    "#A1A1AA",
			AccentOffline: "#DC2626",
			AccentMuted:   "#D4D4D8",
			WireQuiet:     "#9292AB",
			WireActive:    "#81819C",
			WireAlert:     "#D97706",
			WireWait:      "#9393A7",
			PulseActive:   "#16A34A",
			PulseAlert:    "#B45309",
			PillActiveFG:  "#15803D",
			PillActiveBG:  "",
			PillAlertFG:   "#92400E",
			PillAlertBG:   "#FEF3C7",
			PillWaitFG:    "#52525B",
			PillWaitBG:    "",
			PillDoneFG:    "#71717A",
			PillDoneBG:    "",
			PillMutedFG:   "#71717A",
			PillMutedBG:   "",
			PillOffFG:     "#991B1B",
			PillOffBG:     "#FEE2E2",
			HarnessFG:     "#A1A1AA",
			PRFG:          "#2563EB",
			DepFG:         "#9333EA",
			StaleFG:       "#B45309",
			DimBorder:     "#EAEAEF",
			DimText:       "#B4B4BC",
			DimWire:       "#EAEAEF",
			SummaryActive: "#52525B",
			SummaryText:   "#71717A",
		}
	}
	return Palette{
		Dark:          true,
		Text:          "#EAE8F4",
		TextBright:    "#FFFFFF",
		Muted:         "#8A86A0",
		Dim:           "#5A5670",
		BorderNeutral: "#645D88",
		BorderAlert:   "#B07319",
		BorderSel:     "#9C8DF0",
		AccentActive:  "#4CC396",
		AccentAlert:   "#F59E0B",
		AccentWait:    "#67A9CF",
		AccentDone:    "#4B4760",
		AccentOffline: "#EF4444",
		AccentMuted:   "#343047",
		WireQuiet:     "#635C8C",
		WireActive:    "#726B9E",
		WireAlert:     "#B87616",
		WireWait:      "#635D89",
		PulseActive:   "#6EE7B7",
		PulseAlert:    "#FCD34D",
		PillActiveFG:  "#78CFA8",
		PillActiveBG:  "",
		PillAlertFG:   "#FCD34D",
		PillAlertBG:   "#2D2110",
		PillWaitFG:    "#84B7D6",
		PillWaitBG:    "",
		PillDoneFG:    "#7E7A94",
		PillDoneBG:    "",
		PillMutedFG:   "#7B7791",
		PillMutedBG:   "",
		PillOffFG:     "#FCA5A5",
		PillOffBG:     "#31151A",
		HarnessFG:     "#635E7A",
		PRFG:          "#7EA4E6",
		DepFG:         "#B996EB",
		StaleFG:       "#E8B663",
		DimBorder:     "#201E2D",
		DimText:       "#444057",
		DimWire:       "#201E2D",
		SummaryActive: "#A8A4BE",
		SummaryText:   "#7E7A94",
	}
}

const (
	dirU uint8 = 1 << iota
	dirD
	dirL
	dirR
)

type BoxBorder int

const (
	BorderRounded BoxBorder = iota
	BorderHeavy
	BorderDouble
	BorderDashed
)

type canvasCell struct {
	Rune     rune
	Width    int // 1 normal, 2 wide lead cell, 0 wide continuation cell
	Style    CellStyle
	WireMask uint8
	WirePrio int
}

type Canvas struct {
	W, H  int
	cells []canvasCell
}

func NewCanvas(w, h int) *Canvas {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	c := &Canvas{
		W:     w,
		H:     h,
		cells: make([]canvasCell, w*h),
	}
	c.Clear()
	return c
}

// Clear resets every cell in place so animation frames reuse the backing slice without reallocation.
func (c *Canvas) Clear() {
	for i := range c.cells {
		c.cells[i] = canvasCell{Rune: ' ', Width: 1}
	}
}

func (c *Canvas) inBounds(x, y int) bool {
	return x >= 0 && x < c.W && y >= 0 && y < c.H
}

func (c *Canvas) idx(x, y int) int {
	return y*c.W + x
}

// clearWideOverlap ensures writing at (x, y) never leaves a broken half of a wide rune.
func (c *Canvas) clearWideOverlap(x, y int) {
	if !c.inBounds(x, y) {
		return
	}
	cur := &c.cells[c.idx(x, y)]
	if cur.Width == 0 && x > 0 {
		left := &c.cells[c.idx(x-1, y)]
		if left.Width == 2 {
			left.Rune = ' '
			left.Width = 1
		}
	} else if cur.Width == 2 && x+1 < c.W {
		right := &c.cells[c.idx(x+1, y)]
		if right.Width == 0 {
			right.Rune = ' '
			right.Width = 1
		}
	}
}

var rwCond = &runewidth.Condition{EastAsianWidth: false}

func runeDisplayWidth(r rune) int {
	return rwCond.RuneWidth(r)
}

func stringDisplayWidth(s string) int {
	return rwCond.StringWidth(s)
}

func (c *Canvas) SetCell(x, y int, r rune, st CellStyle) {
	if !c.inBounds(x, y) {
		return
	}
	rw := runeDisplayWidth(r)
	if rw <= 0 {
		return
	}
	if rw == 2 && x+1 >= c.W {
		c.clearWideOverlap(x, y)
		c.cells[c.idx(x, y)] = canvasCell{Rune: ' ', Width: 1, Style: st}
		return
	}
	c.clearWideOverlap(x, y)
	if rw == 2 {
		c.clearWideOverlap(x+1, y)
		c.cells[c.idx(x, y)] = canvasCell{Rune: r, Width: 2, Style: st}
		c.cells[c.idx(x+1, y)] = canvasCell{Rune: 0, Width: 0, Style: st}
		return
	}
	c.cells[c.idx(x, y)] = canvasCell{Rune: r, Width: 1, Style: st}
}

func (c *Canvas) FillRect(rect Rect, st CellStyle) {
	for y := rect.Y; y < rect.Y+rect.H; y++ {
		for x := rect.X; x < rect.X+rect.W; x++ {
			c.SetCell(x, y, ' ', st)
		}
	}
}

func (c *Canvas) DrawBox(rect Rect, kind BoxBorder, borderSt, fillSt CellStyle) {
	if rect.W < 2 || rect.H < 2 {
		return
	}
	var tl, tr, bl, br, h, v rune
	switch kind {
	case BorderHeavy:
		tl, tr, bl, br, h, v = '┏', '┓', '┗', '┛', '━', '┃'
	case BorderDouble:
		tl, tr, bl, br, h, v = '╔', '╗', '╚', '╝', '═', '║'
	case BorderDashed:
		tl, tr, bl, br, h, v = '╭', '╮', '╰', '╯', '┄', '┆'
	default:
		tl, tr, bl, br, h, v = '╭', '╮', '╰', '╯', '─', '│'
	}
	c.FillRect(rect, fillSt)
	bSt := borderSt
	if bSt.BG == "" {
		bSt.BG = fillSt.BG
	}
	x0, y0, x1, y1 := rect.X, rect.Y, rect.Right(), rect.Bottom()
	c.SetCell(x0, y0, tl, bSt)
	c.SetCell(x1, y0, tr, bSt)
	c.SetCell(x0, y1, bl, bSt)
	c.SetCell(x1, y1, br, bSt)
	for x := x0 + 1; x < x1; x++ {
		c.SetCell(x, y0, h, bSt)
		c.SetCell(x, y1, h, bSt)
	}
	for y := y0 + 1; y < y1; y++ {
		c.SetCell(x0, y, v, bSt)
		c.SetCell(x1, y, v, bSt)
	}
}

func truncateCells(text string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if stringDisplayWidth(text) <= maxW {
		return text
	}
	if maxW == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	limit := maxW - 1
	for _, r := range text {
		rw := runeDisplayWidth(r)
		if rw <= 0 {
			continue
		}
		if used+rw > limit {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	return strings.TrimRight(b.String(), " ") + "…"
}

func (c *Canvas) DrawText(x, y, maxW int, text string, st CellStyle) int {
	if maxW <= 0 || !c.inBounds(x, y) {
		return 0
	}
	t := truncateCells(text, maxW)
	cx := x
	for _, r := range t {
		rw := runeDisplayWidth(r)
		if rw <= 0 {
			continue
		}
		if cx-x+rw > maxW || cx >= c.W {
			break
		}
		c.SetCell(cx, y, r, st)
		cx += rw
	}
	return cx - x
}

func (c *Canvas) DrawPill(x, y, maxW int, label string, st CellStyle) int {
	if maxW < 3 {
		return 0
	}
	inner := truncateCells(label, maxW-2)
	text := " " + inner + " "
	return c.DrawText(x, y, maxW, text, st)
}

func wireGlyph(mask uint8) rune {
	switch mask {
	case dirL, dirR, dirL | dirR:
		return '─'
	case dirU, dirD, dirU | dirD:
		return '│'
	case dirD | dirR:
		return '╭'
	case dirD | dirL:
		return '╮'
	case dirU | dirR:
		return '╰'
	case dirU | dirL:
		return '╯'
	case dirU | dirD | dirR:
		return '├'
	case dirU | dirD | dirL:
		return '┤'
	case dirL | dirR | dirD:
		return '┬'
	case dirL | dirR | dirU:
		return '┴'
	case dirU | dirD | dirL | dirR:
		return '┼'
	default:
		return '·'
	}
}

// MergeWire merges box-drawing connection bits at (x, y) while keeping the highest-priority color.
func (c *Canvas) MergeWire(x, y int, mask uint8, prio int, st CellStyle) {
	if !c.inBounds(x, y) {
		return
	}
	c.clearWideOverlap(x, y)
	cell := &c.cells[c.idx(x, y)]
	cell.WireMask |= mask
	if prio >= cell.WirePrio {
		cell.WirePrio = prio
		cell.Style = st
	}
	cell.Rune = wireGlyph(cell.WireMask)
	cell.Width = 1
}

// DrawHWire draws a horizontal wire between x1 and x2 (inclusive) at row y.
func (c *Canvas) DrawHWire(x1, x2, y int, prio int, st CellStyle) {
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if x1 == x2 {
		return
	}
	for x := x1; x <= x2; x++ {
		var m uint8
		if x > x1 {
			m |= dirL
		}
		if x < x2 {
			m |= dirR
		}
		c.MergeWire(x, y, m, prio, st)
	}
}

// DrawVWire draws a vertical wire between y1 and y2 (inclusive) at column x.
func (c *Canvas) DrawVWire(x, y1, y2 int, prio int, st CellStyle) {
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	if y1 == y2 {
		return
	}
	for y := y1; y <= y2; y++ {
		var m uint8
		if y > y1 {
			m |= dirU
		}
		if y < y2 {
			m |= dirD
		}
		c.MergeWire(x, y, m, prio, st)
	}
}

// DrawOrthogonalEdge draws an orthogonal path connecting consecutive (x, y) waypoints.
func (c *Canvas) DrawOrthogonalEdge(points [][2]int, prio int, st CellStyle) {
	for i := 0; i+1 < len(points); i++ {
		x1, y1 := points[i][0], points[i][1]
		x2, y2 := points[i+1][0], points[i+1][1]
		if x1 == x2 {
			c.DrawVWire(x1, y1, y2, prio, st)
		} else if y1 == y2 {
			c.DrawHWire(x1, x2, y1, prio, st)
		} else {
			// Fallback L-bend if diagonal passed.
			c.DrawVWire(x1, y1, y2, prio, st)
			c.DrawHWire(x1, x2, y2, prio, st)
		}
	}
}

// RenderViewport slices a (vw x vh) window starting at (vx, vy) into ANSI text lines.
func (c *Canvas) RenderViewport(vx, vy, vw, vh int) string {
	if vw <= 0 || vh <= 0 {
		return ""
	}
	var out strings.Builder
	out.Grow(vw * vh * 2)
	for row := 0; row < vh; row++ {
		if row > 0 {
			out.WriteByte('\n')
		}
		cy := vy + row
		var prevSeq string
		for col := 0; col < vw; col++ {
			cx := vx + col
			if !c.inBounds(cx, cy) {
				if prevSeq != "" {
					out.WriteString("\x1b[0m")
					prevSeq = ""
				}
				out.WriteByte(' ')
				continue
			}
			cell := c.cells[c.idx(cx, cy)]
			// Handle clipped wide characters cleanly at viewport edges.
			if cell.Width == 0 {
				if col == 0 {
					// Left edge cut a wide character in half; emit blank space.
					if prevSeq != "" {
						out.WriteString("\x1b[0m")
						prevSeq = ""
					}
					out.WriteByte(' ')
				}
				continue
			}
			if cell.Width == 2 && col+1 >= vw {
				// Right edge doesn't have room for a 2-cell glyph.
				if prevSeq != "" {
					out.WriteString("\x1b[0m")
					prevSeq = ""
				}
				out.WriteByte(' ')
				continue
			}
			seq := cell.Style.ansiSeq()
			if seq != prevSeq {
				if prevSeq != "" {
					out.WriteString("\x1b[0m")
				}
				if seq != "" {
					out.WriteString(seq)
				}
				prevSeq = seq
			}
			if cell.Rune == 0 {
				out.WriteByte(' ')
			} else {
				out.WriteRune(cell.Rune)
			}
		}
		if prevSeq != "" {
			out.WriteString("\x1b[0m")
		}
	}
	return out.String()
}

// RenderFull renders the entire canvas without cropping (useful for --once).
func (c *Canvas) RenderFull() string {
	return c.RenderViewport(0, 0, c.W, c.H)
}
