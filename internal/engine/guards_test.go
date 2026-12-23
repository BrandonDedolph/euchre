package engine

import "testing"

// TestCallTrumpRejectsInvalidSuit ensures only the four real suits can be named.
func TestCallTrumpRejectsInvalidSuit(t *testing.T) {
	for _, suit := range []Suit{NoSuit, Suit(-1), Suit(99)} {
		r := NewRound(4, 0)
		r.Deal(NewStandardDeck())
		for i := 0; i < 4; i++ {
			if err := r.ApplyAction(PassAction{PlayerIdx: r.CurrentPlayer()}); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.ApplyAction(CallTrumpAction{PlayerIdx: r.CurrentPlayer(), Suit: suit}); err == nil {
			t.Errorf("suit %d accepted as trump", suit)
		}
		if r.Phase() != PhaseBidRound2 || r.Maker() != -1 {
			t.Errorf("suit %d: rejected call changed state", suit)
		}
	}
}

// TestStartRoundGuards ensures a live round can't be discarded and a finished
// game can't be dealt into.
func TestStartRoundGuards(t *testing.T) {
	g := NewGame(DefaultGameConfig())
	if err := g.StartRound(); err != nil {
		t.Fatal(err)
	}
	live := g.Round()
	if err := g.StartRound(); err == nil || g.Round() != live {
		t.Error("StartRound replaced a round in progress")
	}

	g = NewGame(DefaultGameConfig())
	g.scores[0] = g.targetScore
	if err := g.StartRound(); err == nil {
		t.Error("StartRound dealt into a finished game")
	}
}

// TestThrowInResultIsNotAEuchre covers the all-pass hand, which has no makers.
func TestThrowInResultIsNotAEuchre(t *testing.T) {
	r := NewRound(4, 0)
	r.Deal(NewStandardDeck())
	for i := 0; i < 8; i++ {
		if err := r.ApplyAction(PassAction{PlayerIdx: r.CurrentPlayer()}); err != nil {
			t.Fatal(err)
		}
	}
	if res := r.Result(); res.WasEuchred || res.MakerPoints != 0 || res.DefendPoints != 0 {
		t.Errorf("throw-in result = %+v, want no euchre and no points", res)
	}
}

// TestLoneHandLead checks that the first active player left of the lone maker
// leads, for every dealer and maker, in both bidding rounds.
func TestLoneHandLead(t *testing.T) {
	for dealer := 0; dealer < 4; dealer++ {
		for maker := 0; maker < 4; maker++ {
			for _, round2 := range []bool{false, true} {
				r := NewRound(4, dealer)
				r.Deal(NewStandardDeck())
				apply := func(a Action) {
					t.Helper()
					if err := r.ApplyAction(a); err != nil {
						t.Fatal(err)
					}
				}
				for (round2 && r.Phase() == PhaseBidRound1) || r.CurrentPlayer() != maker {
					apply(PassAction{PlayerIdx: r.CurrentPlayer()})
				}
				if round2 {
					apply(CallTrumpAction{PlayerIdx: maker, Suit: (r.TurnedCard().Suit + 1) % 4, Alone: true})
				} else {
					apply(OrderUpAction{PlayerIdx: maker, Alone: true})
					apply(DiscardAction{PlayerIdx: dealer, Card: r.Hand(dealer)[0]})
				}
				if want := NextPlayer(maker, 4); r.CurrentPlayer() != want {
					t.Errorf("dealer %d, maker %d alone: seat %d leads, want %d", dealer, maker, r.CurrentPlayer(), want)
				}
			}
		}
	}
}

// TestFirstDealerConfig checks the configured seat deals first.
func TestFirstDealerConfig(t *testing.T) {
	c := DefaultGameConfig()
	c.Dealer = 2
	if g := NewGame(c); g.Dealer() != 2 {
		t.Errorf("dealer = %d, want 2", g.Dealer())
	}
}
