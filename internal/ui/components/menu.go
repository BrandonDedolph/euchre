package components

import (
	"strings"

	"github.com/BrandonDedolph/euchre/internal/ui/theme"
	"github.com/charmbracelet/lipgloss"
)

// MenuItem represents a menu option
type MenuItem struct {
	Label       string
	Description string
	Disabled    bool
	Action      func()
}

// Menu represents a selectable menu
type Menu struct {
	Title    string
	Items    []MenuItem
	Selected int
}

// NewMenu creates a new menu
func NewMenu(title string, items []MenuItem) *Menu {
	return &Menu{
		Title:    title,
		Items:    items,
		Selected: 0,
	}
}

// MoveUp moves selection up
func (m *Menu) MoveUp() {
	if m.Selected > 0 {
		m.Selected--
		// Skip disabled items
		for m.Selected > 0 && m.Items[m.Selected].Disabled {
			m.Selected--
		}
	}
}

// MoveDown moves selection down
func (m *Menu) MoveDown() {
	if m.Selected < len(m.Items)-1 {
		m.Selected++
		// Skip disabled items
		for m.Selected < len(m.Items)-1 && m.Items[m.Selected].Disabled {
			m.Selected++
		}
	}
}

// CurrentItem returns the currently selected item
func (m *Menu) CurrentItem() *MenuItem {
	if m.Selected >= 0 && m.Selected < len(m.Items) {
		return &m.Items[m.Selected]
	}
	return nil
}

// Render returns the visual representation of the menu
func (m *Menu) Render() string {
	var sb strings.Builder

	if m.Title != "" {
		sb.WriteString(theme.Current.Title.Render(m.Title))
		sb.WriteString("\n\n")
	}

	// Fixed description area at top. Height is pinned to 2 rows so that
	// descriptions which wrap to a second line don't change the menu's overall
	// height as the selection moves — otherwise the centered menu jumps.
	descStyle := lipgloss.NewStyle().
		Width(44).
		Height(2).
		Foreground(theme.Current.Subtitle.GetForeground())

	desc := ""
	if m.Selected >= 0 && m.Selected < len(m.Items) {
		desc = m.Items[m.Selected].Description
	}
	sb.WriteString(descStyle.Render(desc))
	sb.WriteString("\n\n")
	sb.WriteString(m.RenderItems())

	return sb.String()
}

// RenderItems returns just the selectable rows, without the title or the
// description of the current item (used where space is tight).
func (m *Menu) RenderItems() string {
	lines := make([]string, len(m.Items))
	for i, item := range m.Items {
		var line string
		if i == m.Selected {
			line = theme.Current.MenuItemSelected.Render("> " + item.Label)
		} else if item.Disabled {
			line = theme.Current.MenuItemDisabled.Render("  " + item.Label)
		} else {
			line = theme.Current.MenuItem.Render("  " + item.Label)
		}

		lines[i] = line
	}

	return strings.Join(lines, "\n")
}
