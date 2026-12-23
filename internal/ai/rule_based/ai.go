package rule_based

import (
	"github.com/BrandonDedolph/euchre/internal/ai"
	"github.com/BrandonDedolph/euchre/internal/engine"
)

// AI implements a rule-based Euchre AI player.
//
// The levels differ in how they play as well as how they bid:
//   - Easy bids timidly and has a beginner's card habits (see noviceChoice).
//   - Medium bids and plays soundly, but only looks at the current trick.
//   - Hard also remembers what has been played and who is out of which suit,
//     and tests its options against many layouts of the cards it can't see.
//
// No level looks at another player's cards.
type AI struct {
	name       string
	playerIdx  int
	difficulty ai.Difficulty
	bidder     *BiddingEvaluator
	player     *PlayStrategy
	planner    *planner // Hard only
}

// New creates a new rule-based AI
func New(name string, playerIdx int, difficulty ai.Difficulty) *AI {
	a := &AI{
		name:       name,
		playerIdx:  playerIdx,
		difficulty: difficulty,
		bidder:     NewBiddingEvaluator(breakEven),
		player:     NewPlayStrategy(),
	}
	switch difficulty {
	case ai.DifficultyEasy:
		a.bidder = NewBiddingEvaluator(breakEven + 10)
		a.player = NewNovicePlayStrategy()
	case ai.DifficultyHard:
		a.planner = &planner{}
	}
	return a
}

// Name returns the AI's display name
func (a *AI) Name() string {
	return a.name
}

// Difficulty returns the AI's configured skill level.
func (a *AI) Difficulty() ai.Difficulty {
	return a.difficulty
}

// DecideBid decides what to do during bidding
func (a *AI) DecideBid(state *engine.GameState, bidRound int) engine.BidDecision {
	if a.planner != nil {
		return a.planner.bid(observe(state, a.playerIdx), bidRound)
	}

	hand := state.Hand(a.playerIdx)
	turnedCard := state.TurnedCard()
	dealer := state.Dealer()

	// Calculate position relative to dealer
	position := (a.playerIdx - dealer + 4) % 4
	isDealer := a.playerIdx == dealer

	decision := engine.BidDecision{Pass: true}

	if bidRound == 1 {
		shouldBid, goAlone := a.bidder.EvaluateRound1(hand, turnedCard, position, isDealer)
		if shouldBid {
			decision.Pass = false
			decision.OrderUp = true
			decision.Alone = goAlone
		}
	} else {
		// Round 2 - check if stick the dealer applies. Under stick-the-dealer the
		// dealer may not pass and must name a legal trump suit, so we must pass the
		// real rule value through; otherwise a stuck AI dealer returns a pass that
		// the engine rejects, crashing the game back to the menu.
		stickTheDealer := state.StickTheDealer()

		shouldBid, suit, goAlone := a.bidder.EvaluateRound2(hand, turnedCard.Suit, isDealer, stickTheDealer)
		if shouldBid {
			decision.Pass = false
			decision.CallSuit = suit
			decision.Alone = goAlone
		}
	}

	return decision
}

// DecidePlay chooses which card to play
func (a *AI) DecidePlay(state *engine.GameState) engine.Card {
	hand := state.Hand(a.playerIdx)
	trump := state.Trump()

	round := state.Round()
	if round == nil {
		return engine.Card{}
	}

	if a.planner != nil {
		return a.planner.play(observe(state, a.playerIdx))
	}

	trick := engine.NewTrick(trump)
	for _, pc := range round.CurrentTrick() {
		trick.Play(pc.Player, pc.Card)
	}

	return a.player.SelectPlay(hand, trick, a.playerIdx, trump)
}

// DecideDiscard chooses which card to discard when dealer picks up
func (a *AI) DecideDiscard(state *engine.GameState, hand []engine.Card) engine.Card {
	turnedCard := state.TurnedCard()
	if a.difficulty == ai.DifficultyEasy {
		return selectNoviceDiscard(hand, turnedCard)
	}
	return a.bidder.SelectDiscard(hand, turnedCard)
}

// DecideDefendAlone decides whether to declare a lone defense against a lone
// maker. It is a long shot, so all but the strongest hands decline.
func (a *AI) DecideDefendAlone(state *engine.GameState) bool {
	return shouldDefendAlone(state.Hand(a.playerIdx), state.Trump())
}

func shouldDefendAlone(hand []engine.Card, trump engine.Suit) bool {
	return trump != engine.NoSuit && ShapeOf(hand, trump).WorthDefendingAlone()
}

// CreateAIPlayers creates AI players for a game
func CreateAIPlayers(humanPlayer int, difficulty ai.Difficulty) []ai.Player {
	players := make([]ai.Player, 4)

	for i := 0; i < 4; i++ {
		if i == humanPlayer {
			players[i] = nil // Human player slot
		} else {
			name := ai.PlayerNames[i]
			players[i] = New(name, i, difficulty)
		}
	}

	return players
}
