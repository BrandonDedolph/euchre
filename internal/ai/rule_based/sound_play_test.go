package rule_based

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/BrandonDedolph/euchre/internal/ai"
	"github.com/BrandonDedolph/euchre/internal/engine"
)

// cards parses hands written like "JH 10D 9C".
func cards(s string) []engine.Card {
	ranks := map[string]engine.Rank{"9": engine.Nine, "10": engine.Ten, "J": engine.Jack, "Q": engine.Queen, "K": engine.King, "A": engine.Ace}
	suits := map[string]engine.Suit{"C": engine.Clubs, "D": engine.Diamonds, "H": engine.Hearts, "S": engine.Spades}
	var out []engine.Card
	for _, f := range strings.Fields(s) {
		out = append(out, engine.Card{Rank: ranks[f[:len(f)-1]], Suit: suits[f[len(f)-1:]]})
	}
	return out
}

func trickFrom(trump engine.Suit, leader int, played string) *engine.Trick {
	tr := engine.NewTrick(trump)
	for i, c := range cards(played) {
		tr.Play((leader+i)%4, c)
	}
	return tr
}

// Hearts are trump and seat 0 is to act throughout.
func TestSoundPlay(t *testing.T) {
	tests := []struct {
		name, hand, trick string
		leader            int
		want              string
	}{
		{"don't trump partner's ace", "9H 9C KD", "AS 10S", 2, "9C"},
		{"don't trump partner's winner when last", "JH 9C KD", "9S AS 10S", 1, "9C"},
		{"don't waste a trump that loses", "KH 9C KD", "9S AH", 2, "9C"},
		{"forced to trump partner, use the lowest", "JH QH AH", "AS 10S", 2, "QH"},
		{"keep the left bower under partner's right", "JD QH 9C", "JH 9H", 2, "QH"},
		{"keep the left bower when the right is led", "JD AH 9C", "JH", 3, "AH"},
		{"beat a low trump with the king, not a bower", "JH KH 9C", "9H 10S 9S", 1, "KH"},
		{"trump in with the king, not a bower", "JH KH 9C", "AS 10S 9S", 1, "KH"},
		{"left bower is cheaper than the right", "JH JD 9C", "AH 9H 10H", 1, "JD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := trickFrom(engine.Hearts, tt.leader, tt.trick)
			got := NewPlayStrategy().SelectPlay(cards(tt.hand), tr, 0, engine.Hearts)
			if want := cards(tt.want)[0]; got != want {
				t.Errorf("played %s, want %s", got, want)
			}
		})
	}
}

func TestNoviceMistakesDifferFromSoundPlay(t *testing.T) {
	novice, sound := NewNovicePlayStrategy(), NewPlayStrategy()
	lead := engine.NewTrick(engine.Hearts)
	hand := cards("JH AH KC 9D")
	if got := novice.SelectPlay(hand, lead, 0, engine.Hearts); got != cards("KC")[0] {
		t.Errorf("novice led %s, want the high side card K♣", got)
	}
	if got := sound.SelectPlay(hand, lead, 0, engine.Hearts); got != cards("JH")[0] {
		t.Errorf("sound lead was %s, want J♥", got)
	}

	// Even a novice leaves partner's trick alone.
	if got := novice.SelectPlay(cards("9H 9C KD"), trickFrom(engine.Hearts, 2, "AS 10S"), 0, engine.Hearts); got.IsTrump(engine.Hearts) {
		t.Errorf("novice trumped partner's ace with %s", got)
	}
}

func TestDiscardEmptiesASuit(t *testing.T) {
	tests := []struct{ hand, want string }{
		{"QC 10D 9D KD 10H JH", "QC"}, // lone queen rather than the lower 9♦
		{"JH AH AC 10D 9D 10H", "9D"}, // but never a lone ace
		{"JH JD AH KH QH 10H", "QH"},  // all trump: lowest, keeping the pickup
	}
	for _, tt := range tests {
		if got := selectDiscard(cards(tt.hand), cards("10H")[0]); got != cards(tt.want)[0] {
			t.Errorf("from %s discarded %s, want %s", tt.hand, got, tt.want)
		}
	}
}

func TestBidCountsTheTurnedCard(t *testing.T) {
	e := NewBiddingEvaluator(breakEven)
	jack, nine := cards("JH")[0], cards("9H")[0]
	order := func(hand string, turned engine.Card, position int) bool {
		ok, _ := e.EvaluateRound1(cards(hand), turned, position, position == 0)
		return ok
	}

	if !order("AH KH AS 9C 10D", jack, 0) {
		t.Error("dealer should pick up the right bower with A♥ K♥ A♠")
	}
	// A hand on the line: worth ordering into partner's hand only when the card
	// is a bower, and never worth giving a bower to an opponent.
	hand := "KH QH 9C 10C 9D"
	if !order(hand, jack, 2) || order(hand, nine, 2) {
		t.Error("dealer's partner should order up a jack but not a nine")
	}
	for _, seat := range []int{1, 3} {
		if order("KH QH 10H 9C 9D", jack, seat) {
			t.Errorf("seat %d should not hand the dealer the right bower", seat)
		}
	}
}

func TestInterchangeable(t *testing.T) {
	c := func(s string) engine.Card { return cards(s)[0] }
	hand := cards("KD QD 10D 9H AH")
	tests := []struct {
		a, b, gone string
		trump      engine.Suit
		want       bool
	}{
		{"KD", "QD", "", engine.Hearts, true},
		{"QD", "10D", "", engine.Hearts, true}, // J♦ is the left bower, not a diamond
		{"QD", "10D", "", engine.Clubs, false}, // J♦ is still out
		{"QD", "10D", "JD", engine.Clubs, true},
		{"9H", "AH", "", engine.Hearts, false},
		{"KD", "9H", "", engine.Clubs, false},
	}
	for _, tt := range tests {
		if got := Interchangeable(c(tt.a), c(tt.b), hand, cards(tt.gone), tt.trump); got != tt.want {
			t.Errorf("%s/%s trump %s gone %q = %v, want %v", tt.a, tt.b, tt.trump, tt.gone, got, tt.want)
		}
	}
}

// The planner must only deal itself cards it can't account for, and respect what
// players have shown.
func TestSamplerUsesOnlyPublicInformation(t *testing.T) {
	v := view{
		Seat: 0, Dealer: 3, Hand: cards("AH KC QC 9D"), Turned: cards("JH")[0],
		Trump: engine.Hearts, Maker: 3, LoneDefender: -1, Target: 10,
		History: []engine.TrickResult{{
			Winner: 3, Trump: engine.Hearts, LeadSuit: engine.Spades,
			Cards: []engine.PlayedCard{
				{Player: 0, Card: cards("9S")[0]},
				{Player: 1, Card: cards("10D")[0]}, // out of spades
				{Player: 2, Card: cards("10S")[0]},
				{Player: 3, Card: cards("AS")[0]},
			},
		}},
	}
	s := newSampler(&v, rand.New(rand.NewSource(1)))
	known := append(cards("9S 10D 10S AS"), v.Hand...)
	varied := map[engine.Card]bool{}
	for i := 0; i < 200; i++ {
		d := s.next()
		if !contains(d.hands[3], v.Turned) {
			t.Fatal("the dealer was seen picking up J♥")
		}
		seen := map[engine.Card]bool{}
		for seat := 1; seat < 4; seat++ {
			if len(d.hands[seat]) != 4 {
				t.Fatalf("seat %d has %d cards, want 4", seat, len(d.hands[seat]))
			}
			for _, c := range d.hands[seat] {
				if seen[c] || contains(known, c) {
					t.Fatalf("%s dealt twice", c)
				}
				seen[c] = true
			}
		}
		for _, c := range d.hands[1] {
			if c.Suit == engine.Spades {
				t.Fatal("seat 1 showed out of spades")
			}
			varied[c] = true
		}
	}
	if len(varied) < 8 {
		t.Errorf("seat 1 only ever got %d different cards", len(varied))
	}
}

// Every level must finish games legally under every rule combination, and Hard
// must answer the same question the same way twice.
func TestAllLevelsPlayLegally(t *testing.T) {
	for _, level := range []ai.Difficulty{ai.DifficultyEasy, ai.DifficultyMedium, ai.DifficultyHard} {
		for i := 0; i < 4; i++ {
			config := engine.DefaultGameConfig()
			stick := i&1 != 0
			config.Rules = engine.Rules{StickTheDealer: stick, AllowMisdeal: !stick, AllowDefendAlone: i&2 != 0}
			g := engine.NewGame(config)
			var players, again [4]*AI
			for s := range players {
				players[s], again[s] = New("", s, level), New("", s, level)
			}
			for rounds := 0; rounds < 5 && !g.IsOver(); rounds++ {
				g.StartRound()
				for !g.NeedsNewRound() && !g.IsOver() {
					seat := g.CurrentPlayer()
					action := decide(players[seat], g)
					if repeat := decide(again[seat], g); !reflect.DeepEqual(action, repeat) {
						t.Fatalf("%s changed its mind: %v then %v", level, action, repeat)
					}
					if err := g.ApplyAction(action); err != nil {
						t.Fatalf("%s: %v rejected: %v", level, action, err)
					}
				}
			}
		}
	}
}

func decide(p *AI, g *engine.Game) engine.Action {
	state, seat := engine.NewGameState(g), p.playerIdx
	switch g.Phase() {
	case engine.PhaseDiscard:
		return engine.DiscardAction{PlayerIdx: seat, Card: p.DecideDiscard(state, g.Hand(seat))}
	case engine.PhaseDefendAlone:
		if p.DecideDefendAlone(state) {
			return engine.DefendAloneAction{PlayerIdx: seat}
		}
		return engine.PassAction{PlayerIdx: seat}
	case engine.PhasePlay:
		return engine.PlayCardAction{PlayerIdx: seat, Card: p.DecidePlay(state)}
	}
	round := g.Round().BidRound()
	d := p.DecideBid(state, round)
	switch {
	case d.Pass:
		return engine.PassAction{PlayerIdx: seat}
	case round == 1:
		return engine.OrderUpAction{PlayerIdx: seat, Alone: d.Alone}
	}
	return engine.CallTrumpAction{PlayerIdx: seat, Suit: d.CallSuit, Alone: d.Alone}
}

// TestObserveLoneDefender checks the planner knows about a lone defender only
// when one has actually declared, whichever seat dealt or called.
func TestObserveLoneDefender(t *testing.T) {
	for dealer := 0; dealer < 4; dealer++ {
		for maker := 0; maker < 4; maker++ {
			for _, defend := range []bool{false, true} {
				c := engine.DefaultGameConfig()
				c.Dealer = dealer
				c.Rules.AllowDefendAlone = true
				g := engine.NewGame(c)
				if err := g.StartRound(); err != nil {
					t.Fatal(err)
				}
				apply := func(a engine.Action) {
					t.Helper()
					if err := g.ApplyAction(a); err != nil {
						t.Fatal(err)
					}
				}
				for g.CurrentPlayer() != maker {
					apply(engine.PassAction{PlayerIdx: g.CurrentPlayer()})
				}
				apply(engine.OrderUpAction{PlayerIdx: maker, Alone: true})
				apply(engine.DiscardAction{PlayerIdx: dealer, Card: g.Hand(dealer)[0]})
				want := -1
				if defend {
					want = g.CurrentPlayer()
					apply(engine.DefendAloneAction{PlayerIdx: want})
				}
				for g.Phase() == engine.PhaseDefendAlone {
					apply(engine.PassAction{PlayerIdx: g.CurrentPlayer()})
				}
				for seat := 0; seat < 4; seat++ {
					if got := observe(engine.NewGameState(g), seat).LoneDefender; got != want {
						t.Errorf("dealer %d maker %d seat %d: lone defender %d, want %d", dealer, maker, seat, got, want)
					}
				}
			}
		}
	}
}
