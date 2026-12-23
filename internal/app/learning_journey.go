package app

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/BrandonDedolph/euchre/internal/engine"
	"github.com/BrandonDedolph/euchre/internal/tutorial"
	_ "github.com/BrandonDedolph/euchre/internal/tutorial/content" // Register lessons
	"github.com/BrandonDedolph/euchre/internal/ui/components"
	"github.com/BrandonDedolph/euchre/internal/ui/theme"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// JourneyPhase represents the current phase of the learning journey
type JourneyPhase int

const (
	PhaseWelcome JourneyPhase = iota
	PhaseLessonContent
	PhaseCompletion
)

// LearningJourney is the guided learning experience screen
type LearningJourney struct {
	phase          JourneyPhase
	allLessons     []*tutorial.Lesson
	currentLesson  int
	currentSection int
	scroll         int
	width          int
	height         int

	// Visual section support
	visualView *components.LessonVisualView
	animCtrl   *components.AnimationController
}

// NewLearningJourney creates a new learning journey screen
func NewLearningJourney() *LearningJourney {
	return &LearningJourney{
		phase:          PhaseWelcome,
		allLessons:     tutorial.AllInOrder(),
		currentLesson:  0,
		currentSection: 0,
	}
}

// Init implements tea.Model
func (lj *LearningJourney) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model
func (lj *LearningJourney) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		lj.width = msg.Width
		lj.height = msg.Height
		lj.scroll = clampScroll(lj.scroll, lj.maxScroll())

	case components.AnimTickMsg:
		// Handle animation tick
		if lj.animCtrl != nil {
			return lj, lj.animCtrl.Tick()
		}

	case tea.KeyMsg:
		if d := scrollDelta(msg.String()); d != 0 {
			lj.scroll = clampScroll(lj.scroll+d, lj.maxScroll())
			return lj, nil
		}
		switch lj.phase {
		case PhaseWelcome:
			return lj.updateWelcome(msg)
		case PhaseLessonContent:
			return lj.updateLessonContent(msg)
		case PhaseCompletion:
			return lj.updateCompletion(msg)
		}
	}

	return lj, nil
}

func (lj *LearningJourney) updateWelcome(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter", " ":
		lj.phase = PhaseLessonContent
		lj.scroll = 0
		lj.setupVisualSection()
	case "q", "esc":
		return lj, Navigate(ScreenMainMenu)
	}
	return lj, nil
}

func (lj *LearningJourney) updateLessonContent(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter", " ", "right", "l", "n":
		// If we have an animation that needs user input, advance it
		if lj.animCtrl != nil && lj.animCtrl.NeedsUserInput() {
			return lj, lj.animCtrl.Advance()
		}
		// If we have a visual sequence that's not complete, advance it
		if lj.visualView != nil && !lj.visualView.IsSequenceComplete() {
			lj.visualView.AdvanceSequence()
			return lj, nil
		}
		return lj.advanceContent()
	case "left", "h", "b":
		return lj.goBack()
	case "q", "esc":
		return lj, Navigate(ScreenMainMenu)
	}
	return lj, nil
}

func (lj *LearningJourney) updateCompletion(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter", " ", "p":
		// The highlighted "Start Playing" button
		return lj, Navigate(ScreenGameSetup)
	case "r":
		// Restart journey
		lj.phase = PhaseWelcome
		lj.currentLesson = 0
		lj.currentSection = 0
		lj.scroll = 0
	case "q", "esc":
		return lj, Navigate(ScreenMainMenu)
	}
	return lj, nil
}

func (lj *LearningJourney) advanceContent() (tea.Model, tea.Cmd) {
	if len(lj.allLessons) == 0 {
		return lj, nil
	}

	lesson := lj.allLessons[lj.currentLesson]
	sectionCount := lesson.SectionCount()

	if lj.currentSection < sectionCount-1 {
		// More sections in this lesson
		lj.currentSection++
		lj.scroll = 0
		lj.setupVisualSection()
		return lj, nil
	}

	// Finished this lesson
	if lj.currentLesson < len(lj.allLessons)-1 {
		// Move to next lesson
		lj.currentLesson++
		lj.currentSection = 0
		lj.scroll = 0
		lj.setupVisualSection()
		return lj, nil
	}

	// Journey complete!
	lj.phase = PhaseCompletion
	lj.scroll = 0
	lj.visualView = nil
	lj.animCtrl = nil
	return lj, nil
}

func (lj *LearningJourney) goBack() (tea.Model, tea.Cmd) {
	if lj.currentSection > 0 {
		// Previous section in this lesson
		lj.currentSection--
		lj.scroll = 0
		lj.setupVisualSection()
		return lj, nil
	}

	if lj.currentLesson > 0 {
		// Go to last section of previous lesson
		lj.currentLesson--
		prevLesson := lj.allLessons[lj.currentLesson]
		lj.currentSection = prevLesson.SectionCount() - 1
		lj.scroll = 0
		lj.setupVisualSection()
		return lj, nil
	}

	// At the very beginning - go back to welcome
	lj.phase = PhaseWelcome
	lj.scroll = 0
	lj.visualView = nil
	lj.animCtrl = nil
	return lj, nil
}

// setupVisualSection initializes the visual view for the current section
func (lj *LearningJourney) setupVisualSection() {
	lj.visualView = nil
	lj.animCtrl = nil

	if len(lj.allLessons) == 0 {
		return
	}

	lesson := lj.allLessons[lj.currentLesson]
	if !lesson.HasVisuals() {
		return
	}

	visualSection := lesson.GetVisualSection(lj.currentSection)
	if visualSection == nil || visualSection.Visual == nil {
		return
	}

	lj.visualView = components.NewLessonVisualView(visualSection.Visual, lessonBoxWidth, lessonBoxMinHeight)

	// If the visual has a sequence, set up the animation controller
	if len(visualSection.Visual.Sequence) > 0 {
		lj.animCtrl = components.NewAnimationController(visualSection.Visual.Sequence)
	}
}

// Lesson content box geometry (inside the border). The width is constant so the
// box doesn't change size between sections; it only shrinks on narrow terminals.
const (
	lessonBoxWidth     = 60
	lessonBoxMinHeight = 10
)

// View implements tea.Model
func (lj *LearningJourney) View() string {
	width, height := screenSize(lj.width, lj.height)
	header, body, footer, _ := lj.layout(width, height)
	return pageScreen(width, height, header, body, footer)
}

// maxScroll returns how far the current page can scroll at the current size.
func (lj *LearningJourney) maxScroll() int {
	_, _, _, maxOffset := lj.layout(screenSize(lj.width, lj.height))
	return maxOffset
}

// layout renders the current page's parts, along with its maximum scroll offset.
func (lj *LearningJourney) layout(width, height int) (header, body, footer string, maxOffset int) {
	switch lj.phase {
	case PhaseLessonContent:
		return lj.layoutLesson(width, height)
	case PhaseCompletion:
		return lj.layoutSimple(height, "", lj.completionTitle(), lj.completionBody(),
			"Enter: Play game • r: Review lessons • Esc: Main menu")
	default:
		return lj.layoutSimple(height, lj.welcomeCards(), lj.welcomeTitle(), lj.welcomeBody(),
			"Enter: Start • Esc: Back to menu")
	}
}

// layoutSimple lays out a page without a content box: the decoration is shown
// only when there is room for it, and the body scrolls if it still doesn't fit.
func (lj *LearningJourney) layoutSimple(height int, decoration, title, content, help string) (header, body, footer string, maxOffset int) {
	header = title
	footer = theme.Current.Help.Render(help)
	rows := height - lipgloss.Height(header) - lipgloss.Height(footer)
	if decoration != "" {
		if extra := lipgloss.Height(decoration) + 1; lipgloss.Height(content) <= rows-extra {
			header = lipgloss.JoinVertical(lipgloss.Center, decoration, "", title)
			rows -= extra
		}
	}
	window, hint, maxOffset := fitScroll(content, rows, lj.scroll)
	if hint != "" {
		window = lipgloss.JoinVertical(lipgloss.Center, window, hint)
	}
	return header, window, footer, maxOffset
}

func (lj *LearningJourney) renderSectionProgress(total, current int) string {
	if total <= 1 {
		return ""
	}

	filled := current + 1
	barWidth := 20
	filledWidth := (filled * barWidth) / total
	emptyWidth := barWidth - filledWidth

	bar := strings.Repeat("█", filledWidth) + strings.Repeat("░", emptyWidth)

	progressStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#3498DB"))

	return progressStyle.Render(bar) + theme.Current.Muted.Render(" Section "+string(rune('0'+current+1))+" of "+string(rune('0'+total)))
}

// welcomeCards renders the four jacks that decorate the welcome page.
func (lj *LearningJourney) welcomeCards() string {
	suits := []engine.Suit{engine.Spades, engine.Hearts, engine.Diamonds, engine.Clubs}
	views := make([]string, len(suits))
	for i, suit := range suits {
		views[i] = components.NewCardView(engine.Card{Suit: suit, Rank: engine.Jack}).Render()
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, views...)
}

func (lj *LearningJourney) welcomeTitle() string {
	return lipgloss.JoinVertical(lipgloss.Center,
		theme.Current.Primary.Bold(true).Render("Learn to Play Euchre"),
		theme.Current.LessonText.Render("Master America's favorite trick-taking card game"))
}

// welcomeBody renders the lesson list, time estimate and start button.
func (lj *LearningJourney) welcomeBody() string {
	numberStyle := theme.Current.Primary.Bold(true)
	rows := make([]string, len(lj.allLessons))
	for i, lesson := range lj.allLessons {
		rows[i] = numberStyle.Render(fmt.Sprintf("%d.", i+1)) + " " + theme.Current.LessonText.Render(lesson.Title)
	}
	list := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.ColBlue).
		Padding(1, 4).
		Render(strings.Join(rows, "\n"))

	return lipgloss.JoinVertical(lipgloss.Center,
		list,
		"",
		theme.Current.Muted.Render("◷ About 10 minutes"),
		"",
		journeyButton("▶ Start Learning"),
	)
}

// journeyButton renders the action that Enter triggers on a page.
func journeyButton(label string) string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(lipgloss.Color("#27AE60")).
		Padding(0, 4).
		Bold(true).
		Render(label)
}

// layoutLesson lays out one lesson section. The section title, progress and
// navigation hints stay put; only the inside of the content box scrolls.
func (lj *LearningJourney) layoutLesson(width, height int) (header, body, footer string, maxOffset int) {
	if len(lj.allLessons) == 0 {
		return "", "No lessons available", theme.Current.Help.Render("Esc: Exit"), 0
	}
	lesson := lj.allLessons[lj.currentLesson]

	progress := components.NewJourneyProgress(len(lj.allLessons), lj.currentLesson)
	header = lipgloss.JoinVertical(lipgloss.Center,
		progress.Render(),
		theme.Current.Primary.Render(fmt.Sprintf("Lesson %d of %d", lj.currentLesson+1, len(lj.allLessons))))

	boxWidth := max(min(lessonBoxWidth, width-2), 10)
	textWidth := boxWidth - 4 // horizontal padding
	title, content := lj.sectionContent(lesson, textWidth)

	// Rows left for the inside of the box after the header, footer, section
	// title, borders, section progress and navigation hints.
	rows := max(height-lipgloss.Height(header)-6, 1)
	vPad := 1
	if lipgloss.Height(content)+2*vPad > rows {
		vPad = 0 // spend the padding on content before resorting to scrolling
	}
	window, hint, maxOffset := fitScroll(content, rows-2*vPad, lj.scroll)

	minHeight := min(lessonBoxMinHeight, rows)
	if hint != "" {
		minHeight = 0 // a scrolling box already fills the space
	}
	box := lipgloss.NewStyle().
		Width(boxWidth).
		Height(minHeight).
		Padding(vPad, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.ColBlue).
		Render(window)

	parts := []string{theme.Current.Primary.Bold(true).Render(title), box}
	help := "←/→: Navigate • Esc: Exit"
	if hint != "" {
		parts = append(parts, hint)
		help = "←/→: Navigate • ↑/↓: Scroll • Esc: Exit"
	}
	parts = append(parts,
		lj.renderSectionProgress(lesson.SectionCount(), lj.currentSection),
		lj.renderNavHints(lesson))

	return header, lipgloss.JoinVertical(lipgloss.Center, parts...), theme.Current.Help.Render(help), maxOffset
}

// sectionContent returns the current section's title and its content, wrapped to
// textWidth, for both text and visual lessons.
func (lj *LearningJourney) sectionContent(lesson *tutorial.Lesson, textWidth int) (title, content string) {
	wrap := func(s string) string {
		return lipgloss.NewStyle().Width(textWidth).Render(colorizeCards(s))
	}

	if section := lesson.GetSection(lj.currentSection); section != nil {
		return section.Title, wrap(section.Content)
	}
	section := lesson.GetVisualSection(lj.currentSection)
	if section == nil {
		return "", "No section available"
	}

	var parts []string
	if section.TextBefore != "" {
		parts = append(parts, wrap(section.TextBefore))
	}
	if lj.visualView != nil {
		lj.visualView.Width = textWidth
		parts = append(parts, lipgloss.PlaceHorizontal(textWidth, lipgloss.Center, lj.visualView.Render()))
	}
	if section.TextAfter != "" {
		parts = append(parts, wrap(section.TextAfter))
	}
	return section.Title, strings.Join(parts, "\n\n")
}

// renderNavHints returns navigation hints based on current position
func (lj *LearningJourney) renderNavHints(lesson *tutorial.Lesson) string {
	sectionCount := lesson.SectionCount()
	var navHints string
	if lj.currentLesson == 0 && lj.currentSection == 0 {
		navHints = "                              Continue →"
	} else if lj.currentLesson == len(lj.allLessons)-1 && lj.currentSection == sectionCount-1 {
		navHints = "← Back                        Finish"
	} else {
		navHints = "← Back                        Continue →"
	}
	return theme.Current.Muted.Render(navHints)
}

func (lj *LearningJourney) completionTitle() string {
	return theme.Current.Success.Bold(true).Render("Journey Complete!")
}

// completionBody renders the congratulations, progress and play button.
func (lj *LearningJourney) completionBody() string {
	message := theme.Current.LessonText.Align(lipgloss.Center).Render(`Congratulations!

You've completed all the lessons and
are ready to play Euchre!`)

	n := len(lj.allLessons)
	checks := strings.TrimSpace(strings.Repeat("✓   ", n))

	return lipgloss.JoinVertical(lipgloss.Center,
		"",
		message,
		"",
		components.NewJourneyProgress(n, n).RenderCompact(),
		theme.Current.Success.Render(checks),
		"",
		journeyButton("▶ Start Playing"),
	)
}

// colorizeCards applies red coloring to hearts/diamonds and their card notations
func colorizeCards(text string) string {
	// Match card notations like "J♥", "A♦", "10♥", "9♦" etc.
	// Also match standalone suit symbols
	cardPattern := regexp.MustCompile(`(\d{1,2}|[JQKA])?([♥♦])`)

	return cardPattern.ReplaceAllStringFunc(text, func(match string) string {
		return theme.Current.CardRed.Render(match)
	})
}
