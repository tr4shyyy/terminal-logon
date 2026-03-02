package main

import (
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestBuildTypingPromptWordCount(t *testing.T) {
	resetTypingWordPoolForTest(t, []string{"alpha", "beta", "gamma", "delta"}, []int{0, 0, 1, 1, 2, 2, 3})
	prompt := buildTypingPrompt(5)
	parts := strings.Split(prompt, " ")

	if len(parts) != 5 {
		t.Fatalf("expected 5 words, got %d in %q", len(parts), prompt)
	}

	for i := 1; i < len(parts); i++ {
		if parts[i] == parts[i-1] {
			t.Fatalf("expected no immediate repeated words, got %q in %q", parts[i], prompt)
		}
	}
}

func TestTypingSessionHandleKeyAndBackspace(t *testing.T) {
	session := &typingSession{
		prompt:   "abc",
		duration: typingDuration,
	}
	now := time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)

	if !session.handleKey("A", now) {
		t.Fatalf("expected first key to be accepted")
	}
	if !session.started {
		t.Fatalf("expected session to start on first key")
	}
	if got := string(session.typed); got != "a" {
		t.Fatalf("expected lowercase input to be stored, got %q", got)
	}

	if !session.handleKey("backspace", now.Add(time.Second)) {
		t.Fatalf("expected backspace to remove input")
	}
	if got := string(session.typed); got != "" {
		t.Fatalf("expected typed runes to be cleared, got %q", got)
	}
	if session.accuracy() != 100 {
		t.Fatalf("expected accuracy to remain 100 with no mistakes, got %d", session.accuracy())
	}
}

func TestTypingAccuracyCountsCorrectedMistakes(t *testing.T) {
	session := &typingSession{
		prompt:   "abc",
		duration: typingDuration,
	}
	now := time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)

	session.handleKey("a", now)
	session.handleKey("x", now.Add(time.Second))
	session.handleKey("backspace", now.Add(2*time.Second))
	session.handleKey("b", now.Add(3*time.Second))

	if got := string(session.typed); got != "ab" {
		t.Fatalf("expected corrected buffer to be %q, got %q", "ab", got)
	}
	if session.mistakeKeypress != 1 {
		t.Fatalf("expected 1 mistake to be recorded, got %d", session.mistakeKeypress)
	}
	if session.accuracy() != 67 {
		t.Fatalf("expected accuracy 67 after one corrected mistake, got %d", session.accuracy())
	}
}

func TestTypingSessionCompletesOnTimeout(t *testing.T) {
	start := time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)
	session := &typingSession{
		prompt:     "abc",
		typed:      []rune("ab"),
		started:    true,
		startedAt:  start,
		duration:   2 * time.Second,
		completed:  false,
		timedOut:   false,
		finishedAt: time.Time{},
	}

	session.advanceTime(start.Add(3 * time.Second))

	if !session.completed {
		t.Fatalf("expected session to complete on timeout")
	}
	if !session.timedOut {
		t.Fatalf("expected timedOut to be true after timeout")
	}
	if session.finishedAt.Sub(start) != 2*time.Second {
		t.Fatalf("expected finish time at duration boundary, got %s", session.finishedAt.Sub(start))
	}
}

func TestTypingScreenAllowsSingleLetterInput(t *testing.T) {
	start := time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)
	for _, input := range []string{"q", "h", "l", "r", "s", "t", "w"} {
		session := &typingSession{
			prompt:   "quick",
			duration: typingDuration,
		}

		m := model{
			now:    start,
			screen: screenTyping,
			typing: session,
		}

		updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(input)})
		nextModel, ok := updated.(model)
		if !ok {
			t.Fatalf("expected model type, got %T", updated)
		}
		if cmd != nil {
			t.Fatalf("expected no command when typing %q in typing screen", input)
		}
		if got := string(nextModel.typing.typed); got != input {
			t.Fatalf("expected %q to be recorded as typing input, got %q", input, got)
		}
	}
}

func TestTypingScreenEnterRevealsDetailsBeforeActions(t *testing.T) {
	start := time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)
	m := model{
		now:           start,
		screen:        screenTyping,
		typing:        newTypingSession(start),
		typingAction:  1,
		typingDetails: false,
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	nextModel, ok := updated.(model)
	if !ok {
		t.Fatalf("expected model type, got %T", updated)
	}
	if cmd != nil {
		t.Fatalf("expected no action command when revealing typing details")
	}
	if !nextModel.typingDetails {
		t.Fatalf("expected enter to reveal typing details")
	}
	if nextModel.screen != screenTyping {
		t.Fatalf("expected to remain on typing screen, got %v", nextModel.screen)
	}
}

func TestTypingScreenAltEnterStartsFreshTest(t *testing.T) {
	resetTypingWordPoolForTest(t, []string{"alpha", "beta", "gamma", "delta"}, []int{0, 1, 2, 3, 3, 2, 1, 0})
	start := time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)
	original := &typingSession{
		prompt:       "old words stay gone",
		duration:     typingDuration,
		mistakeWords: map[string]int{},
	}

	m := model{
		now:    start,
		screen: screenTyping,
		typing: original,
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter, Alt: true})
	nextModel, ok := updated.(model)
	if !ok {
		t.Fatalf("expected model type, got %T", updated)
	}
	if cmd == nil {
		t.Fatalf("expected restart command for alt+enter")
	}

	restarted, restartCmd := nextModel.Update(typingRestartMsg{now: start})
	finalModel, ok := restarted.(model)
	if !ok {
		t.Fatalf("expected model type after restart msg, got %T", restarted)
	}
	if restartCmd != nil {
		t.Fatalf("expected no follow-up command from typing restart msg")
	}
	if finalModel.screen != screenTyping {
		t.Fatalf("expected to remain on typing screen, got %v", finalModel.screen)
	}
	if finalModel.typing == nil || finalModel.typing.prompt == original.prompt {
		t.Fatalf("expected alt+enter to load a new prompt")
	}
}

func TestFinalizeTypingSessionTransitionsToResultsScreen(t *testing.T) {
	start := time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)
	m := model{
		now:    start,
		screen: screenTyping,
		typing: &typingSession{
			prompt:          "abc",
			typed:           []rune("abc"),
			started:         true,
			completed:       true,
			startedAt:       start,
			finishedAt:      start.Add(3 * time.Second),
			duration:        typingDuration,
			correctKeypress: 3,
			mistakeWords:    map[string]int{},
		},
		typingProfile: typingProfile{MissedWords: map[string]int{}},
	}

	cmd := m.finalizeTypingSession()
	if cmd == nil {
		t.Fatalf("expected save command when finalizing a completed typing session")
	}
	if m.screen != screenTypingResults {
		t.Fatalf("expected screenTypingResults, got %v", m.screen)
	}
	if !m.typing.recorded {
		t.Fatalf("expected typing session to be marked recorded")
	}
}

func resetTypingWordPoolForTest(t *testing.T, pool []string, picks []int) {
	t.Helper()

	originalPoolFunc := typingWordPoolFunc
	originalRandomFunc := typingRandomFunc
	originalOnce := typingWordPoolOnce
	originalData := typingWordPoolData
	originalErr := typingWordPoolErr

	index := 0
	typingWordPoolFunc = func() ([]string, error) {
		return pool, nil
	}
	typingRandomFunc = func(n int) int {
		value := picks[index%len(picks)]
		index++
		return value % n
	}
	typingWordPoolOnce = sync.Once{}
	typingWordPoolData = nil
	typingWordPoolErr = nil

	t.Cleanup(func() {
		typingWordPoolFunc = originalPoolFunc
		typingRandomFunc = originalRandomFunc
		typingWordPoolOnce = originalOnce
		typingWordPoolData = originalData
		typingWordPoolErr = originalErr
	})
}
