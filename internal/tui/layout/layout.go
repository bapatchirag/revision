// Package layout provides composition helpers for arranging rendered blocks:
// placement within a box and overlaying a popup on top of a background.
package layout

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// resetSeq closes any open SGR styling between spliced segments.
const resetSeq = "\x1b[0m"

// DisplayLine makes control characters in an unstyled data row printable before
// styling and width measurement. Tabs are expanded by the component rendering it.
func DisplayLine(line string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return r
		}
		return displayRune(r)
	}, line)
}

// displayRune maps a control character to a visible stand-in that occupies the
// one cell the user sees, leaving every other rune unchanged.
func displayRune(r rune) rune {
	switch {
	case r < ' ':
		return '\u2400' + r // Unicode control pictures, e.g. form feed -> U+240C
	case r == '\x7f':
		return '\u2421'
	case r >= '\u0080' && r <= '\u009f', r == utf8.RuneError:
		return '\uFFFD'
	default:
		return r
	}
}

// DisplayText is DisplayLine for text that may already be styled: it keeps line
// breaks, tabs and the SGR (color and attribute) sequences styling emits, and
// makes every other control character visible, including the escape that opens
// any other sequence. Components apply it to text before measuring it, so data
// carrying terminal controls is shown, and sized, as the characters it holds.
func DisplayText(s string) string {
	if clean(s, true) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); {
		if n := sgrLen(s[i:]); n > 0 {
			b.WriteString(s[i : i+n])
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r != '\n' && r != '\t' {
			r = displayRune(r)
		}
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

// TerminalSafe is the last step before a frame reaches the terminal: it passes
// printable text, line breaks and SGR sequences, and drops everything else — a
// control character or any other escape sequence would move the cursor, clear the
// screen or otherwise act on the terminal instead of being drawn. Layout measures
// those as zero cells, so dropping them keeps every row the width it was laid
// out at; components make such characters visible earlier with DisplayText, so
// this only catches text that reached the frame some other way.
func TerminalSafe(frame string) string {
	if clean(frame, false) {
		return frame
	}
	var b strings.Builder
	b.Grow(len(frame))
	var state byte
	for s := frame; len(s) > 0; {
		seq, width, n, next := ansi.DecodeSequence(s, state, nil)
		state = next
		if n <= 0 {
			break
		}
		if width > 0 || seq == "\n" || sgrLen(seq) == len(seq) {
			b.WriteString(seq)
		}
		s = s[n:]
	}
	return b.String()
}

// clean reports whether s already holds nothing but printable text, line breaks,
// SGR sequences and, when tabs is set, tabs — the common case, which both
// sanitizers return unchanged without allocating.
func clean(s string, tabs bool) bool {
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\x1b':
			n := sgrLen(s[i:])
			if n == 0 {
				return false
			}
			i += n
			continue
		case c == '\n', c == '\t' && tabs:
		case c < ' ', c == '\x7f':
			return false
		case c >= utf8.RuneSelf:
			r, size := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError || r <= '\u009f' {
				return false
			}
			i += size
			continue
		}
		i++
	}
	return true
}

// sgrLen returns the length of the SGR sequence (ESC [ params m) at the start of
// s, or 0 when s does not open with one. Only digits and the ; and : separators
// may sit between the brackets, so a private or intermediate-byte CSI ending in m
// (a keyboard-mode switch, say) is not mistaken for styling.
func sgrLen(s string) int {
	if len(s) < 3 || s[0] != '\x1b' || s[1] != '[' {
		return 0
	}
	for i := 2; i < len(s); i++ {
		switch c := s[i]; {
		case c == 'm':
			return i + 1
		case c >= '0' && c <= '9', c == ';', c == ':':
		default:
			return 0
		}
	}
	return 0
}

// Place positions content within a width×height box at the given alignment.
func Place(width, height int, hPos, vPos lipgloss.Position, content string) string {
	return lipgloss.Place(width, height, hPos, vPos, content)
}

// Center places content in the middle of a width×height box.
func Center(width, height int, content string) string {
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, content)
}

// Dim recolors a rendered block in a single color, dropping the styling it
// already carries. It pushes a background behind a popup that covers most of the
// screen: the layout stays legible as context but flattens to one recessive
// color, so the eye goes to the popup. Only escape sequences are removed, so
// every line keeps its display width and still composites under Overlay.
func Dim(view string, c lipgloss.Color) string {
	style := lipgloss.NewStyle().Foreground(c)
	lines := strings.Split(view, "\n")
	for i, ln := range lines {
		lines[i] = style.Render(ansi.Strip(ln))
	}
	return strings.Join(lines, "\n")
}

// Overlay composites fg on top of bg with fg's top-left corner at (x, y). It is
// ANSI-aware: the background is sliced by visible column (preserving styling
// outside fg), so it composites correctly over a styled layout. The background
// styling directly beneath fg is replaced by fg, which is assumed to be opaque.
func Overlay(bg, fg string, x, y int) string {
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	bgLines := strings.Split(bg, "\n")
	fgLines := strings.Split(fg, "\n")
	for i, fgLine := range fgLines {
		row := y + i
		if row >= len(bgLines) {
			break
		}
		bgLines[row] = overlayLine(bgLines[row], fgLine, x)
	}
	return strings.Join(bgLines, "\n")
}

// overlayLine splices fg into bg starting at visible column x, padding bg with
// spaces when it is shorter than x. Slicing is done by display width and
// preserves ANSI styling on the exposed parts of the background; a reset is
// inserted around a styled segment so its color never bleeds into its neighbor.
func overlayLine(bg, fg string, x int) string {
	fgWidth := ansi.StringWidth(fg)
	bgWidth := ansi.StringWidth(bg)

	left := ansi.Cut(bg, 0, x)
	if lw := ansi.StringWidth(left); lw < x {
		left += strings.Repeat(" ", x-lw)
	}

	var right string
	if end := x + fgWidth; end < bgWidth {
		right = ansi.Cut(bg, end, bgWidth)
	}

	var b strings.Builder
	b.WriteString(left)
	if hasANSI(left) {
		b.WriteString(resetSeq)
	}
	b.WriteString(fg)
	if hasANSI(fg) {
		b.WriteString(resetSeq)
	}
	b.WriteString(right)
	return b.String()
}

func hasANSI(s string) bool { return strings.Contains(s, "\x1b") }
