package rule_based

import "github.com/BrandonDedolph/euchre/internal/engine"

// deal is one complete, imagined arrangement of the cards. Seats sitting out
// have out set and their cards are ignored.
type deal struct {
	hands [4][]engine.Card
	out   [4]bool
}

// playOut finishes a hand with every seat using the sound strategy, starting
// from trick t with seat next to act, and returns the tricks won by each team
// from here on. It consumes d.hands.
func (d *deal) playOut(t table, next int) (won [2]int) {
	active := 0
	for _, o := range d.out {
		if !o {
			active++
		}
	}
	for {
		for t.size < active {
			for d.out[next] {
				next = (next + 1) % 4
			}
			if len(d.hands[next]) == 0 {
				return won
			}
			c := soundChoice(d.hands[next], &t, next)
			d.remove(next, c)
			t.play(next, c)
			next = (next + 1) % 4
		}
		won[engine.Team(t.bestSeat)]++
		next = t.bestSeat
		t = newTable(t.trump)
	}
}

// clone copies the deal so that playing it out leaves the original intact.
func (d *deal) clone() deal {
	w := *d
	cards := make([]engine.Card, 4*6)
	for s, h := range d.hands {
		w.hands[s] = append(cards[s*6:s*6:s*6+6], h...)
	}
	return w
}

func (d *deal) remove(seat int, c engine.Card) {
	h := d.hands[seat]
	for i := range h {
		if h[i] == c {
			h[i] = h[len(h)-1]
			d.hands[seat] = h[:len(h)-1]
			return
		}
	}
}

// contract describes who called trump and how the hand will be scored.
type contract struct {
	trump engine.Suit
	maker int
	alone bool
	// loneDefender is the seat defending alone, or -1.
	loneDefender int
}

// points returns the score to team when the makers finish with makerTricks,
// negative when the other side scores.
func (c contract) points(makerTricks, team int) int {
	pts := 1
	switch {
	case makerTricks < 3 && c.loneDefender >= 0:
		pts = -4
	case makerTricks < 3:
		pts = -2
	case makerTricks == 5 && c.alone:
		pts = 4
	case makerTricks == 5:
		pts = 2
	}
	if engine.Team(c.maker) != team {
		return -pts
	}
	return pts
}

// playContract plays a whole hand under a contract and returns the makers'
// tricks. d is copied, so the caller can reuse it.
func (d *deal) playContract(c contract, dealer int, turned engine.Card, orderedUp bool) int {
	w := d.clone()
	if orderedUp {
		w.hands[dealer] = afterPickup(w.hands[dealer], turned)
	}
	if c.alone {
		w.out[engine.Partner(c.maker)] = true
	}
	if c.loneDefender >= 0 {
		w.out[engine.Partner(c.loneDefender)] = true
	}
	leader := (dealer + 1) % 4
	if c.alone {
		leader = (c.maker + 1) % 4 // left of the lone hand leads
	}
	won := w.playOut(newTable(c.trump), leader)
	return won[engine.Team(c.maker)]
}
