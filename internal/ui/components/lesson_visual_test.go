package components

import (
	"regexp"
	"strings"
	"testing"

	"github.com/BrandonDedolph/euchre/internal/engine"
	"github.com/BrandonDedolph/euchre/internal/tutorial"
)

var ansiCodes = regexp.MustCompile("\x1b\\[[0-9;]*m")

func plain(s string) string { return ansiCodes.ReplaceAllString(s, "") }

func TestComparisonSplitsAtLeftCount(t *testing.T) {
	c := func(s engine.Suit, r engine.Rank) engine.Card { return engine.Card{Suit: s, Rank: r} }
	left := []engine.Card{c(engine.Hearts, engine.Ace), c(engine.Hearts, engine.King), c(engine.Hearts, engine.Queen)}
	right := []engine.Card{c(engine.Spades, engine.Ace), c(engine.Spades, engine.King)}

	split := func(el *tutorial.VisualElement) (l, r int) {
		for _, line := range strings.Split(plain(NewLessonVisualView(el, 60, 10).Render()), "\n") {
			if a, b, ok := strings.Cut(line, "vs"); ok {
				return strings.Count(a, "│") / 2, strings.Count(b, "│") / 2
			}
		}
		t.Fatal("no vs row")
		return
	}

	if l, r := split(tutorial.NewCardComparisonVisual(left, right, "L", "R", engine.NoSuit)); l != 3 || r != 2 {
		t.Errorf("3 vs 2 rendered as %d vs %d", l, r)
	}
	// Hand-written elements carry no count and split evenly.
	bare := &tutorial.VisualElement{Type: tutorial.VisualCardComparison, Cards: right}
	if l, r := split(bare); l != 1 || r != 1 {
		t.Errorf("1 vs 1 rendered as %d vs %d", l, r)
	}
}

// The 9♣ is the zero engine.Card, and every nine has the zero Rank; neither may
// be mistaken for an empty seat.
func TestNinesAreNotEmptySeats(t *testing.T) {
	nineClubs := engine.Card{Suit: engine.Clubs, Rank: engine.Nine}

	static := &tutorial.VisualElement{Type: tutorial.VisualTrickDemo, Cards: []engine.Card{
		nineClubs, {Suit: engine.Clubs, Rank: engine.Ten}, {Suit: engine.Clubs, Rank: engine.Ace}, {Suit: engine.Clubs, Rank: engine.King},
	}}
	if got := strings.Count(plain(NewLessonVisualView(static, 60, 10).Render()), "┌"); got != 4 {
		t.Errorf("static trick shows %d cards, want 4", got)
	}

	seq := tutorial.NewTrickDemoVisual([]tutorial.SequenceStep{
		{Action: tutorial.ActionPlay, PlayerIdx: 2, Card: nineClubs},
	}, engine.NoSuit)
	if got := strings.Count(plain(NewLessonVisualView(seq, 60, 10).Render()), "┌"); got != 1 {
		t.Errorf("sequence shows %d cards, want only the one played", got)
	}

	demo := NewDemoTableView(80, 30)
	demo.SetTrickCard(0, nineClubs)
	if got := strings.Count(plain(demo.Render()), "┌"); got != 1 {
		t.Errorf("demo table shows %d cards, want 1", got)
	}
}

func TestSuitSelectorMarksSelectionWithoutColor(t *testing.T) {
	s := NewSuitSelector(engine.Diamonds)
	before := plain(s.Render())
	if !strings.Contains(before, "[♠ Spades]") {
		t.Errorf("selection not marked in %q", before)
	}
	s.MoveRight()
	after := plain(s.Render())
	if !strings.Contains(after, "[♥ Hearts]") || strings.Count(after, "[") != 1 {
		t.Errorf("selection not moved in %q", after)
	}
	if len([]rune(before)) != len([]rune(after)) {
		t.Error("moving the selection changed the row's width")
	}
}
