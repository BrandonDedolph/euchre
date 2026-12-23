package rule_based

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"sync"

	"github.com/BrandonDedolph/euchre/internal/engine"
)

const (
	playWorlds = 160 // layouts tried per card-play decision
	bidWorlds  = 200 // layouts tried per bidding decision

	// playMargin is how many points better than the standard play an unusual one
	// must look before it is chosen. It filters out sampling noise.
	playMargin = 0.04
)

// view is everything one player can legitimately see: their own hand plus what
// has happened face-up on the table. The planner works only from a view, so it
// has no access to anyone else's cards.
type view struct {
	Seat, Dealer   int
	Hand           []engine.Card
	Turned         engine.Card
	StickTheDealer bool
	Score          [2]int
	Target         int
	bidRound2      bool // bidding, and the turned card has been passed

	// Set once trump has been made.
	Trump        engine.Suit
	Maker        int
	Alone        bool
	LoneDefender int // -1 if none is apparent from the play
	History      []engine.TrickResult
	Current      []engine.PlayedCard
}

// observe collects what seat can see. This is the only place the planner's
// inputs are read from the game, and seat's is the only hand it asks for.
func observe(state *engine.GameState, seat int) view {
	v := view{
		Seat:           seat,
		Dealer:         state.Dealer(),
		Hand:           state.Hand(seat),
		Turned:         state.TurnedCard(),
		StickTheDealer: state.StickTheDealer(),
		Score:          [2]int{state.Score(0), state.Score(1)},
		Target:         state.TargetScore(),
		Trump:          state.Trump(),
		Maker:          -1,
		LoneDefender:   -1,
	}
	if r := state.Round(); r != nil {
		v.Maker = r.Maker()
		v.Alone = r.IsAlone()
		v.History = r.TrickHistory()
		v.Current = r.CurrentTrick()
	}
	v.LoneDefender = v.findLoneDefender()
	return v
}

// findLoneDefender works out from the first trick whether a defender was
// skipped, which means their partner is defending alone.
func (v *view) findLoneDefender() int {
	if !v.Alone {
		return -1
	}
	first := v.Current
	if len(v.History) > 0 {
		first = v.History[0].Cards
	}
	next := (v.Dealer + 1) % 4
	skipped := func(until int) int {
		for ; next != until; next = (next + 1) % 4 {
			if engine.Team(next) != engine.Team(v.Maker) {
				return engine.Partner(next)
			}
		}
		next = (next + 1) % 4
		return -1
	}
	for _, pc := range first {
		if d := skipped(pc.Player); d >= 0 {
			return d
		}
	}
	if len(v.History) == 0 {
		return skipped(v.Seat)
	}
	// A finished trick has three cards unless a defender sat out too.
	if len(first) < 3 {
		if engine.Team(next) == engine.Team(v.Maker) {
			next = (next + 1) % 4
		}
		return engine.Partner(next)
	}
	return -1
}

func (v *view) orderedUp() bool {
	return v.Trump != engine.NoSuit && v.Trump == v.Turned.Suit
}

// value converts round points for the viewer's team into points that count:
// scoring past the target is worth nothing extra.
func (v *view) value(points int) float64 {
	team := engine.Team(v.Seat)
	if points < 0 {
		return -float64(min(-points, v.Target-v.Score[1-team]))
	}
	return float64(min(points, v.Target-v.Score[team]))
}

// sampler deals out the cards a viewer can't see, consistently with the cards
// played, the suits players have shown out of, and (loosely) the bidding.
type sampler struct {
	v        *view
	rng      *rand.Rand
	bidder   *BiddingEvaluator
	unseen   []engine.Card
	played   [4][]engine.Card
	need     [4]int
	void     [4][4]bool
	order    []int // other seats, most constrained first
	pickedUp bool  // the dealer is known to be holding the turned card
	storage  [4][6]engine.Card
}

func newSampler(v *view, rng *rand.Rand) *sampler {
	s := &sampler{v: v, rng: rng, bidder: NewBiddingEvaluator(breakEven)}

	seen := map[engine.Card]bool{v.Turned: true}
	for _, c := range v.Hand {
		seen[c] = true
	}
	turnedPlayed := false
	note := func(cards []engine.PlayedCard) {
		for i, pc := range cards {
			seen[pc.Card] = true
			turnedPlayed = turnedPlayed || pc.Card == v.Turned
			s.played[pc.Player] = append(s.played[pc.Player], pc.Card)
			lead := cards[0].Card.EffectiveSuit(v.Trump)
			if i > 0 && pc.Card.EffectiveSuit(v.Trump) != lead {
				s.void[pc.Player][lead] = true
			}
		}
	}
	for _, tr := range v.History {
		note(tr.Cards)
	}
	note(v.Current)

	for _, c := range engine.NewStandardDeck().Cards() {
		if !seen[c] {
			s.unseen = append(s.unseen, c)
		}
	}
	for seat := range s.need {
		if seat != v.Seat {
			s.need[seat] = 5 - len(s.played[seat])
			s.order = append(s.order, seat)
		}
	}
	// Everyone saw the dealer take the turned card.
	if v.orderedUp() && v.Dealer != v.Seat && !turnedPlayed &&
		!s.void[v.Dealer][v.Trump] && s.need[v.Dealer] > 0 {
		s.pickedUp = true
		s.need[v.Dealer]--
	}
	voids := func(seat int) (n int) {
		for _, b := range s.void[seat] {
			if b {
				n++
			}
		}
		return n
	}
	for i := range s.order {
		for j := i + 1; j < len(s.order); j++ {
			if voids(s.order[j]) > voids(s.order[i]) {
				s.order[i], s.order[j] = s.order[j], s.order[i]
			}
		}
	}
	return s
}

// next deals one layout. The bidding is only a hint (people bid differently),
// so after a few implausible layouts it settles for what it has.
func (s *sampler) next() deal {
	var d deal
	for try := 0; try < 8; try++ {
		d = s.layout()
		if s.fitsBidding(&d) {
			break
		}
	}
	return d
}

func (s *sampler) layout() deal {
	for try := 0; try < 20; try++ {
		if d, ok := s.tryLayout(true); ok {
			return d
		}
	}
	d, _ := s.tryLayout(false)
	return d
}

func (s *sampler) tryLayout(respectVoids bool) (deal, bool) {
	var d deal
	d.hands[s.v.Seat] = append(s.storage[s.v.Seat][:0], s.v.Hand...)
	pool := s.unseen
	s.rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	taken := 0
	for _, seat := range s.order {
		h := s.storage[seat][:0]
		for i := taken; i < len(pool) && len(h) < s.need[seat]; i++ {
			if respectVoids && s.v.Trump != engine.NoSuit && s.void[seat][pool[i].EffectiveSuit(s.v.Trump)] {
				continue
			}
			h = append(h, pool[i])
			pool[taken], pool[i] = pool[i], pool[taken]
			taken++
		}
		if len(h) < s.need[seat] {
			return d, false
		}
		if s.pickedUp && seat == s.v.Dealer {
			h = append(h, s.v.Turned)
		}
		d.hands[seat] = h
	}
	return d, true
}

// fitsBidding reports whether the other seats' bids so far make sense for the
// hands they have been given.
func (s *sampler) fitsBidding(d *deal) bool {
	v := s.v
	for turn := 0; turn < 8; turn++ {
		seat := (v.Dealer + 1 + turn) % 4
		round1 := turn < 4
		caller := v.Maker == seat && round1 == v.orderedUp()
		if seat == v.Seat {
			if caller || v.Maker < 0 && (!round1 || !v.bidRound2) {
				return true // no later bids to explain
			}
			continue
		}

		var buf [6]engine.Card
		hand := append(append(buf[:0], d.hands[seat]...), s.played[seat]...)
		if caller {
			// Allow for a caller who stretches a little.
			base := round2Base
			if round1 {
				base = round1Base((seat-v.Dealer+4)%4, v.Turned)
			}
			return base+ShapeOf(hand, v.Trump).score() >= breakEven-10
		}
		if round1 {
			if would, _ := s.bidder.EvaluateRound1(hand, v.Turned, (seat-v.Dealer+4)%4, seat == v.Dealer); would {
				return false
			}
		} else if would, _, _ := s.bidder.EvaluateRound2(hand, v.Turned.Suit, false, false); would {
			return false
		}
	}
	return true
}

// planner makes Hard's decisions by playing out imagined layouts. Its random
// choices are seeded from the view, so the same situation always gets the same
// answer (the tutorial asks repeatedly while drawing the screen); the latest
// answers are kept so those repeats cost nothing.
type planner struct {
	mu       sync.Mutex
	playKey  string
	playPick engine.Card
	bidKey   string
	bidPick  engine.BidDecision
}

func rngFor(key string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	return rand.New(rand.NewSource(int64(h.Sum64())))
}

func (p *planner) play(v view) engine.Card {
	key := fmt.Sprintf("%+v", v)
	p.mu.Lock()
	defer p.mu.Unlock()
	if key != p.playKey {
		p.playPick = planPlay(&v, rngFor(key))
		p.playKey = key
	}
	return p.playPick
}

func (p *planner) bid(v view, round int) engine.BidDecision {
	v.bidRound2 = round == 2
	key := fmt.Sprintf("%+v", v)
	p.mu.Lock()
	defer p.mu.Unlock()
	if key != p.bidKey {
		p.bidPick = planBid(&v, rngFor(key))
		p.bidKey = key
	}
	return p.bidPick
}

func planPlay(v *view, rng *rand.Rand) engine.Card {
	t := newTable(v.Trump)
	for _, pc := range v.Current {
		t.play(pc.Player, pc.Card)
	}
	if len(v.Hand) == 0 {
		return engine.Card{}
	}
	standard := soundChoice(v.Hand, &t, v.Seat)
	options := v.playOptions(&t, standard)
	if len(options) == 1 {
		return standard
	}

	c := contract{trump: v.Trump, maker: v.Maker, alone: v.Alone, loneDefender: v.LoneDefender}
	makers := engine.Team(v.Maker)
	made := 0
	for _, tr := range v.History {
		if engine.Team(tr.Winner) == makers {
			made++
		}
	}

	s := newSampler(v, rng)
	total := make([]float64, len(options))
	for i := 0; i < playWorlds; i++ {
		d := s.next()
		if v.Alone {
			d.out[engine.Partner(v.Maker)] = true
		}
		if v.LoneDefender >= 0 {
			d.out[engine.Partner(v.LoneDefender)] = true
		}
		for j, card := range options {
			w, after := d.clone(), t
			w.remove(v.Seat, card)
			after.play(v.Seat, card)
			won := w.playOut(after, (v.Seat+1)%4)
			total[j] += v.value(c.points(made+won[makers], engine.Team(v.Seat)))
		}
	}

	best := 0 // options[0] is the standard play
	for j := range options {
		if total[j] > total[best] && total[j] > total[0]+playMargin*playWorlds {
			best = j
		}
	}
	return options[best]
}

// playOptions lists the cards worth comparing, the standard play first. It
// leaves out interchangeable cards, and cards that throw away more than they
// need to: a losing card should be the lowest of its suit, and so should a
// winning one when nobody is left to top it.
func (v *view) playOptions(t *table, standard engine.Card) []engine.Card {
	gone := v.gone()
	follow := t.mustFollow(v.Hand)
	last := t.size == v.players()-1
	options := []engine.Card{standard}
next:
	for _, c := range v.Hand {
		if c == standard || follow && c.EffectiveSuit(v.Trump) != t.lead {
			continue
		}
		for _, o := range options {
			if Interchangeable(c, o, v.Hand, gone, v.Trump) {
				continue next
			}
		}
		for _, o := range v.Hand {
			lower := o.EffectiveSuit(v.Trump) == c.EffectiveSuit(v.Trump) && cardValue(o, v.Trump) < cardValue(c, v.Trump)
			if lower && (!t.beats(c) || last && t.beats(o) || Interchangeable(c, o, v.Hand, gone, v.Trump)) {
				continue next
			}
		}
		options = append(options, c)
	}
	return options
}

// players returns how many seats are playing the hand.
func (v *view) players() int {
	n := 4
	if v.Alone {
		n--
	}
	if v.LoneDefender >= 0 {
		n--
	}
	return n
}

// gone lists the cards played to finished tricks.
func (v *view) gone() (cards []engine.Card) {
	for _, tr := range v.History {
		for _, pc := range tr.Cards {
			cards = append(cards, pc.Card)
		}
	}
	return cards
}

func planBid(v *view, rng *rand.Rand) engine.BidDecision {
	type option struct {
		decision engine.BidDecision
		contract contract
		total    float64
	}
	var options []option
	add := func(suit engine.Suit) {
		for _, alone := range []bool{false, true} {
			options = append(options, option{
				decision: engine.BidDecision{OrderUp: !v.bidRound2, CallSuit: suit, Alone: alone},
				contract: contract{trump: suit, maker: v.Seat, alone: alone, loneDefender: -1},
			})
		}
	}
	mustCall := v.bidRound2 && v.StickTheDealer && v.Seat == v.Dealer
	if v.bidRound2 {
		for suit := engine.Clubs; suit <= engine.Spades; suit++ {
			if suit != v.Turned.Suit {
				add(suit)
			}
		}
	} else {
		add(v.Turned.Suit)
	}

	turn := (v.Seat - v.Dealer + 3) % 4
	if v.bidRound2 {
		turn += 4
	}
	team := engine.Team(v.Seat)
	s := newSampler(v, rng)
	passing := 0.0
	for i := 0; i < bidWorlds; i++ {
		d := s.next()
		for j := range options {
			c := options[j].contract
			made := d.playContract(c, v.Dealer, v.Turned, !v.bidRound2)
			options[j].total += v.value(c.points(made, team))
		}
		if !mustCall {
			passing += v.value(s.bidOut(&d, turn+1, team))
		}
	}

	best := 0
	for j := range options {
		if options[j].total > options[best].total {
			best = j
		}
	}
	if !mustCall && options[best].total <= passing {
		return engine.BidDecision{Pass: true}
	}
	return options[best].decision
}

// bidOut lets the remaining bidders act with the standard rules, plays the
// result, and returns the points it earns team (zero if everyone passes).
func (s *sampler) bidOut(d *deal, turn, team int) int {
	v := s.v
	for ; turn < 8; turn++ {
		seat := (v.Dealer + 1 + turn) % 4
		c := contract{trump: v.Turned.Suit, maker: seat, loneDefender: -1}
		var call bool
		if turn < 4 {
			call, c.alone = s.bidder.EvaluateRound1(d.hands[seat], v.Turned, (seat-v.Dealer+4)%4, seat == v.Dealer)
		} else {
			call, c.trump, c.alone = s.bidder.EvaluateRound2(d.hands[seat], v.Turned.Suit, seat == v.Dealer, v.StickTheDealer)
		}
		if call {
			return c.points(d.playContract(c, v.Dealer, v.Turned, turn < 4), team)
		}
	}
	return 0
}

// Interchangeable reports whether two cards in hand are worth exactly the same:
// they belong to the same suit and every card ranked between them is also in
// hand or gone (played to a finished trick).
func Interchangeable(a, b engine.Card, hand, gone []engine.Card, trump engine.Suit) bool {
	suit := a.EffectiveSuit(trump)
	if b.EffectiveSuit(trump) != suit {
		return false
	}
	lo, hi := cardValue(a, trump), cardValue(b, trump)
	if lo > hi {
		lo, hi = hi, lo
	}
	for _, s := range []engine.Suit{engine.Clubs, engine.Diamonds, engine.Hearts, engine.Spades} {
		for r := engine.Nine; r <= engine.Ace; r++ {
			c := engine.Card{Suit: s, Rank: r}
			if c.EffectiveSuit(trump) != suit {
				continue
			}
			if val := cardValue(c, trump); val <= lo || val >= hi {
				continue
			}
			if !contains(hand, c) && !contains(gone, c) {
				return false
			}
		}
	}
	return true
}

func contains(cards []engine.Card, c engine.Card) bool {
	for _, x := range cards {
		if x == c {
			return true
		}
	}
	return false
}
