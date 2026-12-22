package main

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/cellbuf"
	"github.com/muesli/termenv"
)

const (
	panelMotionDuration = 1800 * time.Millisecond
	panelMotionFPS      = 120
)

type mainPanel struct {
	content    string
	clearPanel image.Rectangle
	accent     lipgloss.Color
	weatherMix float64
}

func (p mainPanel) render(theme appTheme) string {
	return renderGradientSurfaceWithClearPanel(theme, p.accent, p.content, p.clearPanel, p.weatherMix)
}

type panelMotion struct {
	from     mainPanel
	target   screen
	started  time.Time
	progress float64
	backdrop lipgloss.Color
}

type panelMotionTick struct {
	started time.Time
	now     time.Time
}

func tickPanelMotion(started time.Time) tea.Cmd {
	return tea.Tick(time.Second/panelMotionFPS, func(now time.Time) tea.Msg {
		return panelMotionTick{started: started, now: now}
	})
}

func terminalPanelBackdrop() lipgloss.Color {
	switch c := termenv.BackgroundColor().(type) {
	case termenv.RGBColor, termenv.ANSIColor, termenv.ANSI256Color:
		return lipgloss.Color(termenv.ConvertToRGB(c).Hex())
	default:
		return ""
	}
}

func (m *model) showHomeOrWeather(target screen) tea.Cmd {
	var motion panelMotion
	if m.screen != target && (m.screen == screenHome || m.screen == screenWeather) {
		m.view(&motion.from)
		if !m.panelMotion.started.IsZero() && m.panelMotion.target == m.screen {
			motion.from = m.panelMotion.frame(motion.from)
		}
		motion.target = target
		motion.started = time.Now()
		motion.backdrop = m.panelBackdrop
	}
	m.panelMotion = motion
	m.screen = target
	m.statusIsErr = false
	if target == screenWeather {
		m.status = "Weather outlook for the next 12 hours and 5 days. Press Esc to go back."
		m.hourlyStart, m.dailyStart = 0, 0
	} else {
		m.status = homeStatus()
	}
	if motion.started.IsZero() {
		return nil
	}
	return tickPanelMotion(motion.started)
}

func (m model) advancePanelMotion(tick panelMotionTick) (tea.Model, tea.Cmd) {
	if m.panelMotion.started.IsZero() || tick.started != m.panelMotion.started {
		return m, nil
	}
	elapsed := tick.now.Sub(tick.started)
	if elapsed >= panelMotionDuration || m.screen != m.panelMotion.target {
		m.panelMotion = panelMotion{}
		return m, nil
	}
	m.panelMotion.progress = float64(elapsed) / float64(panelMotionDuration)
	return m, tickPanelMotion(tick.started)
}

func (motion panelMotion) frame(to mainPanel) mainPanel {
	if motion.progress == 0 {
		return motion.from
	}
	t := smoothPanelProgress(motion.progress)
	panel := motion.from
	if t >= 0.5 {
		panel = to
	}
	width := lipgloss.Width(panel.content)
	// Give each fade 810 ms with a 180 ms pause while the frame keeps moving.
	const fadeOutEnd, fadeInStart = 0.45, 0.55
	opacity := 0.0
	switch {
	case motion.progress < fadeOutEnd:
		opacity = 1 - smoothPanelProgress(motion.progress/fadeOutEnd)
	case motion.progress > fadeInStart:
		opacity = smoothPanelProgress((motion.progress - fadeInStart) / (1 - fadeInStart))
	}
	theme := currentTheme()
	if motion.backdrop != "" {
		theme.background = motion.backdrop
	}
	panel.content = fadePanelContent(strings.Split(panel.content, "\n"), width, panel.clearPanel, opacity, theme)
	panel.accent = blendColor(motion.from.accent, to.accent, t)
	panel.weatherMix = motion.from.weatherMix + (to.weatherMix-motion.from.weatherMix)*t
	return panel
}

func smoothPanelProgress(t float64) float64 {
	return t * t * (3 - 2*t)
}

func fadePanelContent(rows []string, width int, outline image.Rectangle, opacity float64, theme appTheme) string {
	profile := lipgloss.ColorProfile()
	if opacity >= 1 {
		return strings.Join(rows, "\n")
	}
	// Stagger the last cells against the transparent terminal background. A
	// fixed Bayer pattern keeps the same cells visible from one frame to the next.
	thresholds := [4][4]int{
		{0, 8, 2, 10},
		{12, 4, 14, 6},
		{3, 11, 1, 9},
		{15, 7, 13, 5},
	}
	coverage := opacity / 0.18
	if profile == termenv.Ascii {
		coverage = opacity
	}
	br, bg, bb := parseHexColor(string(theme.background))
	faded := make(map[color.Color]color.Color)
	fade := func(original color.Color) color.Color {
		if cached, ok := faded[original]; ok {
			return cached
		}
		r, g, b, _ := original.RGBA()
		mix := func(from int64, to uint32) uint8 {
			return uint8(math.Round(float64(from)*(1-opacity) + float64(to>>8)*opacity))
		}
		var result color.Color = color.RGBA{R: mix(br, r), G: mix(bg, g), B: mix(bb, b), A: 255}
		switch c := profile.FromColor(result).(type) {
		case termenv.ANSIColor:
			result = ansi.BasicColor(c)
		case termenv.ANSI256Color:
			result = ansi.ExtendedColor(c)
		}
		faded[original] = result
		return result
	}

	buffer := cellbuf.NewBuffer(width, len(rows))
	cellbuf.SetContent(buffer, strings.Join(rows, "\n"))
	for y := range rows {
		for x := 0; x < width; x++ {
			if image.Pt(x, y).In(outline) &&
				(x == outline.Min.X || x == outline.Max.X-1 || y == outline.Min.Y || y == outline.Max.Y-1) {
				continue
			}
			cell := *buffer.Cell(x, y)
			if cell.Width == 0 {
				continue
			}
			if coverage*16 <= float64(thresholds[y%4][x%4])+0.5 {
				buffer.SetCell(x, y, &cellbuf.BlankCell)
				continue
			}
			if profile == termenv.Ascii {
				continue
			}
			if cell.Style.Bg != nil {
				cell.Style.Bg = fade(cell.Style.Bg)
			}
			if cell.Style.Fg != nil {
				cell.Style.Fg = fade(cell.Style.Fg)
			} else if cell.Rune != ' ' && cell.Rune != 0 {
				cell.Style.Fg = fade(theme.foreground)
			}
			buffer.SetCell(x, y, &cell)
		}
		_, rows[y] = cellbuf.RenderLine(buffer, y)
		rows[y] += strings.Repeat(" ", width-lipgloss.Width(rows[y]))
	}
	return strings.Join(rows, "\n")
}
