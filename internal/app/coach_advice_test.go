package app

import (
	"strings"
	"testing"

	"github.com/BrandonDedolph/euchre/internal/ai/rule_based"
	"github.com/BrandonDedolph/euchre/internal/engine"
	"github.com/BrandonDedolph/euchre/internal/tutorial"
	"github.com/charmbracelet/lipgloss"
)

// The coach must not claim the player is out of side cards when they aren't.
func TestPlayTip_KeepsTrumpWhenPartnerIsWinning(t *testing.T) {
	trump := engine.Hearts
	hand := []engine.Card{card(engine.Hearts, engine.Nine), card(engine.Clubs, engine.Nine), card(engine.Diamonds, engine.King)}
	trick := newTrick(trump,
		engine.PlayedCard{Player: 2, Card: card(engine.Spades, engine.Ace)},
		engine.PlayedCard{Player: 3, Card: card(engine.Spades, engine.Ten)})

	pick := rule_based.NewPlayStrategy().SelectPlay(hand, trick, 0, trump)
	tip := playTipText(pick, trump, trick, 0, testNames, makerContext{}, hand...)
	if pick.IsTrump(trump) || !strings.Contains(tip, "save your trump") {
		t.Errorf("pick %s, tip %q", pick, tip)
	}
	if over := playTipText(hand[0], trump, trick, 0, testNames, makerContext{}, hand...); strings.Contains(over, "only trump") {
		t.Errorf("player holds side cards: %q", over)
	}
}

func TestStakeClue_MarchOnlyWhilePossible(t *testing.T) {
	if got := (makerContext{isMaker: true, myTricks: 3, theirTricks: 1}).stakeClue(); got != "" {
		t.Errorf("the march is already lost: %q", got)
	}
}

func TestPlayTip_NoUrgingWhenNotTakingTheTrick(t *testing.T) {
	trump := engine.Hearts
	nine, king := card(engine.Spades, engine.Nine), card(engine.Spades, engine.King)
	for name, seat := range map[string]int{"partner winning": 2, "can't beat an opponent": 1} {
		trick := newTrick(trump, engine.PlayedCard{Player: seat, Card: card(engine.Spades, engine.Ace)})
		for _, mc := range []makerContext{
			{isMaker: true, myTricks: 2, theirTricks: 1},
			{isMaker: true, myTricks: 3},
			{theirTricks: 2},
			{myTricks: 2},
		} {
			tip := playTipText(nine, trump, trick, 0, testNames, mc, nine, king)
			if clue := mc.stakeClue(); clue == "" || strings.Contains(tip, clue) {
				t.Errorf("%s: tip urges taking the trick: %q", name, tip)
			}
		}
	}
}

func TestPlayTip_LastSeatInThreeHandedTrick(t *testing.T) {
	trump := engine.Hearts
	trick := newTrick(trump,
		engine.PlayedCard{Player: 2, Card: card(engine.Spades, engine.Nine)},
		engine.PlayedCard{Player: 3, Card: card(engine.Spades, engine.Ten)})
	ace, nine := card(engine.Spades, engine.Ace), card(engine.Spades, engine.Queen)
	tip := playTipText(nine, trump, trick, 0, testNames, makerContext{players: 3}, ace, nine)
	if !strings.Contains(tip, "last to act") {
		t.Errorf("third of three players is last: %q", tip)
	}
}

func TestSeatNote_RightOfDealer(t *testing.T) {
	g := NewGamePlayWithSettings(GameSettings{Variant: "Standard", Tutorial: true})
	if got := g.seatNote(1); !strings.Contains(got, "hands them the turn-up") {
		t.Errorf("right-of-dealer note: %q", got)
	}
}

func TestEquallyGood(t *testing.T) {
	d, h, c, s := engine.Diamonds, engine.Hearts, engine.Clubs, engine.Spades
	lostTrick := newTrick(h, engine.PlayedCard{Player: 3, Card: card(s, engine.Ace)})
	tests := []struct {
		name string
		dec  cardDecision
		a, b engine.Card
		want bool
	}{
		{"neighbours", cardDecision{trump: h, trick: lostTrick, hand: []engine.Card{card(d, engine.King), card(d, engine.Queen)}},
			card(d, engine.King), card(d, engine.Queen), true},
		{"same rank thrown away", cardDecision{trump: h, trick: lostTrick, hand: []engine.Card{card(d, engine.Nine), card(c, engine.Nine)}},
			card(d, engine.Nine), card(c, engine.Nine), true},
		{"same rank, but one empties a suit", cardDecision{trump: h, hand: []engine.Card{card(d, engine.Nine), card(c, engine.Nine), card(c, engine.King)}},
			card(d, engine.Nine), card(c, engine.Nine), false},
		{"same rank led", cardDecision{trump: h, trick: engine.NewTrick(h), hand: []engine.Card{card(d, engine.Nine), card(c, engine.Nine)}},
			card(d, engine.Nine), card(c, engine.Nine), false},
		{"wasted ace", cardDecision{trump: h, trick: lostTrick, hand: []engine.Card{card(d, engine.Ace), card(d, engine.Nine)}},
			card(d, engine.Ace), card(d, engine.Nine), false},
	}
	for _, tt := range tests {
		if got := tt.dec.equallyGood(tt.a, tt.b); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

// Drives whole tutorial hands and checks what the coach says at each of the
// human's decisions against the real situation.
func TestCoachAdviceOverRealHands(t *testing.T) {
	const wide = 66 // the coach box's inner width at full size
	g := NewGamePlayWithSettings(GameSettings{Variant: "Standard", Tutorial: true})
	g.isShuffling = false
	policy := rule_based.NewPlayStrategy()

	for hands := 0; hands < 60; hands++ {
		if hands > 0 {
			if g.game.IsOver() {
				g.game = engine.NewGame(engine.DefaultGameConfig())
			}
			g.game.StartRound()
		}
		for !g.game.NeedsNewRound() && !g.game.IsOver() {
			seat := g.game.CurrentPlayer()
			state := engine.NewGameState(g.game)
			human := seat == g.humanPlayer
			hand := g.game.Hand(seat)
			var tip string
			if human {
				tip = g.coachTip()
				if h := lipgloss.Height(lipgloss.NewStyle().Width(wide).Render(tip)); tip == "" || h > coachBoxBodyLines {
					t.Fatalf("tip takes %d lines: %q", h, tip)
				}
			}

			var action engine.Action
			var verb string
			var picked engine.Card
			switch g.game.Phase() {
			case engine.PhaseBidRound1, engine.PhaseBidRound2:
				round := g.game.Round().BidRound()
				d := g.coach.DecideBid(state, round)
				if !human {
					d = g.aiPlayers[seat].DecideBid(state, round)
				}
				action = engine.PassAction{PlayerIdx: seat}
				if !d.Pass && round == 1 {
					action = engine.OrderUpAction{PlayerIdx: seat, Alone: d.Alone}
				} else if !d.Pass {
					action = engine.CallTrumpAction{PlayerIdx: seat, Suit: d.CallSuit, Alone: d.Alone}
				}
			case engine.PhaseDiscard:
				verb, picked = "discard", rule_based.NewBiddingEvaluator(55).SelectDiscard(hand, g.game.TurnedCard())
				action = engine.DiscardAction{PlayerIdx: seat, Card: picked}
			case engine.PhasePlay:
				trick := g.game.Round().Trick()
				verb, picked = "play", policy.SelectPlay(hand, trick, seat, g.game.Trump())
				if human {
					picked = g.coach.DecidePlay(state)
				}
				action = engine.PlayCardAction{PlayerIdx: seat, Card: picked}
			}

			forced := g.game.Phase() == engine.PhasePlay && len(g.game.LegalActions()) == 1
			if human && strings.Contains(tip, "only trump, so") {
				for _, c := range hand {
					if !c.IsTrump(g.game.Trump()) {
						t.Fatalf("holding %v: %q", hand, tip)
					}
				}
			}
			if err := g.game.ApplyAction(action); err != nil {
				t.Fatal(err)
			}
			if human && verb != "" {
				g.gradeCard(verb, picked, picked)
				if !g.gradeGood || (g.gradeMsg == "") != forced {
					t.Fatalf("forced=%v graded %v %q", forced, g.gradeGood, g.gradeMsg)
				}
			}
		}
	}
}

// Examples in the lessons shouldn't show anyone trumping their partner's winner.
func TestTrumpingInLessonBeatsAnOpponent(t *testing.T) {
	lesson, ok := tutorial.Get("basics-4")
	if !ok {
		t.Fatal("lesson missing")
	}
	for _, s := range lesson.VisualSections {
		if s.Title != "Trumping In" {
			continue
		}
		trick := engine.NewTrick(s.Visual.Trump)
		trick.Play(0, s.Visual.Cards[0])
		trick.Play(1, s.Visual.Cards[1])
		if engine.IsPartner(trick.Winner(), 2) {
			t.Error("partner trumps a trick their own side is winning")
		}
		return
	}
	t.Error("section missing")
}
