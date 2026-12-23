package rule_based

import "github.com/BrandonDedolph/euchre/internal/engine"

// PlayStrategy handles card play decisions. The zero value plays soundly: take
// tricks as cheaply as possible, never fight your partner for one, and draw
// trump when holding two or more.
type PlayStrategy struct {
	// novice swaps in a beginner's habits (see noviceChoice).
	novice bool
}

// NewPlayStrategy creates the standard, sound play strategy.
func NewPlayStrategy() *PlayStrategy {
	return &PlayStrategy{}
}

// NewNovicePlayStrategy creates a strategy that makes a beginner's mistakes.
// Its plays are always legal.
func NewNovicePlayStrategy() *PlayStrategy {
	return &PlayStrategy{novice: true}
}

// SelectPlay chooses the best card to play from the legal options
func (s *PlayStrategy) SelectPlay(hand []engine.Card, trick *engine.Trick, playerIdx int, trump engine.Suit) engine.Card {
	if len(hand) == 0 {
		return engine.Card{} // Shouldn't happen
	}
	t := newTable(trump)
	for _, pc := range trick.Cards() {
		t.play(pc.Player, pc.Card)
	}
	if s.novice {
		return noviceChoice(hand, &t, playerIdx)
	}
	return soundChoice(hand, &t, playerIdx)
}

// table is the part of a trick that matters when choosing a card. It is a plain
// value so that simulated deals can be played out without allocating.
type table struct {
	trump    engine.Suit
	lead     engine.Suit // effective suit led; meaningless while size is 0
	best     engine.Card // card currently winning
	bestSeat int
	size     int
}

func newTable(trump engine.Suit) table {
	return table{trump: trump, bestSeat: -1}
}

// power is a card's trick-taking strength on this table. Cards that neither
// follow suit nor trump have none.
func (t *table) power(c engine.Card) int {
	if c.IsTrump(t.trump) {
		return 100 + c.TrumpValue(t.trump)
	}
	if c.Suit == t.lead {
		return c.OffSuitValue()
	}
	return 0
}

func (t *table) play(seat int, c engine.Card) {
	if t.size == 0 {
		t.lead = c.EffectiveSuit(t.trump)
	}
	if t.size == 0 || t.beats(c) {
		t.best, t.bestSeat = c, seat
	}
	t.size++
}

// beats reports whether c would take the lead in the trick.
func (t *table) beats(c engine.Card) bool {
	return t.size == 0 || t.power(c) > t.power(t.best)
}

// mustFollow reports whether hand holds the suit that was led.
func (t *table) mustFollow(hand []engine.Card) bool {
	if t.size == 0 {
		return false
	}
	for _, c := range hand {
		if c.EffectiveSuit(t.trump) == t.lead {
			return true
		}
	}
	return false
}

// cheapest returns the least valuable card that passes keep, and whether there
// was one. Trump always outvalues side cards, and the bowers top the trump.
func cheapest(hand []engine.Card, trump engine.Suit, keep func(engine.Card) bool) (engine.Card, bool) {
	var pick engine.Card
	found := false
	for _, c := range hand {
		if keep(c) && (!found || cardValue(c, trump) < cardValue(pick, trump)) {
			pick, found = c, true
		}
	}
	return pick, found
}

// soundChoice is the standard strategy.
func soundChoice(hand []engine.Card, t *table, seat int) engine.Card {
	if t.size == 0 {
		return soundLead(hand, t.trump)
	}

	follow := t.mustFollow(hand)
	legal := func(c engine.Card) bool {
		return !follow || c.EffectiveSuit(t.trump) == t.lead
	}

	// Win from an opponent with the cheapest card that does it.
	if !engine.IsPartner(seat, t.bestSeat) {
		if c, ok := cheapest(hand, t.trump, func(c engine.Card) bool { return legal(c) && t.beats(c) }); ok {
			return c
		}
	}

	// Partner has it, or it can't be won: give up as little as possible.
	c, _ := cheapest(hand, t.trump, legal)
	return c
}

// soundLead chooses the best card to lead.
func soundLead(hand []engine.Card, trump engine.Suit) engine.Card {
	trumps := 0
	best := hand[0]
	ace, haveAce := engine.Card{}, false
	for _, c := range hand {
		if c.IsTrump(trump) {
			trumps++
		} else if c.Rank == engine.Ace && !haveAce {
			ace, haveAce = c, true
		}
		if cardValue(c, trump) > cardValue(best, trump) {
			best = c
		}
	}

	// With several trump, lead the highest to draw out everyone else's.
	if trumps >= 2 {
		return best
	}
	if haveAce {
		return ace
	}
	// Lead low from a side suit and keep a lone trump for later.
	c, _ := cheapest(hand, trump, func(engine.Card) bool { return true })
	return c
}

// noviceChoice plays like someone who knows the rules but not the game. The
// mistakes are deliberate, and all legal:
//   - never leads trump while holding anything else, even after calling it
//   - leads the highest side card, throwing away unsupported kings and queens
//   - hoards the bowers instead of trumping in with one
//   - wins with the highest side card when a lower one would do
func noviceChoice(hand []engine.Card, t *table, seat int) engine.Card {
	if t.size == 0 {
		return noviceLead(hand, t.trump)
	}

	if t.mustFollow(hand) && t.lead != t.trump && !engine.IsPartner(seat, t.bestSeat) {
		var high engine.Card
		found := false
		for _, c := range hand {
			if c.EffectiveSuit(t.trump) == t.lead && t.beats(c) && (!found || t.power(c) > t.power(high)) {
				high, found = c, true
			}
		}
		if found {
			return high
		}
	}

	pick := soundChoice(hand, t, seat)
	if pick.IsBower(t.trump) && !t.mustFollow(hand) {
		if c, ok := cheapest(hand, t.trump, func(c engine.Card) bool { return !c.IsTrump(t.trump) }); ok {
			return c
		}
	}
	return pick
}

func noviceLead(hand []engine.Card, trump engine.Suit) engine.Card {
	var high engine.Card
	found := false
	for _, c := range hand {
		if !c.IsTrump(trump) && (!found || c.OffSuitValue() > high.OffSuitValue()) {
			high, found = c, true
		}
	}
	if found {
		return high
	}
	c, _ := cheapest(hand, trump, func(engine.Card) bool { return true })
	return c
}

// cardValue orders cards by how much they are worth keeping: side cards by
// rank, then trump by trick-taking power (so the bowers are always highest).
func cardValue(card engine.Card, trump engine.Suit) int {
	if card.IsTrump(trump) {
		return 100 + card.TrumpValue(trump)
	}
	return card.OffSuitValue()
}
