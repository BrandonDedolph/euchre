package app

import (
	"github.com/BrandonDedolph/euchre/internal/ai"
	"github.com/BrandonDedolph/euchre/internal/ui/components"
	"github.com/BrandonDedolph/euchre/internal/ui/theme"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// MainMenu is the main menu screen
type MainMenu struct {
	menu   *components.Menu
	width  int
	height int
}

// NewMainMenu creates a new main menu
func NewMainMenu() *MainMenu {
	items := []components.MenuItem{
		{
			Label:       "Play Game",
			Description: "Start a new game against AI opponents",
		},
		{
			Label:       "Learn to Play",
			Description: "Guided lessons on the rules of Euchre",
		},
		{
			Label:       "Interactive Tutorial",
			Description: "Play a real, randomly-dealt hand with a coach guiding each move",
		},
		{
			Label:       "Quick Reference",
			Description: "View rules and card rankings",
		},
		{
			Label:       "Quit",
			Description: "Exit the application",
		},
	}

	return &MainMenu{
		menu: components.NewMenu("", items),
	}
}

// Init implements tea.Model
func (m *MainMenu) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model
func (m *MainMenu) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			m.menu.MoveUp()
		case "down", "j":
			m.menu.MoveDown()
		case "enter", " ":
			return m.handleSelect()
		case "q", "esc":
			return m, Quit()
		}
	}

	return m, nil
}

// handleSelect handles menu selection
func (m *MainMenu) handleSelect() (tea.Model, tea.Cmd) {
	item := m.menu.CurrentItem()
	if item == nil || item.Disabled {
		return m, nil
	}

	switch m.menu.Selected {
	case 0: // Play Game
		return m, Navigate(ScreenGameSetup)
	case 1: // Learn to Play
		return m, Navigate(ScreenLearningJourney)
	case 2: // Interactive Tutorial — a real random hand with coaching
		return m, NavigateWithData(ScreenGamePlay, GameSettings{Variant: "Standard", Tutorial: true, Difficulty: ai.DifficultyMedium})
	case 3: // Quick Reference
		return m, Navigate(ScreenQuickReference)
	case 4: // Quit
		return m, Quit()
	}

	return m, nil
}

// View implements tea.Model
func (m *MainMenu) View() string {
	width, height := screenSize(m.width, m.height)

	// ASCII art title (each line padded to same width)
	title := `███████╗██╗   ██╗ ██████╗██╗  ██╗██████╗ ███████╗
██╔════╝██║   ██║██╔════╝██║  ██║██╔══██╗██╔════╝
█████╗  ██║   ██║██║     ███████║██████╔╝█████╗
██╔══╝  ██║   ██║██║     ██╔══██║██╔══██╗██╔══╝
███████╗╚██████╔╝╚██████╗██║  ██║██║  ██║███████╗
╚══════╝ ╚═════╝  ╚═════╝╚═╝  ╚═╝╚═╝  ╚═╝╚══════╝`

	titleStyle := theme.Current.Primary.Bold(true)
	subtitle := theme.Current.Subtitle.Render("Learn and play the classic trick-taking card game")
	menuBox := theme.Current.ContentBox.Width(48).Render(m.menu.Render())
	help := theme.Current.Help.Render("↑/↓ or j/k: Navigate • Enter: Select • Esc: Quit")
	smallTitle := titleStyle.Render("E U C H R E")

	return framedScreen(width, height,
		lipgloss.JoinVertical(lipgloss.Center, titleStyle.Render(title), subtitle, "", menuBox, "", help),
		lipgloss.JoinVertical(lipgloss.Center, smallTitle, subtitle, "", menuBox, "", help),
		lipgloss.JoinVertical(lipgloss.Center, smallTitle, "", m.menu.RenderItems(), "",
			theme.Current.Help.Render("Enter: Select • Esc: Quit")),
	)
}
