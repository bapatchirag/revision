package layout_test

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/bapatchirag/revision/internal/tui/layout"
)

// TestMain forces a color profile so styled backgrounds actually emit ANSI,
// letting the overlay's ANSI-awareness be exercised. Plain-string tests are
// unaffected: escapes only appear where a style is rendered.
func TestMain(m *testing.M) {
	lipgloss.SetColorProfile(termenv.ANSI)
	os.Exit(m.Run())
}

func TestOverlaySplicesForeground(t *testing.T) {
	bg := "aaaa\nbbbb\ncccc"
	got := layout.Overlay(bg, "XX", 1, 1)
	want := "aaaa\nbXXb\ncccc"
	if got != want {
		t.Errorf("Overlay = %q, want %q", got, want)
	}
}

func TestOverlayPadsShortBackground(t *testing.T) {
	got := layout.Overlay("ab", "Z", 4, 0)
	if got != "ab  Z" {
		t.Errorf("Overlay = %q, want %q", got, "ab  Z")
	}
}

func TestOverlayIgnoresRowsPastBackground(t *testing.T) {
	got := layout.Overlay("row0", "a\nb\nc", 0, 2)
	if got != "row0" {
		t.Errorf("Overlay = %q, want unchanged background", got)
	}
}

func TestOverlayClampsNegativeOrigin(t *testing.T) {
	// A popup asked for above or left of the background lands at its corner
	// rather than off it.
	got := layout.Overlay("aaaa\nbbbb", "XX", -3, -2)
	if want := "XXaa\nbbbb"; got != want {
		t.Errorf("Overlay = %q, want %q", got, want)
	}
}

func TestPlaceFillsTheBox(t *testing.T) {
	got := layout.Place(9, 3, lipgloss.Right, lipgloss.Bottom, "x")
	if lipgloss.Width(got) != 9 {
		t.Errorf("Place width = %d, want 9", lipgloss.Width(got))
	}
	lines := strings.Split(got, "\n")
	if len(lines) != 3 {
		t.Fatalf("Place height = %d, want 3", len(lines))
	}
	if last := lines[2]; !strings.HasSuffix(last, "x") {
		t.Errorf("bottom-right placement put the content at %q", last)
	}
}

func TestOverlayPreservesStyledBackground(t *testing.T) {
	// A styled background (green on both sides of where the popup lands) must
	// keep its visible text intact and stay ANSI-aware: slicing by display
	// column, not by byte, so the escape codes are not counted as width.
	green := lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	bg := green.Render("aaaaaaaa") // 8 visible cells wrapped in SGR codes
	got := layout.Overlay(bg, "XX", 3, 0)

	if stripped := ansi.Strip(got); stripped != "aaaXXaaa" {
		t.Errorf("visible overlay = %q, want %q", stripped, "aaaXXaaa")
	}
	if !strings.Contains(got, "\x1b[") {
		t.Error("expected the styled background to retain ANSI escape codes")
	}
}

func TestCenterDimensions(t *testing.T) {
	got := layout.Center(10, 3, "x")
	if lipgloss.Width(got) != 10 {
		t.Errorf("Center width = %d, want 10", lipgloss.Width(got))
	}
	if h := strings.Count(got, "\n") + 1; h != 3 {
		t.Errorf("Center height = %d, want 3", h)
	}
}

func TestDimFlattensStylingAndKeepsWidth(t *testing.T) {
	red := lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	green := lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	view := red.Render("alpha") + " " + green.Render("beta") + "\nplain"

	got := layout.Dim(view, lipgloss.Color("8"))
	if plain := ansi.Strip(got); plain != "alpha beta\nplain" {
		t.Errorf("Dim changed the text to %q", plain)
	}
	for i, ln := range strings.Split(got, "\n") {
		if want := ansi.StringWidth(strings.Split(view, "\n")[i]); ansi.StringWidth(ln) != want {
			t.Errorf("line %d is %d cells wide, want %d — Overlay needs the width preserved", i, ansi.StringWidth(ln), want)
		}
	}
	// Every line ends up in the one color, so nothing keeps its original styling.
	if strings.Contains(got, red.Render("alpha")) || strings.Contains(got, green.Render("beta")) {
		t.Errorf("Dim should drop the styling it found, got %q", got)
	}
	if !strings.Contains(got, "\x1b[") {
		t.Errorf("Dim should render in the given color, got %q", got)
	}
}

func TestDisplayTextKeepsStylingAndShowsControls(t *testing.T) {
	red := "\x1b[31m"
	got := layout.DisplayText(red + "a\fb\x1b[2J\x1b[>4;2m\tc\n" + "\x1b[0m")
	want := red + "a\u240cb\u241b[2J\u241b[>4;2m\tc\n\x1b[0m"
	if got != want {
		t.Errorf("DisplayText = %q, want %q", got, want)
	}
}

func TestTerminalSafeDropsEverythingButTextAndSGR(t *testing.T) {
	clean := "\x1b[38;5;238mab\x1b[0m\ncd"
	if got := layout.TerminalSafe(clean); got != clean {
		t.Errorf("a clean frame changed: %q", got)
	}
	frame := "\x1b[31ma\fb\x1b[2J\x1b]0;title\x07\tc\u0085d\x1b[0m\ne\rf"
	got := layout.TerminalSafe(frame)
	if want := "\x1b[31mabcd\x1b[0m\nef"; got != want {
		t.Errorf("TerminalSafe = %q, want %q", got, want)
	}
	for i, ln := range strings.Split(got, "\n") {
		if w, was := ansi.StringWidth(ln), ansi.StringWidth(strings.Split(frame, "\n")[i]); w != was {
			t.Errorf("line %d width %d, laid out at %d", i, w, was)
		}
	}
}
