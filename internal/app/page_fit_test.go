package app

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/BrandonDedolph/euchre/internal/ui/theme"
)

var ansiCodes = regexp.MustCompile("\x1b\\[[0-9;]*m")

func plain(s string) string { return ansiCodes.ReplaceAllString(s, "") }

func press(m tea.Model, keys ...string) tea.Cmd {
	named := map[string]tea.KeyType{
		"enter": tea.KeyEnter, "right": tea.KeyRight, "left": tea.KeyLeft,
		"up": tea.KeyUp, "down": tea.KeyDown, "pgdown": tea.KeyPgDown,
	}
	var cmd tea.Cmd
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		if typ, ok := named[k]; ok {
			msg = tea.KeyMsg{Type: typ}
		}
		_, cmd = m.Update(msg)
	}
	return cmd
}

// visitPages walks every non-gameplay page at one terminal size.
func visitPages(w, h int, visit func(name string, m tea.Model)) {
	size := tea.WindowSizeMsg{Width: w, Height: h}

	menu := NewMainMenu()
	menu.Update(size)
	for range menu.menu.Items {
		visit(fmt.Sprintf("main menu item %d", menu.menu.Selected), menu)
		press(menu, "down")
	}

	setup := NewGameSetup()
	setup.Update(size)
	for range setup.menu.Items {
		visit(fmt.Sprintf("setup item %d", setup.menu.Selected), setup)
		press(setup, "down")
	}

	ref := NewQuickReference()
	ref.Update(size)
	for tab := Tab(0); tab < TabCount; tab++ {
		visit("quick reference "+tab.String(), ref)
		press(ref, "right")
	}

	lj := NewLearningJourney()
	lj.Update(size)
	visit("journey welcome", lj)
	press(lj, "enter")
	for lj.phase == PhaseLessonContent {
		visit(fmt.Sprintf("lesson %d.%d", lj.currentLesson+1, lj.currentSection+1), lj)
		press(lj, "right")
	}
	visit("journey completion", lj)
}

// assertFits checks the view fills the terminal exactly and never exceeds it.
// Bubble Tea cuts the top off taller views, so one extra row hides the title.
func assertFits(t *testing.T, name, view string, w, h int) {
	t.Helper()
	if got := lipgloss.Height(view); got != h {
		t.Errorf("%s at %dx%d: height %d", name, w, h, got)
	}
	if got := lipgloss.Width(view); got > w {
		t.Errorf("%s at %dx%d: width %d", name, w, h, got)
	}
}

func TestPagesFitTerminal(t *testing.T) {
	for _, s := range [][2]int{{80, 24}, {60, 20}, {100, 30}, {120, 40}, {200, 50}, {40, 12}, {10, 5}} {
		visitPages(s[0], s[1], func(name string, m tea.Model) {
			assertFits(t, name, m.View(), s[0], s[1])
		})
	}
}

// scrollState returns the current offset and limit of a scrollable page.
func scrollState(m tea.Model) (offset, limit int, ok bool) {
	switch m := m.(type) {
	case *QuickReference:
		return m.scroll, m.maxScroll(), true
	case *LearningJourney:
		return m.scroll, m.maxScroll(), true
	}
	return 0, 0, false
}

// TestPagesScrollToEverything checks that at 80x24 and 60x20 every page starts
// at the top, says when there is more, clamps at both ends, and that the
// scrolled windows together show every line the page has when given ample room.
func TestPagesScrollToEverything(t *testing.T) {
	scrolled := 0
	for _, s := range [][2]int{{80, 24}, {60, 20}} {
		full := map[string]string{}
		visitPages(s[0], 200, func(name string, m tea.Model) { full[name] = plain(m.View()) })

		visitPages(s[0], s[1], func(name string, m tea.Model) {
			offset, limit, ok := scrollState(m)
			if !ok {
				return
			}
			if offset != 0 {
				t.Errorf("%s: opens at offset %d", name, offset)
			}
			view := plain(m.View())
			if more := strings.Contains(view, "more below"); more != (limit > 0) {
				t.Errorf("%s: more-below hint = %v with limit %d", name, more, limit)
			}
			if strings.Contains(view, "more above") {
				t.Errorf("%s: more-above hint at the top", name)
			}

			seen := view
			for i := 0; i < limit+5; i++ { // deliberately overshoots
				press(m, "down")
				seen += "\n" + plain(m.View())
			}
			if got, _, _ := scrollState(m); got != limit {
				t.Errorf("%s: offset %d after overscrolling, want %d", name, got, limit)
			}
			if limit > 0 {
				scrolled++
				if end := plain(m.View()); strings.Contains(end, "more below") || !strings.Contains(end, "more above") {
					t.Errorf("%s: wrong hints at the bottom", name)
				}
			}
			// The welcome page drops its decorative cards on short terminals.
			if name != "journey welcome" {
				for _, line := range strings.Split(full[name], "\n") {
					if text := strings.Trim(line, " │"); text != "" && !strings.Contains(text, "•") && !strings.Contains(seen, text) {
						t.Errorf("%s at %dx%d: never shows %q", name, s[0], s[1], text)
					}
				}
			}
			// One press must move straight back: overscroll may not accumulate.
			press(m, "up")
			if got, _, _ := scrollState(m); got != max(limit-1, 0) {
				t.Errorf("%s: offset %d after one up from the end", name, got)
			}
		})
	}
	if scrolled == 0 {
		t.Fatal("no page scrolled; the test is not exercising scrolling")
	}
}

func TestResizeClampsScroll(t *testing.T) {
	q := NewQuickReference()
	q.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	press(q, "4", "pgdown", "pgdown", "pgdown")
	if q.scroll == 0 {
		t.Fatal("Bidding tab did not scroll at 80x24")
	}
	q.Update(tea.WindowSizeMsg{Width: 80, Height: 60})
	if q.scroll != 0 {
		t.Errorf("scroll = %d after growing to fit, want 0", q.scroll)
	}
}

func TestActiveTabMarkedWithoutColor(t *testing.T) {
	q := NewQuickReference()
	press(q, "3")
	view := plain(q.View())
	if !strings.Contains(view, "[ 3. Scoring ]") || strings.Contains(view, "[ 1.") {
		t.Error("only the active tab should be bracketed")
	}
}

func TestScoringTabFullyVisibleAt80x24(t *testing.T) {
	q := NewQuickReference()
	q.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	press(q, "3")
	view := plain(q.View())
	for _, want := range []string{"Making Team", "Defending Team", "defending alone", "First team to 10"} {
		if !strings.Contains(view, want) {
			t.Errorf("scoring tab is missing %q", want)
		}
	}
}

// TestCompletionEnterStartsPlaying: Enter must do what the page's only button says.
func TestCompletionEnterStartsPlaying(t *testing.T) {
	lj := NewLearningJourney()
	lj.phase = PhaseCompletion
	cmd := press(lj, "enter")
	if cmd == nil {
		t.Fatal("Enter did nothing")
	}
	if msg, ok := cmd().(NavigateMsg); !ok || msg.Screen != ScreenGameSetup {
		t.Errorf("Enter on Start Playing led to %+v", cmd())
	}
}

// TestSetupRowsAllAct: every row must do something when selected.
func TestSetupRowsAllAct(t *testing.T) {
	for i := range NewGameSetup().menu.Items {
		g := NewGameSetup()
		g.menu.Selected = i
		before := g.menu.Items[i].Label
		if _, cmd := g.handleSelect(); cmd == nil && g.menu.Items[i].Label == before {
			t.Errorf("row %q does nothing", before)
		}
	}
}

func TestNewPlayingOpensGame(t *testing.T) {
	a := NewPlaying()
	if _, ok := a.screenModels[a.currentScreen].(*GamePlay); !ok || a.currentScreen != ScreenGamePlay {
		t.Fatal("NewPlaying did not open the game screen")
	}
	if a.Init() == nil {
		t.Error("Init returned no command, so the deal would never start")
	}
}

// TestBodyTextAdaptsToBackground: these styles sit on the terminal background,
// so a single fixed color would vanish on either light or dark terminals.
func TestBodyTextAdaptsToBackground(t *testing.T) {
	for name, style := range map[string]lipgloss.Style{
		"MenuItem": theme.Current.MenuItem, "LessonText": theme.Current.LessonText,
	} {
		if _, ok := style.GetForeground().(lipgloss.AdaptiveColor); !ok {
			t.Errorf("%s has a fixed foreground %v", name, style.GetForeground())
		}
	}
}
