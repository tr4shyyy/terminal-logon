package main

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/cellbuf"
)

type appTheme struct {
	background lipgloss.Color
	panel      lipgloss.Color
	panelAlt   lipgloss.Color
	foreground lipgloss.Color
	bright     lipgloss.Color
	black      lipgloss.Color
	red        lipgloss.Color
	green      lipgloss.Color
	yellow     lipgloss.Color
	blue       lipgloss.Color
	magenta    lipgloss.Color
	cyan       lipgloss.Color
}

func currentTheme() appTheme {
	return appTheme{
		background: lipgloss.Color("#191724"),
		panel:      lipgloss.Color("#181825"),
		panelAlt:   lipgloss.Color("#5C6780"),
		foreground: lipgloss.Color("#F9F9F9"),
		bright:     lipgloss.Color("#FFFFFF"),
		black:      lipgloss.Color("#181825"),
		red:        lipgloss.Color("#FA5AA4"),
		green:      lipgloss.Color("#2BE491"),
		yellow:     lipgloss.Color("#FA946E"),
		blue:       lipgloss.Color("#63C5EA"),
		magenta:    lipgloss.Color("#CF8EF4"),
		cyan:       lipgloss.Color("#89CCF7"),
	}
}

func renderGradientBar(width int, start, end lipgloss.Color) string {
	if width <= 0 {
		return ""
	}

	startR, startG, startB := parseHexColor(string(start))
	endR, endG, endB := parseHexColor(string(end))

	var parts []string
	for i := 0; i < width; i++ {
		var t float64
		if width > 1 {
			t = float64(i) / float64(width-1)
		}

		r := int(float64(startR) + (float64(endR-startR) * t))
		g := int(float64(startG) + (float64(endG-startG) * t))
		b := int(float64(startB) + (float64(endB-startB) * t))
		parts = append(parts, lipgloss.NewStyle().Background(lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", r, g, b))).Render(" "))
	}

	return strings.Join(parts, "")
}

func renderRetroScene(theme appTheme, width int, accent lipgloss.Color, content string) string {
	if width <= 0 {
		return content
	}

	topBar := renderGradientBar(width, theme.magenta, accent)
	bottomBar := renderGradientBar(width, accent, theme.cyan)
	frameStyle := lipgloss.NewStyle().
		Width(width).
		Foreground(theme.panelAlt)

	return lipgloss.JoinVertical(
		lipgloss.Left,
		topBar,
		frameStyle.Render(strings.Repeat("=", width)),
		content,
		frameStyle.Render(strings.Repeat("-", width)),
		bottomBar,
	)
}

func renderGradientSurface(theme appTheme, accent lipgloss.Color, content string) string {
	return renderGradientSurfaceWithClearPanel(theme, accent, content, image.Rectangle{}, 0)
}

func renderGradientSurfaceWithClearPanel(theme appTheme, accent lipgloss.Color, content string, clearPanel image.Rectangle, weatherMix float64) string {
	diagonal := !clearPanel.Empty()
	frameStyle := lipgloss.NewStyle().
		Width(max(1, lipgloss.Width(content))+4).
		Padding(0, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent)
	if diagonal {
		frameStyle = frameStyle.PaddingTop(1)
	}
	frame := frameStyle.Render(content)
	clearPanel = clearPanel.Add(image.Pt(frameStyle.GetPaddingLeft()+frameStyle.GetBorderLeftSize(), frameStyle.GetPaddingTop()+frameStyle.GetBorderTopSize()))

	width, height := lipgloss.Size(frame)
	buffer := cellbuf.NewBuffer(width, height)
	cellbuf.SetContent(buffer, frame)
	colorSample := cellbuf.NewBuffer(1, 1)
	rows := make([]string, height)
	start := blendColor(theme.panel, accent, 0.20)
	end := blendColor(theme.panel, theme.blue, 0.32)
	steps := height - 1
	if diagonal {
		start = blendColor("#C6357E", theme.magenta, weatherMix)
		end = blendColor("#061D4E", theme.red, weatherMix)
		// Terminal cells are roughly twice as tall as they are wide.
		steps = width - 3 + 2*(height-3)
	}
	palette := make([]color.Color, steps+1)
	for step := range palette {
		background := blendColor(start, end, float64(step)/float64(max(1, steps)))
		cellbuf.SetContent(colorSample, lipgloss.NewStyle().Background(background).Render("x"))
		palette[step] = colorSample.Cell(0, 0).Style.Bg
	}
	for y := range rows {
		// The rounded border glyphs sit in the middle of their cells.
		// Coloring those cells would also paint outside the outline.
		for x := 1; y > 0 && y < height-1 && x < width-1; x++ {
			cell := buffer.Cell(x, y)
			if cell.Width > 0 && cell.Style.Bg == nil && !image.Pt(x, y).In(clearPanel) {
				filled := *cell
				step := y
				if diagonal {
					column := float64(x-1)*(1-weatherMix) + float64(width-2-x)*weatherMix
					step = int(column+0.5) + 2*(y-1)
				}
				filled.Style.Bg = palette[step]
				buffer.SetCell(x, y, &filled)
			}
		}
		_, rows[y] = cellbuf.RenderLine(buffer, y)
	}
	return strings.Join(rows, "\n")
}
func blendColor(start, end lipgloss.Color, t float64) lipgloss.Color {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}

	startR, startG, startB := parseHexColor(string(start))
	endR, endG, endB := parseHexColor(string(end))

	r := int(float64(startR) + (float64(endR-startR) * t))
	g := int(float64(startG) + (float64(endG-startG) * t))
	b := int(float64(startB) + (float64(endB-startB) * t))

	return lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", r, g, b))
}

func parseHexColor(value string) (int64, int64, int64) {
	trimmed := strings.TrimPrefix(strings.TrimSpace(value), "#")
	if len(trimmed) != 6 {
		return 0, 0, 0
	}

	r, _ := strconv.ParseInt(trimmed[0:2], 16, 64)
	g, _ := strconv.ParseInt(trimmed[2:4], 16, 64)
	b, _ := strconv.ParseInt(trimmed[4:6], 16, 64)
	return r, g, b
}
