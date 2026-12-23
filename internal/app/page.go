package app

import (
	"strings"

	"github.com/BrandonDedolph/euchre/internal/ui/theme"
	"github.com/charmbracelet/lipgloss"
)

// Fallback terminal size, used until the first WindowSizeMsg arrives.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// screenSize substitutes the fallback size for unset dimensions.
func screenSize(width, height int) (int, int) {
	if width <= 0 {
		width = defaultWidth
	}
	if height <= 0 {
		height = defaultHeight
	}
	return width, height
}

// clip hard-limits a rendered view to the terminal. Bubble Tea drops the TOP
// rows of a view that is too tall, so anything oversized must be cut here.
func clip(s string, width, height int) string {
	return lipgloss.NewStyle().MaxWidth(width).MaxHeight(height).Render(s)
}

// framedScreen centers the first variant that fits inside the bordered screen
// frame. Variants are ordered from roomiest to most compact; the last one is
// used (clipped) when nothing fits.
func framedScreen(width, height int, variants ...string) string {
	innerW, innerH := max(width-2, 1), max(height-2, 1)
	content := variants[len(variants)-1]
	for _, v := range variants {
		if lipgloss.Width(v) <= innerW && lipgloss.Height(v) <= innerH {
			content = v
			break
		}
	}
	content = lipgloss.Place(innerW, innerH, lipgloss.Center, lipgloss.Center, clip(content, innerW, innerH))
	return clip(theme.Current.ScreenBorder.Render(content), width, height)
}

// pageScreen lays out a header, a top-anchored body and a footer over the whole
// terminal. Top-anchoring keeps the body from jumping between pages of
// different heights; the footer always stays on the last row.
func pageScreen(width, height int, header, body, footer string) string {
	center := func(s string) string { return lipgloss.PlaceHorizontal(width, lipgloss.Center, s) }
	bodyHeight := max(height-lipgloss.Height(header)-lipgloss.Height(footer), 1)
	body = lipgloss.Place(width, bodyHeight, lipgloss.Center, lipgloss.Top, clip(body, width, bodyHeight))
	return clip(center(header)+"\n"+body+"\n"+center(footer), width, height)
}

// clampScroll limits a scroll offset to [0, maxOffset].
func clampScroll(offset, maxOffset int) int {
	return max(0, min(offset, maxOffset))
}

// scrollDelta maps the shared scrolling keys to a line delta (0 = not a
// scrolling key).
func scrollDelta(key string) int {
	const page = 8
	switch key {
	case "up", "k":
		return -1
	case "down", "j":
		return 1
	case "pgup":
		return -page
	case "pgdown":
		return page
	}
	return 0
}

// fitScroll shows as much of content as fits in rows. Content that fits is
// returned whole with an empty hint. Otherwise it returns the window at offset,
// a one-row hint saying where the rest is (window + hint fill exactly rows), and
// the largest useful offset.
func fitScroll(content string, rows, offset int) (window, hint string, maxOffset int) {
	if lipgloss.Height(content) <= rows {
		return content, "", 0
	}
	// Equalize line widths so the surrounding box keeps its size while scrolling.
	content = lipgloss.PlaceHorizontal(lipgloss.Width(content), lipgloss.Left, content)
	lines := strings.Split(content, "\n")
	visible := max(rows-1, 1)
	maxOffset = len(lines) - visible
	offset = clampScroll(offset, maxOffset)

	above, below := "▲ more above", "▼ more below"
	if offset == 0 {
		above = strings.Repeat(" ", lipgloss.Width(above))
	}
	if offset == maxOffset {
		below = strings.Repeat(" ", lipgloss.Width(below))
	}
	hint = theme.Current.Accent.Render(above + "   " + below)
	return strings.Join(lines[offset:offset+visible], "\n"), hint, maxOffset
}
