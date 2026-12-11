// Package component is the reusable, domain-agnostic widget library. Every
// widget satisfies the contracts in internal/tui and is individually
// renderable (see cmd/gallery). Nothing here imports the SVN domain or the app
// layer — enforced by the reusability-guard test.
package component

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/bapatchirag/revision/internal/tui/layout"
	"github.com/bapatchirag/revision/internal/tui/theme"
)

// Rounded box-drawing runes used by the bordered components.
const (
	borderTopLeft     = "╭"
	borderTopRight    = "╮"
	borderBottomLeft  = "╰"
	borderBottomRight = "╯"
	borderHorizontal  = "─"
	borderVertical    = "│"
	borderCross       = "┼"
)

// tabSpaces is the fixed-width expansion for a tab (see fitLine).
const tabSpaces = "    "

// displayRender wraps a row renderer so every row it draws passes through
// layout.DisplayText before it is measured or fit: rows carry file names, log
// messages and other text from the repository, and a control character in one
// would otherwise reach the terminal and act on it.
func displayRender[T any](render func(T) string) func(T) string {
	if render == nil {
		return nil
	}
	return func(it T) string { return layout.DisplayText(render(it)) }
}

// displayCells is displayRender for a renderer that returns one string per cell.
func displayCells[T any](render func(T) []string) func(T) []string {
	if render == nil {
		return nil
	}
	return func(it T) []string {
		cells := render(it)
		out := make([]string, len(cells))
		for i, c := range cells {
			out[i] = layout.DisplayText(c)
		}
		return out
	}
}

// bottomLabelMargin is the number of dashes between an inlaid bottom-border
// label (a position/count indicator) and the right corner, holding it just off
// the edge rather than flush against it.
const bottomLabelMargin = 4

// fitLine pads or truncates s to exactly width display cells. Tabs are expanded
// to spaces first: terminals advance a tab to a variable-width tab stop, which
// would otherwise push fixed-width content past its cell and wrap the line,
// corrupting the layout.
//
// Text reaching fitLine has already been through layout.DisplayText where it
// entered its component (see displayRender), so it is measured as drawn.
func fitLine(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = strings.ReplaceAll(s, "\t", tabSpaces)
	w := ansi.StringWidth(s)
	switch {
	case w > width:
		return ansi.Truncate(s, width, "")
	case w < width:
		return s + strings.Repeat(" ", width-w)
	default:
		return s
	}
}

// maxWidth returns the widest display width among the given lines.
func maxWidth(lines []string) int {
	m := 0
	for _, l := range lines {
		if w := ansi.StringWidth(l); w > m {
			m = w
		}
	}
	return m
}

// ansiReset is the SGR sequence that clears all styling; lipgloss ends every
// rendered span with it. A background wrapped around already-colored content is
// therefore cleared at each inner span boundary, so highlightLine re-applies it.
const ansiReset = "\x1b[0m"

// highlightLine paints style (typically a background) across the full width of a
// rendered row while preserving the foreground colors already baked into it.
// The row is first fit to exactly width cells so the highlight spans the whole
// row, then style's opening sequence is re-applied after every reset the inner
// spans emit — a lipgloss reset clears the background mid-row otherwise. With no
// active color profile (styling is a no-op, as in golden tests) it returns the
// fitted line unchanged.
func highlightLine(s string, width int, style lipgloss.Style) string {
	s = fitLine(s, width)
	probe := style.Render(" ")
	space := strings.IndexByte(probe, ' ')
	if space <= 0 {
		return s
	}
	open := probe[:space]
	return open + strings.ReplaceAll(s, ansiReset, ansiReset+open) + ansiReset
}

// box renders content inside a rounded border with an optional title inlaid on
// the top edge and an optional footer inlaid on the bottom edge. content is fit
// to exactly innerW×innerH cells.
func box(content, title, footer string, innerW, innerH int, th theme.Theme, focused bool) string {
	if innerW < 0 {
		innerW = 0
	}
	if innerH < 0 {
		innerH = 0
	}
	bs := borderStyle(th, focused)
	return boxBody(content, topBorder(layout.DisplayText(title), innerW, th, bs, focused), footer, innerW, innerH, th, bs)
}

// boxTabbed is box for a panel that hosts tabbed views: it inlays the panel
// number, the view names (the active one highlighted) and any drill breadcrumb
// into the top border, so no content row is spent on them. While drilled into a
// titled sub-view (crumb != ""), the tabs are replaced by just that title.
func boxTabbed(content string, number int, tabs []string, active, depth int, crumb, footer string, innerW, innerH int, th theme.Theme, focused bool) string {
	if innerW < 0 {
		innerW = 0
	}
	if innerH < 0 {
		innerH = 0
	}
	bs := borderStyle(th, focused)
	return boxBody(content, tabTopBorder(number, tabs, active, depth, layout.DisplayText(crumb), innerW, th, bs, focused), footer, innerW, innerH, th, bs)
}

// boxBody renders content beneath the given top border line, padding the body to
// exactly innerW×innerH cells and closing it with the bottom border, into which
// footer (a position/count indicator) is inlaid when non-empty. Content and
// footer pass through layout.DisplayText, so every boxed widget draws a control
// character as a visible cell, not as an instruction to the terminal.
func boxBody(content, top, footer string, innerW, innerH int, th theme.Theme, bs lipgloss.Style) string {
	raw := strings.Split(layout.DisplayText(content), "\n")
	footer = layout.DisplayText(footer)
	side := bs.Render(borderVertical)

	lines := make([]string, 0, innerH+2)
	lines = append(lines, top)
	for i := 0; i < innerH; i++ {
		var body string
		if i < len(raw) {
			body = fitLine(raw[i], innerW)
		} else {
			body = strings.Repeat(" ", innerW)
		}
		lines = append(lines, side+body+side)
	}
	lines = append(lines, bottomBorder(footer, innerW, th, bs))
	return strings.Join(lines, "\n")
}

// bottomBorder renders the bottom edge of a box, inlaying label — a position or
// count indicator such as "1 of 16 (29)" — toward the right, mirroring how
// topBorder inlays the title on the left. bottomLabelMargin dashes sit between
// the label and the corner. An empty label (or a box too narrow to hold one)
// yields a plain edge.
func bottomBorder(label string, innerW int, th theme.Theme, bs lipgloss.Style) string {
	if label == "" || innerW < 4 {
		return bs.Render(borderBottomLeft + strings.Repeat(borderHorizontal, innerW) + borderBottomRight)
	}
	text := " " + label + " "
	if ansi.StringWidth(text) > innerW {
		text = ansi.Truncate(text, innerW, "")
	}
	margin := bottomLabelMargin
	if innerW-ansi.StringWidth(text)-margin < 0 {
		margin = 0
	}
	lead := innerW - ansi.StringWidth(text) - margin
	ls := lipgloss.NewStyle().Foreground(th.Muted)
	return bs.Render(borderBottomLeft+strings.Repeat(borderHorizontal, lead)) +
		ls.Render(text) +
		bs.Render(strings.Repeat(borderHorizontal, margin)+borderBottomRight)
}

// borderStyle is the lipgloss style for a box's border runes, brightened when
// the box is focused.
func borderStyle(th theme.Theme, focused bool) lipgloss.Style {
	c := th.Border
	if focused {
		c = th.BorderFocused
	}
	return lipgloss.NewStyle().Foreground(c)
}

// topBorder renders the top edge of a box, inlaying title after a single dash
// when there is room for it.
func topBorder(title string, innerW int, th theme.Theme, bs lipgloss.Style, focused bool) string {
	if title == "" || innerW < 4 {
		return bs.Render(borderTopLeft + strings.Repeat(borderHorizontal, innerW) + borderTopRight)
	}
	label := " " + title + " "
	if ansi.StringWidth(label) > innerW-1 {
		label = ansi.Truncate(label, innerW-1, "")
	}
	ts := lipgloss.NewStyle().Foreground(th.Accent)
	if focused {
		ts = ts.Bold(true)
	}
	dashes := innerW - 1 - ansi.StringWidth(label)
	if dashes < 0 {
		dashes = 0
	}
	return bs.Render(borderTopLeft+borderHorizontal) +
		ts.Render(label) +
		bs.Render(strings.Repeat(borderHorizontal, dashes)+borderTopRight)
}

// tabTopBorder renders the top edge of a tabbed panel, inlaying the panel number
// and each view name into the border with the active view highlighted, plus a
// chevron per drill-down depth. While drilled into a titled sub-view (crumb !=
// "") the tabs and chevron are replaced by just the crumb title. The middle is
// fit to exactly innerW-1 cells so the row width matches the body.
func tabTopBorder(number int, tabs []string, active, depth int, crumb string, innerW int, th theme.Theme, bs lipgloss.Style, focused bool) string {
	if innerW < 4 || len(tabs) == 0 {
		return bs.Render(borderTopLeft + strings.Repeat(borderHorizontal, innerW) + borderTopRight)
	}

	// Drilled into a titled sub-view: show just the panel number and that title.
	if depth > 0 && crumb != "" {
		return numberedTitleBorder(number, crumb, innerW, th, bs, focused)
	}

	numStyle := lipgloss.NewStyle().Foreground(th.Accent)
	activeStyle := lipgloss.NewStyle().Foreground(th.Accent).Bold(true)
	if focused {
		numStyle = numStyle.Bold(true)
	}
	mutedStyle := lipgloss.NewStyle().Foreground(th.Muted)

	if navigation, compact := narrowTabNavigation(number, tabs, active, innerW); compact && depth == 0 {
		var labels strings.Builder
		used := 0
		for index := navigation.start; index < navigation.end; index++ {
			if index > navigation.start {
				labels.WriteString(bs.Render(" " + strings.Repeat(borderHorizontal, tabSeparatorWidth-2) + " "))
				used += tabSeparatorWidth
			}
			label := ansi.Truncate(tabs[index], navigation.labelWidth-used, "")
			labelStyle := mutedStyle
			if index == active {
				labelStyle = activeStyle
			}
			labels.WriteString(labelStyle.Render(label))
			used += ansi.StringWidth(label)
		}
		padding := ""
		if remaining := navigation.labelWidth - used; remaining > 0 {
			padding = bs.Render(" " + strings.Repeat(borderHorizontal, remaining-1))
		}
		return bs.Render(borderTopLeft+borderHorizontal) +
			numStyle.Render(navigation.prefix) + activeStyle.Render("<") + bs.Render(navigation.gap) +
			labels.String() + padding + bs.Render(navigation.gap) + activeStyle.Render(">") +
			bs.Render(borderTopRight)
	}

	var b strings.Builder
	used := 0
	dash := func(n int) {
		if n > 0 {
			b.WriteString(bs.Render(strings.Repeat(borderHorizontal, n)))
			used += n
		}
	}
	text := func(s string, st lipgloss.Style) {
		b.WriteString(st.Render(s))
		used += ansi.StringWidth(s)
	}

	text(" ", bs)
	if number >= 0 {
		text("["+strconv.Itoa(number)+"]", numStyle)
	}
	for i, tab := range tabs {
		text(" ", bs)
		if i == 0 {
			dash(1)
		} else {
			dash(3)
		}
		text(" ", bs)
		if i == active {
			text(tab, activeStyle)
		} else {
			text(tab, mutedStyle)
		}
	}
	if depth > 0 {
		text(" ", bs)
		dash(1)
		text(" ", bs)
		text(strings.Repeat(">", depth), activeStyle)
	}
	text(" ", bs)

	middle := b.String()
	switch {
	case used < innerW-1:
		middle += bs.Render(strings.Repeat(borderHorizontal, innerW-1-used))
	case used > innerW-1:
		middle = ansi.Truncate(middle, innerW-1, "")
	}
	return bs.Render(borderTopLeft+borderHorizontal) + middle + bs.Render(borderTopRight)
}

// tabColumns returns the column each tab label starts at in the top border laid
// out by tabTopBorder, measured from the box's left edge. Truncation is not
// accounted for, so a caller hit-testing a click must clip to the box width.
// TestTabColumnsMatchTheRenderedBorder holds the two in step.
func tabColumns(number int, tabs []string) []int {
	cols := make([]int, len(tabs))
	// The corner, the dash before the middle, and the middle's leading space.
	used := 3
	if number >= 0 {
		used += ansi.StringWidth("[" + strconv.Itoa(number) + "]")
	}
	for i, tab := range tabs {
		dashes := 3
		if i == 0 {
			dashes = 1
		}
		used += 1 + dashes + 1
		cols[i] = used
		used += ansi.StringWidth(tab)
	}
	return cols
}

const tabSeparatorWidth = 5

type tabNavigation struct {
	prefix     string
	gap        string
	labelWidth int
	previous   int
	next       int
	start      int
	end        int
}

func narrowTabNavigation(number int, tabs []string, active, innerW int) (tabNavigation, bool) {
	if innerW < 4 || len(tabs) < 2 {
		return tabNavigation{}, false
	}
	columns := tabColumns(number, tabs)
	last := len(tabs) - 1
	if columns[last]+ansi.StringWidth(tabs[last]) <= innerW {
		return tabNavigation{}, false
	}

	prefix := " "
	if number >= 0 {
		prefix += "[" + strconv.Itoa(number) + "]"
	}
	prefix += " "
	available := innerW - 1
	if available-ansi.StringWidth(prefix)-4 < 1 {
		prefix = ""
	}
	gap := " "
	if available-ansi.StringWidth(prefix)-4 < 1 {
		gap = ""
	}
	labelWidth := available - ansi.StringWidth(prefix) - 2 - 2*ansi.StringWidth(gap)
	start := active
	used := ansi.StringWidth(tabs[active])
	for start > 0 && used+tabSeparatorWidth+ansi.StringWidth(tabs[start-1]) <= labelWidth {
		start--
		used += tabSeparatorWidth + ansi.StringWidth(tabs[start])
	}
	first, last := start, active+1
	for end := active + 1; end < len(tabs); end++ {
		used += tabSeparatorWidth + ansi.StringWidth(tabs[end])
		for used > labelWidth && start < active {
			used -= ansi.StringWidth(tabs[start]) + tabSeparatorWidth
			start++
		}
		if used > labelWidth {
			break
		}
		if end+1-start > last-first {
			first, last = start, end+1
		}
	}
	return tabNavigation{
		prefix:     prefix,
		gap:        gap,
		labelWidth: labelWidth,
		previous:   2 + ansi.StringWidth(prefix),
		next:       innerW,
		start:      first,
		end:        last,
	}, true
}

// numberedTitleBorder renders a top edge carrying just the panel number and a
// single title (e.g. the changelist a drilled-in panel is showing), fit to
// innerW-1 cells. It is used in place of the tab strip while drilled in.
func numberedTitleBorder(number int, title string, innerW int, th theme.Theme, bs lipgloss.Style, focused bool) string {
	numStyle := lipgloss.NewStyle().Foreground(th.Accent)
	titleStyle := lipgloss.NewStyle().Foreground(th.Accent)
	if focused {
		numStyle = numStyle.Bold(true)
		titleStyle = titleStyle.Bold(true)
	}

	var b strings.Builder
	used := 0
	dash := func(n int) {
		if n > 0 {
			b.WriteString(bs.Render(strings.Repeat(borderHorizontal, n)))
			used += n
		}
	}
	text := func(s string, st lipgloss.Style) {
		b.WriteString(st.Render(s))
		used += ansi.StringWidth(s)
	}

	text(" ", bs)
	if number >= 0 {
		text("["+strconv.Itoa(number)+"]", numStyle)
	}
	text(" ", bs)
	dash(1)
	text(" ", bs)
	text(title, titleStyle)
	text(" ", bs)

	middle := b.String()
	switch {
	case used < innerW-1:
		middle += bs.Render(strings.Repeat(borderHorizontal, innerW-1-used))
	case used > innerW-1:
		middle = ansi.Truncate(middle, innerW-1, "")
	}
	return bs.Render(borderTopLeft+borderHorizontal) + middle + bs.Render(borderTopRight)
}
