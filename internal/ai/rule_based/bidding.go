package rule_based

import "github.com/BrandonDedolph/euchre/internal/engine"

// Bidding scores a hand in points where breakEven means "calling is worth about
// as much as passing" and every 25 points is worth roughly one game point. The
// weights below were fitted to simulated deals played out by the sound strategy.
const breakEven = 55

// trumpCountScore is the value of holding n trump, before extras.
var trumpCountScore = [...]int{0, 3, 17, 34, 48, 60, 60}

const (
	rightBowerScore = 17
	leftBowerScore  = 7
	trumpAceScore   = 4
	offAceScore     = 9
	voidScore       = 3

	// Seat baselines. Making trump in round 1 also decides who gets the
	// turned-up card, so the dealer's own team starts well ahead.
	dealerBase     = 18
	partnerBase    = 22
	leftBase       = 0
	rightBase      = 4
	round2Base     = 17
	nextSuitScore  = 3 // round 2: same colour as the turned-down suit
	aloneThreshold = 3
)

// BiddingEvaluator handles bidding decisions
type BiddingEvaluator struct {
	threshold int // Minimum score to bid; breakEven is the profitable line
}

// NewBiddingEvaluator creates a new bidding evaluator
func NewBiddingEvaluator(threshold int) *BiddingEvaluator {
	return &BiddingEvaluator{threshold: threshold}
}

// EvaluateRound1 evaluates whether to order up in round 1, and whether to do it
// alone. position is the seat's offset from the dealer (1 = dealer's left).
func (e *BiddingEvaluator) EvaluateRound1(hand []engine.Card, turnedCard engine.Card, position int, isDealer bool) (bool, bool) {
	if isDealer {
		// The dealer plays the hand they will hold after the pickup.
		var buf [6]engine.Card
		hand = afterPickup(append(buf[:0], hand...), turnedCard)
		position = 0
	}
	shape := ShapeOf(hand, turnedCard.Suit)
	return round1Base(position, turnedCard)+shape.score() >= e.threshold, e.goAlone(shape)
}

// round1Base is the head start (or handicap) for ordering up from a seat,
// counting whose hand the turned card goes to. The dealer's own copy of the
// card is counted in their hand instead.
func round1Base(position int, turned engine.Card) int {
	switch position {
	case 0:
		return dealerBase
	case 1:
		return leftBase - turnUpScore(turned)/2
	case 2:
		return partnerBase + turnUpScore(turned)
	default:
		return rightBase - turnUpScore(turned)/2
	}
}

// EvaluateRound2 evaluates whether to call trump in round 2
func (e *BiddingEvaluator) EvaluateRound2(hand []engine.Card, excludeSuit engine.Suit, isDealer bool, stickTheDealer bool) (bool, engine.Suit, bool) {
	bestSuit := engine.NoSuit
	bestScore := 0
	var bestShape HandShape

	for suit := engine.Clubs; suit <= engine.Spades; suit++ {
		if suit == excludeSuit {
			continue
		}
		shape := ShapeOf(hand, suit)
		score := round2Base + shape.score()
		if suit.SameColor(excludeSuit) {
			score += nextSuitScore
		}
		if bestSuit == engine.NoSuit || score > bestScore {
			bestSuit, bestScore, bestShape = suit, score, shape
		}
	}

	// A stuck dealer may not pass, so they name their best suit regardless.
	if bestScore >= e.threshold || (isDealer && stickTheDealer) {
		return true, bestSuit, e.goAlone(bestShape)
	}
	return false, engine.NoSuit, false
}

// goAlone reports whether the hand is worth playing without a partner. A more
// cautious bidder also needs a better hand for this.
func (e *BiddingEvaluator) goAlone(shape HandShape) bool {
	return shape.aloneScore() > aloneThreshold+max(0, e.threshold-breakEven)
}

// turnUpScore is what the turned-up card adds to the hand that picks it up,
// beyond being one more trump.
func turnUpScore(c engine.Card) int {
	switch c.Rank {
	case engine.Jack:
		return 16
	case engine.Ace:
		return 4
	case engine.King:
		return 2
	}
	return 0
}

// afterPickup returns the dealer's five cards after taking the turned card and
// discarding. It may reuse hand's storage.
func afterPickup(hand []engine.Card, turned engine.Card) []engine.Card {
	hand = append(hand, turned)
	discard := selectDiscard(hand, turned)
	for i, c := range hand {
		if c == discard {
			return append(hand[:i], hand[i+1:]...)
		}
	}
	return hand
}

// HandShape summarizes a hand relative to a trump suit.
type HandShape struct {
	Trump      int
	RightBower bool
	LeftBower  bool
	TrumpAce   bool
	OffAces    int
	OffKings   int
	Voids      int // side suits not held at all
}

// ShapeOf summarizes hand as if trump were the given suit.
func ShapeOf(hand []engine.Card, trump engine.Suit) HandShape {
	var s HandShape
	var held [4]bool
	for _, c := range hand {
		held[c.EffectiveSuit(trump)] = true
		if c.IsTrump(trump) {
			s.Trump++
			s.RightBower = s.RightBower || c.IsRightBower(trump)
			s.LeftBower = s.LeftBower || c.IsLeftBower(trump)
			s.TrumpAce = s.TrumpAce || c.Rank == engine.Ace
			continue
		}
		switch c.Rank {
		case engine.Ace:
			s.OffAces++
		case engine.King:
			s.OffKings++
		}
	}
	for suit := engine.Clubs; suit <= engine.Spades; suit++ {
		if suit != trump && !held[suit] {
			s.Voids++
		}
	}
	return s
}

func (s HandShape) score() int {
	score := trumpCountScore[min(s.Trump, len(trumpCountScore)-1)] + s.OffAces*offAceScore + s.Voids*voidScore
	if s.RightBower {
		score += rightBowerScore
	}
	if s.LeftBower {
		score += leftBowerScore
	}
	if s.TrumpAce {
		score += trumpAceScore
	}
	return score
}

// aloneScore rates the hand for playing alone; above aloneThreshold that is worth
// more than playing it with a partner. Side aces matter most: every trick has to be won.
func (s HandShape) aloneScore() int {
	score := -18 + 16*s.OffAces + 7*s.OffKings
	switch {
	case s.Trump < 2:
		return -100
	case s.Trump == 2:
		score -= 20
	case s.Trump == 3:
		score -= 5
	case s.Trump == 4:
		score += 14
	default:
		score += 32
	}
	if s.RightBower {
		score += 9
	}
	if s.LeftBower {
		score += 5
	}
	if s.TrumpAce {
		score += 2
	}
	return score
}

// WorthDefendingAlone reports whether a hand has a realistic chance of taking
// three tricks single-handed against a lone maker. Winning that way is rare, and
// it costs the partner's help in stopping the march, so it takes a bower with at
// least three trump, or the right bower, a second trump and two side aces.
func (s HandShape) WorthDefendingAlone() bool {
	if (s.RightBower || s.LeftBower) && s.Trump >= 3 {
		return true
	}
	return s.RightBower && s.Trump >= 2 && s.OffAces >= 2
}

// SelectDiscard chooses the best card to discard when dealer picks up
func (e *BiddingEvaluator) SelectDiscard(hand []engine.Card, turnedCard engine.Card) engine.Card {
	return selectDiscard(hand, turnedCard)
}

// selectDiscard prefers to empty a side suit: throwing a lone side card (other
// than an ace) lets the dealer trump in when that suit is led. With no such
// card it throws the least valuable one. The picked-up card is never thrown.
func selectDiscard(hand []engine.Card, turnedCard engine.Card) engine.Card {
	if len(hand) == 0 {
		return engine.Card{}
	}
	trump := turnedCard.Suit

	var suitCount [4]int
	for _, c := range hand {
		suitCount[c.EffectiveSuit(trump)]++
	}
	lone := func(c engine.Card) bool {
		return !c.IsTrump(trump) && c.Rank != engine.Ace && suitCount[c.Suit] == 1
	}
	if c, ok := cheapest(hand, trump, lone); ok {
		return c
	}
	if c, ok := cheapest(hand, trump, func(c engine.Card) bool { return c != turnedCard }); ok {
		return c
	}
	return hand[0]
}

// selectNoviceDiscard throws the least valuable card without thinking of voids.
func selectNoviceDiscard(hand []engine.Card, turnedCard engine.Card) engine.Card {
	c, ok := cheapest(hand, turnedCard.Suit, func(c engine.Card) bool { return c != turnedCard })
	if !ok && len(hand) > 0 {
		return hand[0]
	}
	return c
}
