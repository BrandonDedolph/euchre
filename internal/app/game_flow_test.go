package app

import (
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/BrandonDedolph/euchre/internal/ai"
	"github.com/BrandonDedolph/euchre/internal/engine"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// flowSim drives the real App on a virtual clock: timers are queued with their
// due time instead of sleeping, so whole games run in milliseconds and key
// presses can land at any moment between them.
type flowSim struct {
	t     *testing.T
	app   *App
	now   time.Duration
	queue []dueMsg
	w, h  int

	frames int
}

type dueMsg struct {
	at  time.Duration
	msg tea.Msg
}

type delayed struct {
	d   time.Duration
	msg tea.Msg
}

// Tests seat the human as first dealer unless they say otherwise.
func init() { firstDealer = func() int { return 0 } }

func newFlowSim(t *testing.T, s GameSettings, w, h int) *flowSim {
	t.Helper()
	old := tick
	tick = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		return func() tea.Msg { return delayed{d, fn(time.Time{})} }
	}
	t.Cleanup(func() { tick = old })
	sim := &flowSim{t: t, app: New(), w: w, h: h}
	sim.send(tea.WindowSizeMsg{Width: w, Height: h})
	sim.send(NavigateMsg{Screen: ScreenGamePlay, Data: s})
	return sim
}

func (s *flowSim) game() *GamePlay { return s.app.screenModels[ScreenGamePlay].(*GamePlay) }

func (s *flowSim) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch m := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range m {
			s.run(c)
		}
	case delayed:
		s.queue = append(s.queue, dueMsg{s.now + m.d, m.msg})
	default:
		s.send(m)
	}
}

// send delivers one message and checks the invariants that must hold across it.
func (s *flowSim) send(msg tea.Msg) {
	s.t.Helper()
	g, _ := s.app.screenModels[ScreenGamePlay].(*GamePlay)
	var before string
	var round *engine.Round
	reviewing := false
	if g != nil {
		before, round = engineState(g), g.game.Round()
		reviewing = g.waitingForTrickAck || g.waitingForRoundAck || g.isShuffling || g.isDealing || g.cardFlipFrames > 0
	}
	_, cmd := s.app.Update(msg)
	if after, ok := s.app.screenModels[ScreenGamePlay].(*GamePlay); ok && after == g {
		if after.game.Round() != round {
			if !round.IsComplete() {
				s.t.Fatalf("a round in progress was thrown away by %T", msg)
			}
		} else if reviewing && engineState(g) != before {
			s.t.Fatalf("the game moved on during a review or deal, on %T", msg)
		}
	}
	// Rendering dominates the run time, so check a sample of the frames.
	s.frames++
	if s.app.currentScreen == ScreenGamePlay && s.frames%23 == 0 {
		view := s.app.View()
		if w, h := lipgloss.Width(view), lipgloss.Height(view); w > s.w || h > s.h {
			s.t.Fatalf("view is %dx%d on a %dx%d terminal (phase %v)", w, h, s.w, s.h, s.game().game.Phase())
		}
	}
	s.run(cmd)
}

func engineState(g *GamePlay) string {
	r := g.game.Round()
	return fmt.Sprint(g.game.Phase(), g.game.CurrentPlayer(), len(r.TrickHistory()), len(r.CurrentTrick()))
}

// advance delivers every timer due within d.
func (s *flowSim) advance(d time.Duration) {
	end := s.now + d
	for {
		next := -1
		for i, q := range s.queue {
			if q.at <= end && (next < 0 || q.at < s.queue[next].at) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		q := s.queue[next]
		s.queue = append(s.queue[:next], s.queue[next+1:]...)
		s.now = q.at
		s.send(q.msg)
	}
	s.now = end
}

func keyMsg(k string) tea.KeyMsg {
	switch k {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

// TestFullGames plays complete games across rule options, terminal sizes and
// player speeds, including keys pressed at arbitrary moments.
func TestFullGames(t *testing.T) {
	sizes := [][2]int{{80, 24}, {64, 23}, {100, 30}, {88, 41}, {100, 40}, {120, 40}, {120, 50}}
	keys := []string{"enter", "enter", "enter", "p", "a", "right", "h", "c", "d", "s", "y", "n", "?"}
	for p, pace := range []time.Duration{60, 250, 700, 2500} {
		for i, size := range sizes {
			// Rotate the rule combinations so each is met at several paces and
			// sizes without playing the full cross product.
			for _, opts := range []int{(p*3 + i) % 8} {
				settings := GameSettings{Variant: "Standard", Difficulty: ai.Difficulty(i % 3),
					StickTheDealer: opts&1 != 0, DefendAlone: opts&2 != 0, Tutorial: opts&4 != 0 && size[0] >= 80}
				name := fmt.Sprintf("%dms/%dx%d/opts%d", pace, size[0], size[1], opts)
				t.Run(name, func(t *testing.T) {
					firstDealer = func() int { return i % 4 }
					defer func() { firstDealer = func() int { return 0 } }()
					rng := rand.New(rand.NewSource(int64(i*8 + opts)))
					s := newFlowSim(t, settings, size[0], size[1])
					g := s.game()
					for step := 0; ; step++ {
						if step > 20000 {
							t.Fatalf("game stalled: phase %v player %d message %q", g.game.Phase(), g.game.CurrentPlayer(), g.message)
						}
						s.advance(pace * time.Millisecond)
						if g.game.IsOver() && g.waitingForRoundAck {
							break
						}
						s.send(keyMsg(keys[rng.Intn(len(keys))]))
					}
				})
			}
		}
	}
}

// untilHumanTurn runs timers (acknowledging nothing) until the human may act.
func (s *flowSim) untilHumanTurn() {
	s.t.Helper()
	for i := 0; i < 5000 && !s.game().acceptsInput(); i++ {
		s.advance(20 * time.Millisecond)
	}
	if !s.game().acceptsInput() {
		s.t.Fatal("human never got a turn")
	}
}

// TestKeysIgnoredDuringShuffle ensures trump can't be ordered on unseen cards.
func TestKeysIgnoredDuringShuffle(t *testing.T) {
	s := newFlowSim(t, GameSettings{Variant: "Standard"}, 100, 45)
	g := s.game()
	for !g.humanToAct() { // make the human first to bid
		if err := g.game.ApplyAction(engine.PassAction{PlayerIdx: g.game.CurrentPlayer()}); err != nil {
			t.Fatal(err)
		}
	}
	s.send(keyMsg("enter"))
	if g.game.Phase() != engine.PhaseBidRound1 {
		t.Error("Enter during the shuffle ordered up trump")
	}
	s.untilHumanTurn()
	s.send(keyMsg("enter"))
	if g.game.Phase() == engine.PhaseBidRound1 {
		t.Error("Enter should order up once the deal has finished")
	}
}

// TestOldGameTimersIgnored ensures quitting mid-bid can't drive the next game.
func TestOldGameTimersIgnored(t *testing.T) {
	s := newFlowSim(t, GameSettings{Variant: "Standard"}, 100, 45)
	s.advance(4500 * time.Millisecond) // into the AI bidding
	s.send(keyMsg("esc"))
	s.send(NavigateMsg{Screen: ScreenGamePlay, Data: GameSettings{Variant: "Standard"}})
	fresh := s.game()
	start := engineState(fresh)
	s.advance(1500 * time.Millisecond)
	if !fresh.isShuffling || engineState(fresh) != start {
		t.Error("a timer from the abandoned game advanced the new one")
	}
}

// TestCursorKeptOnceTurnStarts ensures a late timer can't move the selection
// back after the player has chosen a card.
func TestCursorKeptOnceTurnStarts(t *testing.T) {
	s := newFlowSim(t, GameSettings{Variant: "Standard"}, 100, 45)
	g := s.game()
	s.untilHumanTurn()
	s.send(keyMsg("enter")) // human dealer orders up and must discard
	if g.game.Phase() != engine.PhaseDiscard {
		if g.game.Phase() != engine.PhasePlay {
			t.Skip("another seat called first")
		}
		s.untilHumanTurn()
	}
	s.send(keyMsg("right"))
	want := g.selectedCard
	s.advance(3 * time.Second)
	if g.selectedCard != want {
		t.Errorf("cursor moved from %d to %d on its own", want, g.selectedCard)
	}
}

// TestNoticeExpires ensures a temporary message never replaces the real status.
func TestNoticeExpires(t *testing.T) {
	s := newFlowSim(t, GameSettings{Variant: "Standard"}, 100, 45)
	g := s.game()
	g.message = "real status"
	s.runCmd(g.showTempMessage("first"))
	s.runCmd(g.showTempMessage("second"))
	if g.notice != "second" || g.message != "real status" {
		t.Fatalf("notice %q message %q", g.notice, g.message)
	}
	s.advance(1100 * time.Millisecond)
	if g.notice != "" {
		t.Errorf("notice %q should have expired", g.notice)
	}
}

func (s *flowSim) runCmd(_ tea.Model, cmd tea.Cmd) { s.run(cmd) }

// TestRoundReviewShowsFinishedRound ensures the dealer and round number on the
// result screen belong to the round just played.
func TestRoundReviewShowsFinishedRound(t *testing.T) {
	s := newFlowSim(t, GameSettings{Variant: "Standard", StickTheDealer: true}, 100, 45)
	g := s.game()
	dealer := g.game.Dealer()
	for i := 0; i < 5000 && !g.waitingForRoundAck; i++ {
		s.advance(200 * time.Millisecond)
		if !g.waitingForRoundAck {
			s.send(keyMsg("enter"))
		}
	}
	if !g.waitingForRoundAck {
		t.Fatal("round never finished")
	}
	if g.tableView.Dealer != dealer || g.tableView.RoundNumber != 1 {
		t.Errorf("review shows dealer %d round %d, want dealer %d round 1", g.tableView.Dealer, g.tableView.RoundNumber, dealer)
	}
	if g.scoreAnimFrames == 0 {
		t.Error("score change should still be highlighted when the result appears")
	}
}

// TestStuckDealerIsToldToCall covers the dealer who may not pass.
func TestStuckDealerIsToldToCall(t *testing.T) {
	g := newGamePlay(rulesFromVariant(variantFromSettings(GameSettings{StickTheDealer: true})), false, ai.DifficultyMedium)
	g.isShuffling, g.width, g.height = false, 100, 45
	passToHumanRound2(t, g)
	if !g.mustCall() {
		t.Fatal("human dealer should be stuck")
	}
	g.handleKeyPress(keyMsg("p"))
	if g.game.Phase() != engine.PhaseBidRound2 || g.notice == "" {
		t.Error("passing should be refused with an explanation")
	}
}

// TestTrickWinnerLabelShown ensures the "won" label reaches the table as soon as
// the finished trick is up for review.
func TestTrickWinnerLabelShown(t *testing.T) {
	g := renderableGamePlay(t, false, 100, 45)
	g.Update(trickDoneMsg{result: engine.TrickResult{Winner: 1, Cards: fourPlayedCards()}})
	if got := g.tableView.PlayerActions; got != [4]string{"", "won", "", ""} {
		t.Errorf("seat labels = %q, want only West's to say won", got)
	}
}
