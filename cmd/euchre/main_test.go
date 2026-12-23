package main

import (
	"io"
	"testing"

	"github.com/BrandonDedolph/euchre/internal/app"
	tea "github.com/charmbracelet/bubbletea"
)

func runCLI(args ...string) (launched tea.Model, err error) {
	c := newCLI(func(m tea.Model) error { launched = m; return nil })
	c.Writer, c.ErrWriter = io.Discard, io.Discard
	err = c.Run(append([]string{"euchre"}, args...))
	return launched, err
}

func TestCommandsLaunch(t *testing.T) {
	menu, err := runCLI()
	if err != nil || menu == nil {
		t.Fatalf("euchre: launched %v, err %v", menu, err)
	}
	if menu.(*app.App).Init() != nil {
		t.Error("euchre should open the idle main menu")
	}
	game, err := runCLI("play")
	if err != nil || game == nil {
		t.Fatalf("euchre play: launched %v, err %v", game, err)
	}
	if game.(*app.App).Init() == nil {
		t.Error("euchre play should start dealing at once")
	}
}

func TestUnknownCommandsFail(t *testing.T) {
	for _, args := range [][]string{{"bogus"}, {"play", "bogus"}, {"rules", "bogus"}} {
		if launched, err := runCLI(args...); err == nil || launched != nil {
			t.Errorf("euchre %v: err %v, launched %v", args, err, launched != nil)
		}
	}
}
