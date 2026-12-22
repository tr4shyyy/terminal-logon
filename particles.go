package main

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func particleTickCmd(active bool) tea.Cmd {
	delay := time.Second
	if active {
		delay = 140 * time.Millisecond
	}
	return tea.Tick(delay, func(time.Time) tea.Msg { return particleTickMsg{} })
}

func renderParticleBackground(width, height int, theme appTheme, content string, frame int) string {
	contentWidth, contentHeight := lipgloss.Size(content)
	if width <= 0 || height <= 0 || width < contentWidth || height < contentHeight {
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, content)
	}

	left := (width - contentWidth + 1) / 2
	top := (height - contentHeight + 1) / 2
	lines := strings.Split(content, "\n")
	rows := make([]string, height)
	particleRows := make([][]byte, height)
	// Stable seeds spread the particles across the canvas at different fall speeds.
	for i := 0; i < min(96, width*height/65); i++ {
		seed := uint32(i+1) * 2654435761
		x := int(seed>>16) % width
		y := (int(seed&0xffff) + (frame+i%5)/(2+i%4)) % height
		if y >= top && y < top+contentHeight && x >= left && x < left+contentWidth {
			continue
		}
		if particleRows[y] == nil {
			particleRows[y] = []byte(strings.Repeat(" ", width))
		}
		particleRows[y][x] = '.'
		if i%4 == 0 {
			particleRows[y][x] = '*'
		}
	}

	dim := lipgloss.NewStyle().Foreground(blendColor(theme.background, theme.blue, 0.48)).Render("·")
	bright := lipgloss.NewStyle().Foreground(blendColor(theme.background, theme.magenta, 0.58)).Render("•")
	particles := strings.NewReplacer(".", dim, "*", bright)
	blank := strings.Repeat(" ", width)
	for y, row := range particleRows {
		background := blank
		if row != nil {
			background = string(row)
		}
		if y < top || y >= top+contentHeight {
			rows[y] = particles.Replace(background)
			continue
		}
		line := lines[y-top]
		rows[y] = particles.Replace(background[:left]) + line +
			strings.Repeat(" ", contentWidth-lipgloss.Width(line)) +
			particles.Replace(background[left+contentWidth:])
	}
	return strings.Join(rows, "\n")
}
