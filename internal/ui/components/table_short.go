package components

import (
	"fmt"
	"strings"

	"github.com/BrandonDedolph/euchre/internal/engine"
	"github.com/BrandonDedolph/euchre/internal/ui/theme"
	"github.com/charmbracelet/lipgloss"
)

// ShortTableWidth is the constant width of the short table. It clears the
// dealer's six-card hand (42) plus its flanking arrows (6).
const ShortTableWidth = 52

const shortSeatWidth = 14

// RenderShort renders a condensed table for terminals without the rows for the
// full one: opponents' hands become a row of pips and the four played cards sit
// in a tight diamond. It is always ShortTableWidth wide, and 8 rows tall (12 with
// bigCards, which uses full-size cards).
func (t *TableView) RenderShort(bigCards bool) string {
	cardW, cardH := 5, 3
	if bigCards {
		cardW, cardH = 7, 5
	}
	trickH := cardH * 2
	place := func(w, h int, s string) string {
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, s)
	}

	partner := lipgloss.JoinVertical(lipgloss.Center,
		t.seatName(2)+t.dealerTag(2, " "),
		clip(t.seatPips(2)+" "+renderActionLabel(t.PlayerActions[2], ShortTableWidth), ShortTableWidth))

	var trick string
	if t.Trump == engine.NoSuit && len(t.CurrentTrick) == 0 {
		trick = place(cardW*3+2, trickH, t.shortTurnedCard(bigCards))
	} else {
		slot := func(seat int) string { return place(cardW, cardH, t.shortPlayedCard(seat, bigCards)) }
		trick = lipgloss.JoinHorizontal(lipgloss.Center,
			slot(1), " ", lipgloss.JoinVertical(lipgloss.Center, slot(2), slot(0)), " ", slot(3))
	}

	side := func(seat int, align lipgloss.Position) string {
		lines := []string{
			t.dealerTag(seat, ""),
			clip(t.seatName(seat), shortSeatWidth),
			t.seatPips(seat),
			renderActionLabel(t.PlayerActions[seat], shortSeatWidth),
		}
		return lipgloss.PlaceHorizontal(shortSeatWidth, align, lipgloss.JoinVertical(align, lines...))
	}
	middle := lipgloss.JoinHorizontal(lipgloss.Center,
		side(1, lipgloss.Right), " ", trick, " ", side(3, lipgloss.Left))

	return place(ShortTableWidth, 2, partner) + "\n" + place(ShortTableWidth, trickH, middle)
}

func clip(s string, width int) string {
	return lipgloss.NewStyle().MaxWidth(width).Render(s)
}

// seatName is a seat's name, turn indicator and trick count.
func (t *TableView) seatName(seat int) string {
	indicator := ""
	if t.CurrentPlayer == seat {
		indicator = t.renderTurnIndicator()
	}
	return t.PlayerNames[seat] + indicator + theme.Current.Muted.Render(fmt.Sprintf(" (%d)", t.TricksWon[seat]))
}

func (t *TableView) dealerTag(seat int, prefix string) string {
	if t.Dealer != seat {
		return ""
	}
	return prefix + theme.Current.DealerBadge.Render("DEALER")
}

// seatPips shows a seat's remaining cards as one block per card, padded to a
// constant width.
func (t *TableView) seatPips(seat int) string {
	n := min(t.PlayerHands[seat], 5)
	return theme.Current.CardPattern.Render(strings.Repeat("▮", n)) + strings.Repeat(" ", 5-n)
}

func (t *TableView) shortTurnedCard(bigCards bool) string {
	if t.TurnedCard == (engine.Card{}) {
		return ""
	}
	cv := NewCardView(t.TurnedCard)
	cv.Small = !bigCards
	if t.CardFlipFrames > 0 && t.CardFlipTotal > 0 {
		if bigCards {
			return t.renderFlipAnimation(float64(t.CardFlipTotal-t.CardFlipFrames) / float64(t.CardFlipTotal))
		}
		if t.CardFlipFrames*2 > t.CardFlipTotal { // still face down
			b := theme.Current.Muted.Render
			return b("┌───┐") + "\n" + b("│") + theme.Current.CardPattern.Render("░░░") + b("│") + "\n" + b("└───┘")
		}
	}
	return cv.Render()
}

// shortPlayedCard renders the card a seat has played, or "" if none. The winner
// of a finished trick is crowned; losers fade out as the trick is collected.
func (t *TableView) shortPlayedCard(seat int, bigCards bool) string {
	cards, winner, faded := t.CurrentTrick, t.TrickWinner, false
	if a := t.TrickCollectAnim; a != nil {
		cards, winner = a.Cards, a.Winner
		if seat != winner && a.TotalFrames > 0 {
			progress := float64(a.Frame) / float64(a.TotalFrames)
			if progress >= 0.75 {
				return ""
			}
			faded = progress >= 0.4
		}
	}
	for _, pc := range cards {
		if pc.Player != seat {
			continue
		}
		cv := NewCardView(pc.Card)
		cv.Small = !bigCards
		switch {
		case seat == winner:
			cv.Style = CardStyleTrickWinner
			cv.AccentColor = teamAccent(seat)
		case faded:
			cv.Style = CardStyleDisabled
		}
		return cv.Render()
	}
	return ""
}
