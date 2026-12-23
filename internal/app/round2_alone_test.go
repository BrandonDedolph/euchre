package app

import (
	"strings"
	"testing"

	"github.com/BrandonDedolph/euchre/internal/engine"
	tea "github.com/charmbracelet/bubbletea"
)

// passToHumanRound2 passes every bid until the human must act in round 2.
func passToHumanRound2(t *testing.T, g *GamePlay) {
	t.Helper()
	for i := 0; i < 8; i++ {
		if g.game.Phase() == engine.PhaseBidRound2 && g.game.CurrentPlayer() == g.humanPlayer {
			g.updateTableView()
			return
		}
		if err := g.game.ApplyAction(engine.PassAction{PlayerIdx: g.game.CurrentPlayer()}); err != nil {
			t.Fatalf("pass: %v", err)
		}
	}
	t.Fatal("never reached the human's round-2 bid")
}

// TestCallAloneInRound2 checks "a" calls the highlighted suit alone, both
// immediately and after moving the selector.
func TestCallAloneInRound2(t *testing.T) {
	for _, moves := range []int{0, 1, 2} {
		g := renderableGamePlay(t, false, fullLayoutWidth, 40)
		passToHumanRound2(t, g)

		if g.suitSelector == nil {
			t.Fatal("suit selector must be visible before the first keypress")
		}
		for i := 0; i < moves; i++ {
			g.handleKeyPress(tea.KeyMsg{Type: tea.KeyRight})
		}
		want := g.suitSelector.SelectedSuit()

		g.handleKeyPress(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})

		round := g.game.Round()
		if !round.IsAlone() || round.Maker() != g.humanPlayer || g.game.Trump() != want {
			t.Errorf("moves=%d: alone=%v maker=%d trump=%v, want human alone in %v",
				moves, round.IsAlone(), round.Maker(), g.game.Trump(), want)
		}
		if g.game.Phase() != engine.PhasePlay {
			t.Errorf("moves=%d: phase = %v, want play", moves, g.game.Phase())
		}
		if !strings.Contains(g.message, "alone") {
			t.Errorf("moves=%d: message %q should mention going alone", moves, g.message)
		}
	}
}

// TestSuitSelectorClearedAfterPass guards against the turned-down suit from one
// hand staying excluded in the next.
func TestSuitSelectorClearedAfterPass(t *testing.T) {
	g := renderableGamePlay(t, false, fullLayoutWidth, 40)
	passToHumanRound2(t, g)
	g.handleKeyPress(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	if g.suitSelector != nil {
		t.Error("suit selector should be cleared once the human passes")
	}
}
