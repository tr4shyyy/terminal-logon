package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	typingDuration  = 30 * time.Second
	typingWordCount = 25
)

var fallbackTypingWords = []string{
	"quick", "amber", "signal", "frame", "planet", "window", "static", "drift",
	"candle", "silver", "pocket", "ribbon", "north", "marble", "studio", "echo",
	"velvet", "racing", "harbor", "pixel", "meadow", "rocket", "lumen", "forest",
	"copper", "thread", "magnet", "future", "breeze", "sprint",
}

var (
	typingWordPoolOnce sync.Once
	typingWordPoolData []string
	typingWordPoolErr  error
	typingRandMu       sync.Mutex
	typingRandomFunc   = func(n int) int {
		typingRandMu.Lock()
		defer typingRandMu.Unlock()
		return rand.Intn(n)
	}
	typingWordPoolFunc = loadTypingWordPool
)

type monkeytypeLanguageFile struct {
	Words []string `json:"words"`
}

type typingAction struct {
	name        string
	description string
}

var typingActions = []typingAction{
	{name: "Restart", description: "Generate a fresh test"},
	{name: "Back", description: "Return to the start page"},
}

type typingSession struct {
	prompt          string
	typed           []rune
	startedAt       time.Time
	finishedAt      time.Time
	duration        time.Duration
	correctKeypress int
	mistakeKeypress int
	mistakeWords    map[string]int
	started         bool
	completed       bool
	timedOut        bool
	recorded        bool
}

func newTypingSession(now time.Time) *typingSession {
	return &typingSession{
		prompt:       buildTypingPrompt(typingWordCount),
		duration:     typingDuration,
		mistakeWords: map[string]int{},
	}
}

func buildTypingPrompt(wordCount int) string {
	if wordCount <= 0 {
		return ""
	}

	pool := typingWordPool()
	words := make([]string, 0, wordCount)
	for i := 0; i < wordCount; i++ {
		words = append(words, nextPromptWord(pool, words))
	}
	return strings.Join(words, " ")
}

func typingWordPool() []string {
	typingWordPoolOnce.Do(func() {
		typingWordPoolData, typingWordPoolErr = typingWordPoolFunc()
		if len(typingWordPoolData) == 0 {
			typingWordPoolData = fallbackTypingWords
		}
	})

	return typingWordPoolData
}

func loadTypingWordPool() ([]string, error) {
	root, err := termLogonDataDir()
	if err != nil {
		return nil, err
	}

	path := filepath.Join(root, "assets", "typing", "english_1k.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var language monkeytypeLanguageFile
	if err := json.Unmarshal(data, &language); err != nil {
		return nil, err
	}

	words := make([]string, 0, len(language.Words))
	for _, word := range language.Words {
		normalized := normalizePromptWord(word)
		if normalized != "" {
			words = append(words, normalized)
		}
	}

	return words, nil
}

func normalizePromptWord(word string) string {
	word = strings.TrimSpace(word)
	if word == "" {
		return ""
	}

	var cleaned []rune
	for _, r := range word {
		if !unicode.IsLetter(r) {
			return ""
		}
		cleaned = append(cleaned, unicode.ToLower(r))
	}

	if len(cleaned) == 0 {
		return ""
	}

	return string(cleaned)
}

func nextPromptWord(pool []string, selected []string) string {
	if len(pool) == 0 {
		return ""
	}

	candidate := pool[typingRandomFunc(len(pool))]
	for attempt := 0; attempt < 100; attempt++ {
		if len(selected) > 0 && candidate == selected[len(selected)-1] {
			candidate = pool[typingRandomFunc(len(pool))]
			continue
		}
		if len(selected) > 1 && candidate == selected[len(selected)-2] {
			candidate = pool[typingRandomFunc(len(pool))]
			continue
		}
		return candidate
	}

	return candidate
}

func (s *typingSession) handleKey(key string, now time.Time) bool {
	if s == nil || key == "" || s.completed {
		return false
	}

	switch key {
	case "backspace", "ctrl+h":
		if len(s.typed) == 0 {
			return false
		}
		s.typed = s.typed[:len(s.typed)-1]
		return true
	}

	runes := []rune(key)
	if len(runes) != 1 || !isTypingRune(runes[0]) || len(s.typed) >= len([]rune(s.prompt)) {
		return false
	}

	if !s.started {
		s.started = true
		s.startedAt = now
	}

	if s.mistakeWords == nil {
		s.mistakeWords = map[string]int{}
	}

	nextRune := normalizeTypingRune(runes[0])
	promptRunes := []rune(s.prompt)
	if len(s.typed) < len(promptRunes) && promptRunes[len(s.typed)] == nextRune {
		s.correctKeypress++
	} else {
		s.mistakeKeypress++
		word := s.wordAtPosition(len(s.typed))
		if word != "" {
			s.mistakeWords[word]++
		}
	}

	s.typed = append(s.typed, nextRune)
	if len(s.typed) == len([]rune(s.prompt)) {
		s.finish(now, false)
	}
	return true
}

func (s *typingSession) advanceTime(now time.Time) {
	if s == nil || !s.started || s.completed {
		return
	}
	if now.Sub(s.startedAt) >= s.duration {
		s.finish(s.startedAt.Add(s.duration), true)
	}
}

func (s *typingSession) finish(now time.Time, timedOut bool) {
	s.completed = true
	s.timedOut = timedOut
	s.finishedAt = now
}

func (s typingSession) elapsed(now time.Time) time.Duration {
	if !s.started {
		return 0
	}
	if s.completed {
		return s.finishedAt.Sub(s.startedAt)
	}
	elapsed := now.Sub(s.startedAt)
	if elapsed < 0 {
		return 0
	}
	if elapsed > s.duration {
		return s.duration
	}
	return elapsed
}

func (s typingSession) remaining(now time.Time) time.Duration {
	remaining := s.duration - s.elapsed(now)
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (s typingSession) correctChars() int {
	prompt := []rune(s.prompt)
	limit := min(len(prompt), len(s.typed))
	correct := 0
	for i := 0; i < limit; i++ {
		if s.typed[i] == prompt[i] {
			correct++
		}
	}
	return correct
}

func (s typingSession) accuracy() int {
	total := s.correctKeypress + s.mistakeKeypress
	if total == 0 {
		return 100
	}
	return int(math.Round(float64(s.correctKeypress) / float64(total) * 100))
}

func (s typingSession) wpm(now time.Time) int {
	elapsed := s.elapsed(now)
	if elapsed <= 0 {
		return 0
	}
	words := float64(s.correctChars()) / 5.0
	minutes := elapsed.Minutes()
	if minutes == 0 {
		return 0
	}
	return int(math.Round(words / minutes))
}

func (s typingSession) rawWPM(now time.Time) int {
	elapsed := s.elapsed(now)
	if elapsed <= 0 {
		return 0
	}
	minutes := elapsed.Minutes()
	if minutes == 0 {
		return 0
	}
	words := float64(s.totalKeypresses()) / 5.0
	return int(math.Round(words / minutes))
}

func (s typingSession) progress() string {
	return fmt.Sprintf("%d/%d chars", len(s.typed), len([]rune(s.prompt)))
}

func (s typingSession) totalKeypresses() int {
	return s.correctKeypress + s.mistakeKeypress
}

func typingStatus(s typingSession) string {
	if !s.started {
		return "Type the prompt. The 30 second timer starts on your first keystroke."
	}
	if s.completed && s.timedOut {
		return fmt.Sprintf("Time up. %d WPM, raw %d, %d%% accuracy. Use h/l and Enter to choose restart or back.", s.wpm(s.finishedAt), s.rawWPM(s.finishedAt), s.accuracy())
	}
	if s.completed {
		return fmt.Sprintf("Test complete. %d WPM, raw %d, %d%% accuracy. Use h/l and Enter to choose restart or back.", s.wpm(s.finishedAt), s.rawWPM(s.finishedAt), s.accuracy())
	}
	return fmt.Sprintf("%s complete. %d%% accuracy so far.", s.progress(), s.accuracy())
}

func renderTypingPrompt(s typingSession, chipStyle, valueStyle lipgloss.Style) string {
	theme := currentTheme()
	prompt := []rune(s.prompt)
	typed := s.typed

	correctStyle := lipgloss.NewStyle().Foreground(theme.bright)
	errorStyle := lipgloss.NewStyle().Foreground(theme.red).Underline(true)
	currentStyle := lipgloss.NewStyle().Foreground(theme.green).Underline(true).Bold(true)
	pendingStyle := valueStyle

	parts := make([]string, 0, len(prompt)+1)
	for i, r := range prompt {
		switch {
		case i < len(typed) && typed[i] == r:
			parts = append(parts, correctStyle.Render(string(r)))
		case i < len(typed):
			parts = append(parts, errorStyle.Render(string(r)))
		case i == len(typed):
			parts = append(parts, currentStyle.Render(string(r)))
		default:
			parts = append(parts, pendingStyle.Render(string(r)))
		}
	}

	typedLine := valueStyle.Render("Typed: " + string(typed))
	if len(typed) == 0 {
		typedLine = valueStyle.Render("Typed: start typing to begin")
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		chipStyle.Render("Prompt"),
		strings.Join(parts, ""),
		"",
		chipStyle.Render("Input"),
		typedLine,
	)
}

func renderTypingStats(s typingSession, chipStyle, labelStyle, valueStyle lipgloss.Style, now time.Time) string {
	rows := []string{
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Timer"), "  ", labelStyle.Render("Remaining"), "  ", valueStyle.Render(formatTypingDuration(s.remaining(now)))),
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Speed"), "  ", labelStyle.Render("WPM"), "  ", valueStyle.Render(fmt.Sprintf("%d", s.wpm(now)))),
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Raw"), "  ", labelStyle.Render("Raw WPM"), "  ", valueStyle.Render(fmt.Sprintf("%d", s.rawWPM(now)))),
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Accuracy"), "  ", labelStyle.Render("Correct"), "  ", valueStyle.Render(fmt.Sprintf("%d%%", s.accuracy()))),
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Progress"), "  ", labelStyle.Render("Prompt"), "  ", valueStyle.Render(s.progress())),
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Errors"), "  ", labelStyle.Render("Mistakes"), "  ", valueStyle.Render(fmt.Sprintf("%d of %d keys", s.mistakeKeypress, s.totalKeypresses()))),
	}

	if s.completed {
		state := "Finished"
		if s.timedOut {
			state = "Time up"
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("State"), "  ", labelStyle.Render("Result"), "  ", valueStyle.Render(state)))
	}

	return strings.Join(rows, "\n")
}

func formatTypingDuration(duration time.Duration) string {
	totalSeconds := int(math.Ceil(duration.Seconds()))
	if totalSeconds < 0 {
		totalSeconds = 0
	}
	return fmt.Sprintf("%02d:%02d", totalSeconds/60, totalSeconds%60)
}

func isTypingRune(r rune) bool {
	return r == ' ' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func normalizeTypingRune(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}

func (s typingSession) wordAtPosition(position int) string {
	promptRunes := []rune(s.prompt)
	if len(promptRunes) == 0 {
		return ""
	}

	if position >= len(promptRunes) {
		position = len(promptRunes) - 1
	}

	if position < 0 {
		position = 0
	}

	if promptRunes[position] == ' ' && position > 0 {
		position--
	}

	start := position
	for start > 0 && promptRunes[start-1] != ' ' {
		start--
	}

	end := position
	for end < len(promptRunes) && promptRunes[end] != ' ' {
		end++
	}

	if end <= start {
		return ""
	}

	return string(promptRunes[start:end])
}

func (s typingSession) result() typingResult {
	missedWords := make(map[string]int, len(s.mistakeWords))
	for word, count := range s.mistakeWords {
		missedWords[word] = count
	}

	return typingResult{
		FinishedAt:  s.finishedAt,
		WPM:         s.wpm(s.finishedAt),
		RawWPM:      s.rawWPM(s.finishedAt),
		Accuracy:    s.accuracy(),
		Mistakes:    s.mistakeKeypress,
		MissedWords: missedWords,
	}
}

func renderTypingView(
	m model,
	titleStyle, cardStyle, chipStyle, labelStyle, valueStyle,
	listItemStyle, selectedItemStyle, actionNameStyle, statusStyle lipgloss.Style,
) string {
	theme := currentTheme()
	if m.typing == nil {
		m.typing = newTypingSession(m.now)
	}

	stageWidth := clamp(m.width-8, 44, 96)
	textWidth := clamp(stageWidth-4, 40, 92)

	summaryCardStyle := lipgloss.NewStyle().
		Background(theme.green).
		Foreground(theme.background).
		Width(stageWidth).
		Padding(0, 2).
		Bold(true)

	typingStageStyle := lipgloss.NewStyle().
		Background(theme.background).
		Border(lipgloss.NormalBorder()).
		BorderForeground(theme.blue).
		Width(stageWidth).
		Padding(1, 2)

	promptLineStyle := lipgloss.NewStyle().
		Foreground(theme.bright).
		Bold(true)

	correctStyle := promptLineStyle
	errorStyle := lipgloss.NewStyle().
		Foreground(theme.red).
		Bold(true)

	currentStyle := lipgloss.NewStyle().
		Foreground(theme.background).
		Background(theme.green).
		Bold(true)

	pendingStyle := lipgloss.NewStyle().
		Foreground(theme.panelAlt).
		Bold(true)

	typedLabelStyle := lipgloss.NewStyle().
		Foreground(theme.blue).
		Bold(true).
		Width(textWidth)

	typedTextStyle := lipgloss.NewStyle().
		Foreground(theme.bright).
		Bold(true).
		Width(textWidth)

	metaStyle := lipgloss.NewStyle().
		Foreground(theme.background)

	auxCardStyle := lipgloss.NewStyle().
		Background(theme.panel).
		Foreground(theme.foreground).
		Width(stageWidth).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.blue)

	typedValue := "start typing to begin"
	if len(m.typing.typed) > 0 {
		typedValue = string(m.typing.typed)
	}

	promptWidth := textWidth
	summary := lipgloss.JoinHorizontal(
		lipgloss.Top,
		titleStyle.Render("TYPING TEST"),
		"  ",
		metaStyle.Render("Timer "+formatTypingDuration(m.typing.remaining(m.now))),
		"   ",
		metaStyle.Render(fmt.Sprintf("WPM %d", m.typing.wpm(m.now))),
		"   ",
		metaStyle.Render(fmt.Sprintf("Raw %d", m.typing.rawWPM(m.now))),
		"   ",
		metaStyle.Render(fmt.Sprintf("Accuracy %d%%", m.typing.accuracy())),
		"   ",
		metaStyle.Render(fmt.Sprintf("Errors %d", m.typing.mistakeKeypress)),
	)

	promptPanel := typingStageStyle.Render(
		lipgloss.JoinVertical(
			lipgloss.Left,
			typedLabelStyle.Render("WORDS"),
			lipgloss.NewStyle().Width(textWidth).Render(
				renderWrappedPrompt(*m.typing, promptWidth, correctStyle, errorStyle, currentStyle, pendingStyle),
			),
			" ",
			typedLabelStyle.Render("TYPED"),
			typedTextStyle.Render(typedValue),
		),
	)

	var actionRows []string
	for i, action := range typingActions {
		actionRows = append(actionRows, renderSelectionRow(i == m.typingAction, "", action.name, action.description, chipStyle, actionNameStyle, valueStyle, listItemStyle, selectedItemStyle))
	}

	footerCard := auxCardStyle.Render(
		lipgloss.JoinVertical(
			lipgloss.Left,
			labelStyle.Render("Stats"),
			renderTypingStats(*m.typing, chipStyle, labelStyle, valueStyle, m.now),
			"",
			labelStyle.Render("History"),
			renderTypingHistory(m.typingProfile, chipStyle, labelStyle, valueStyle),
			"",
			labelStyle.Render("Actions"),
			strings.Join(actionRows, "\n"),
			"",
			labelStyle.Render("Controls"),
			strings.Join([]string{
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Type"), "  ", labelStyle.Render("Input"), "  ", valueStyle.Render("Keep typing; letters no longer trigger commands")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Backspace"), "  ", labelStyle.Render("Correct"), "  ", valueStyle.Render("Fix the line, but mistakes still count in accuracy")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Alt+Enter"), "  ", labelStyle.Render("New Test"), "  ", valueStyle.Render("Start over with a fresh set of words")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("H/L"), "  ", labelStyle.Render("Actions"), "  ", valueStyle.Render("Choose restart or back")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Enter"), "  ", labelStyle.Render("Activate"), "  ", valueStyle.Render("Run the selected action")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Esc"), "  ", labelStyle.Render("Back"), "  ", valueStyle.Render("Return to start page")),
			}, "\n"),
		),
	)

	contentParts := []string{
		summaryCardStyle.Render(summary),
		" ",
		" ",
		promptPanel,
		"",
		renderCommandLine(m, theme, theme.green, stageWidth),
	}

	if m.typingDetails || m.typing.completed {
		contentParts = append(contentParts, "", footerCard)
	}

	content := lipgloss.JoinVertical(lipgloss.Center, contentParts...)
	content = renderGradientSurface(theme, theme.green, content)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func startFreshTypingTest(now time.Time) tea.Cmd {
	return func() tea.Msg {
		return typingRestartMsg{now: now}
	}
}

type typingRestartMsg struct {
	now time.Time
}

func renderTypingResultsView(
	m model,
	titleStyle, cardStyle, chipStyle, labelStyle, valueStyle,
	listItemStyle, selectedItemStyle, actionNameStyle, statusStyle lipgloss.Style,
) string {
	theme := currentTheme()
	if m.typing == nil {
		m.typing = newTypingSession(m.now)
	}

	stageWidth := clamp(m.width-8, 52, 96)

	summaryCardStyle := lipgloss.NewStyle().
		Background(theme.green).
		Foreground(theme.background).
		Width(stageWidth).
		Padding(1, 2).
		Bold(true)

	resultsCardStyle := lipgloss.NewStyle().
		Background(theme.panel).
		Foreground(theme.foreground).
		Width(stageWidth).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.blue)

	var actionRows []string
	for i, action := range typingActions {
		actionRows = append(actionRows, renderSelectionRow(i == m.typingAction, "", action.name, action.description, chipStyle, actionNameStyle, valueStyle, listItemStyle, selectedItemStyle))
	}

	summary := lipgloss.JoinVertical(
		lipgloss.Left,
		titleStyle.Render("RESULTS"),
		valueStyle.Render(fmt.Sprintf("WPM %d   Raw %d   Accuracy %d%%   Mistakes %d", m.typing.wpm(m.typing.finishedAt), m.typing.rawWPM(m.typing.finishedAt), m.typing.accuracy(), m.typing.mistakeKeypress)),
	)

	resultsCard := resultsCardStyle.Render(
		lipgloss.JoinVertical(
			lipgloss.Left,
			labelStyle.Render("This Run"),
			renderTypingStats(*m.typing, chipStyle, labelStyle, valueStyle, m.typing.finishedAt),
			"",
			labelStyle.Render("History"),
			renderTypingHistory(m.typingProfile, chipStyle, labelStyle, valueStyle),
			"",
			labelStyle.Render("Actions"),
			strings.Join(actionRows, "\n"),
			"",
			labelStyle.Render("Controls"),
			strings.Join([]string{
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Alt+Enter"), "  ", labelStyle.Render("New Test"), "  ", valueStyle.Render("Load a fresh set of words")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("H/L"), "  ", labelStyle.Render("Actions"), "  ", valueStyle.Render("Choose restart or back")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Enter"), "  ", labelStyle.Render("Activate"), "  ", valueStyle.Render("Run the selected action")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Esc"), "  ", labelStyle.Render("Back"), "  ", valueStyle.Render("Return to start page")),
			}, "\n"),
		),
	)

	content := lipgloss.JoinVertical(
		lipgloss.Center,
		summaryCardStyle.Render(summary),
		"",
		renderCommandLine(m, theme, theme.green, stageWidth),
		"",
		resultsCard,
	)
	content = renderGradientSurface(theme, theme.green, content)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func renderWrappedPrompt(
	s typingSession,
	maxWidth int,
	correctStyle, errorStyle, currentStyle, pendingStyle lipgloss.Style,
) string {
	promptRunes := []rune(s.prompt)
	if len(promptRunes) == 0 {
		return ""
	}

	type token struct {
		width int
		text  string
	}

	var tokens []token
	var current []string
	currentWidth := 0

	for i, r := range promptRunes {
		part := pendingStyle.Render(string(r))
		switch {
		case i < len(s.typed) && s.typed[i] == r:
			part = correctStyle.Render(string(r))
		case i < len(s.typed):
			part = errorStyle.Render(string(r))
		case i == len(s.typed):
			part = currentStyle.Render(string(r))
		}

		current = append(current, part)
		currentWidth++

		if r == ' ' || i == len(promptRunes)-1 {
			tokens = append(tokens, token{
				width: currentWidth,
				text:  strings.Join(current, ""),
			})
			current = nil
			currentWidth = 0
		}
	}

	var lines []string
	var line strings.Builder
	lineWidth := 0

	for _, token := range tokens {
		if lineWidth > 0 && lineWidth+token.width > maxWidth {
			lines = append(lines, line.String())
			line.Reset()
			lineWidth = 0
		}
		line.WriteString(token.text)
		lineWidth += token.width
	}

	if line.Len() > 0 {
		lines = append(lines, line.String())
	}

	return strings.Join(lines, "\n")
}

func renderTypingHistory(profile typingProfile, chipStyle, labelStyle, valueStyle lipgloss.Style) string {
	if profile.Sessions == 0 {
		return valueStyle.Render("No completed typing sessions yet.")
	}

	rows := []string{
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Best"), "  ", labelStyle.Render("Best WPM"), "  ", valueStyle.Render(fmt.Sprintf("%d", profile.BestWPM))),
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Best"), "  ", labelStyle.Render("Best Raw"), "  ", valueStyle.Render(fmt.Sprintf("%d", profile.BestRawWPM))),
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Best"), "  ", labelStyle.Render("Best Accuracy"), "  ", valueStyle.Render(fmt.Sprintf("%d%%", profile.BestAccuracy))),
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Avg"), "  ", labelStyle.Render("Average WPM"), "  ", valueStyle.Render(fmt.Sprintf("%d", profile.averageWPM()))),
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Avg"), "  ", labelStyle.Render("Average Raw"), "  ", valueStyle.Render(fmt.Sprintf("%d", profile.averageRawWPM()))),
		lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Avg"), "  ", labelStyle.Render("Average Accuracy"), "  ", valueStyle.Render(fmt.Sprintf("%d%%", profile.averageAccuracy()))),
	}

	var missed []string
	for _, item := range profile.topMissedWords(4) {
		missed = append(missed, fmt.Sprintf("%s (%d)", item.Word, item.Count))
	}

	if len(missed) == 0 {
		missed = append(missed, "none yet")
	}

	rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Misses"), "  ", labelStyle.Render("Frequent"), "  ", valueStyle.Render(strings.Join(missed, ", "))))
	return strings.Join(rows, "\n")
}
