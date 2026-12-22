package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestParticleBackgroundPreservesContent(t *testing.T) {
	const content = "┌──┐\n│界│\n└──┘"
	theme := currentTheme()
	first := renderParticleBackground(100, 35, theme, content, 0)
	next := renderParticleBackground(100, 35, theme, content, 5)
	if first == next || !strings.ContainsAny(first, "·•") {
		t.Fatal("expected visible particles to move between frames")
	}
	for _, frame := range []string{first, next} {
		if width, height := lipgloss.Size(frame); width != 100 || height != 35 {
			t.Fatalf("frame size = %dx%d, want 100x35", width, height)
		}
		rows := strings.Split(frame, "\n")
		for i, line := range strings.Split(content, "\n") {
			if got := ansi.Strip(ansi.Cut(rows[16+i], 48, 52)); got != line {
				t.Fatalf("foreground row %d = %q, want %q", i, got, line)
			}
		}
	}
	if got := renderParticleBackground(3, 2, theme, content, 0); got != lipgloss.Place(3, 2, lipgloss.Center, lipgloss.Center, content) {
		t.Fatal("expected the normal layout when the window is too small")
	}
}
