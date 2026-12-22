package main

import (
	"image"
	"image/color"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/cellbuf"
	"github.com/muesli/termenv"
)

func TestHomeStatus(t *testing.T) {
	got := homeStatus()
	want := "Use j/k to choose an option, Enter to select it, or type :help for commands."
	if got != want {
		t.Fatalf("homeStatus() = %q, want %q", got, want)
	}
}

func TestAvailableShellsFiltersMissingCommands(t *testing.T) {
	original := shellExists
	t.Cleanup(func() {
		shellExists = original
	})

	available := map[string]bool{
		"powershell.exe": true,
		"cmd.exe":        true,
	}
	shellExists = func(command string) bool {
		return available[command]
	}

	got := availableShells()
	if len(got) != 2 {
		t.Fatalf("availableShells() returned %d items, want 2", len(got))
	}

	if got[0].command != "powershell.exe" {
		t.Fatalf("first shell command = %q, want powershell.exe", got[0].command)
	}
	if got[1].command != "cmd.exe" {
		t.Fatalf("second shell command = %q, want cmd.exe", got[1].command)
	}
}

func TestRunningInCodexTerminal(t *testing.T) {
	t.Setenv("CODEX_THREAD_ID", "")
	t.Setenv("CODEX_MANAGED_BY_NPM", "")
	t.Setenv("TERM_PROGRAM", "")

	if runningInCodexTerminal() {
		t.Fatalf("runningInCodexTerminal() = true, want false with no Codex markers")
	}

	t.Setenv("CODEX_THREAD_ID", "thread-123")
	if !runningInCodexTerminal() {
		t.Fatalf("runningInCodexTerminal() = false, want true with CODEX_THREAD_ID set")
	}
}

func TestInitialModelIncludesProgramsShortcut(t *testing.T) {
	model := initialModel()

	found := false
	for _, item := range model.shortcuts {
		if item.key == "P" && item.label == "Programs" {
			found = true
			break
		}
	}

	if !found {
		t.Fatalf("initialModel().shortcuts missing Programs shortcut")
	}
}

func TestActivateHomeSelectionPrograms(t *testing.T) {
	model := initialModel()
	model.homeSelect = 2

	cmd := model.activateHomeSelection()
	if cmd != nil {
		t.Fatalf("activateHomeSelection() returned unexpected command for Programs")
	}
	if model.screen != screenPrograms {
		t.Fatalf("model.screen = %v, want %v", model.screen, screenPrograms)
	}
	if model.status == "" {
		t.Fatalf("model.status = empty, want Programs status message")
	}
}

func TestExecuteCommandPrograms(t *testing.T) {
	model := initialModel()

	cmd := model.executeCommand("programs")
	if cmd != nil {
		t.Fatalf("executeCommand(programs) returned unexpected command")
	}
	if model.screen != screenPrograms {
		t.Fatalf("model.screen = %v, want %v", model.screen, screenPrograms)
	}
}

func TestExecuteCommandHelp(t *testing.T) {
	model := initialModel()

	cmd := model.executeCommand("help")
	if cmd != nil {
		t.Fatalf("executeCommand(help) returned unexpected command")
	}
	if got := model.status; got != commandHelpText() {
		t.Fatalf("model.status = %q, want %q", got, commandHelpText())
	}
	if model.statusIsErr {
		t.Fatalf("model.statusIsErr = true, want false")
	}
}

func TestExecuteCommandUnknown(t *testing.T) {
	model := initialModel()

	cmd := model.executeCommand("wat")
	if cmd != nil {
		t.Fatalf("executeCommand(wat) returned unexpected command")
	}
	if !model.statusIsErr {
		t.Fatalf("model.statusIsErr = false, want true")
	}
}

func TestHandleCommandKeyTabsThroughProgramMatches(t *testing.T) {
	model := initialModel()
	model.screen = screenPrograms
	model.commandMode = true
	model.commandInput = "no"
	model.programs = []programItem{
		{name: "Notepad"},
		{name: "Node"},
		{name: "Paint"},
	}

	model.handleCommandKey(tea.KeyMsg{Type: tea.KeyTab})
	if model.commandInput != "Notepad" {
		t.Fatalf("first tab commandInput = %q, want Notepad", model.commandInput)
	}

	model.handleCommandKey(tea.KeyMsg{Type: tea.KeyTab})
	if model.commandInput != "Node" {
		t.Fatalf("second tab commandInput = %q, want Node", model.commandInput)
	}

	model.handleCommandKey(tea.KeyMsg{Type: tea.KeyShiftTab})
	if model.commandInput != "Notepad" {
		t.Fatalf("shift+tab commandInput = %q, want Notepad", model.commandInput)
	}
}

func TestExecuteCommandLaunchesProgramFromProgramsScreen(t *testing.T) {
	model := initialModel()
	model.screen = screenPrograms
	model.programs = []programItem{
		{name: "Notepad"},
	}

	original := programLauncherCmd
	t.Cleanup(func() {
		programLauncherCmd = original
	})

	launched := ""
	programLauncherCmd = func(item programItem) tea.Cmd {
		return func() tea.Msg {
			launched = item.name
			return nil
		}
	}

	cmd := model.executeCommand("note")
	if cmd == nil {
		t.Fatalf("executeCommand(note) returned nil, want launch command")
	}
	cmd()

	if launched != "Notepad" {
		t.Fatalf("launched = %q, want Notepad", launched)
	}
	if model.statusIsErr {
		t.Fatalf("model.statusIsErr = true, want false")
	}
}

func TestMenuPopups(t *testing.T) {
	for _, tc := range []struct {
		name      string
		homeIndex int
		screen    screen
		entry     string
	}{
		{"Launcher", 1, screenLauncher, "Forge Neo"},
		{"Programs", 2, screenPrograms, "Example Editor"},
		{"Shells", 3, screenShells, "Example Shell"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := initialModel()
			m.width, m.height = 100, 35
			m.homeSelect = tc.homeIndex
			m.programs = []programItem{{name: "Example Editor"}}
			m.shells = []shellItem{{name: "Example Shell"}}
			updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			popup := updated.(model)
			if popup.screen != tc.screen {
				t.Fatalf("screen = %v, want %v", popup.screen, tc.screen)
			}
			frame := ansi.Strip(popup.View())
			t.Logf("Rendered popup:\n%s", frame)
			for _, want := range []string{"TERMINAL LOGON", tc.entry, "Esc Close"} {
				if !strings.Contains(frame, want) {
					t.Fatalf("missing %q in popup frame:\n%s", want, frame)
				}
			}
			if tc.screen == screenPrograms {
				popup.commandMode = true
				popup.commandInput = "Example"
				if !strings.Contains(ansi.Strip(popup.View()), ":Example") {
					t.Fatal("program search command line is covered")
				}
			}
			closed, _ := updated.Update(tea.KeyMsg{Type: tea.KeyEsc})
			if home := closed.(model); home.screen != screenHome || home.homeSelect != tc.homeIndex {
				t.Fatalf("Esc did not restore the previous home selection")
			}
		})
	}
}

func TestFuzzyAppPickerIsCentered(t *testing.T) {
	m := initialModel()
	m.width, m.height = 100, 35
	m.screen, m.useFA = screenPrograms, true
	m.programs = make([]programItem, 50)
	for i := range m.programs {
		m.programs[i].name = "Example App"
	}
	grid := cellbuf.NewBuffer(m.width, m.height)
	cellbuf.SetContent(grid, m.View())
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	for y, line := range lines {
		if !strings.Contains(line, "Programs · Apps >") {
			continue
		}
		top := y - 1
		for x := 0; x < m.width; x++ {
			if grid.Cell(x, top).Rune != '╭' {
				continue
			}
			for right := x + 1; right < m.width; right++ {
				margin := m.width - 1 - right
				if grid.Cell(right, top).Rune != '╮' || x < margin-1 || x > margin+1 {
					continue
				}
				for bottom := y + 1; bottom < m.height; bottom++ {
					if grid.Cell(x, bottom).Rune == '╰' && grid.Cell(right, bottom).Rune == '╯' {
						if margin := m.height - 1 - bottom; top < margin-1 || top > margin+1 {
							t.Fatalf("fuzzy picker vertical margins are %d and %d", top, margin)
						}
						return
					}
				}
			}
		}
	}
	t.Fatal("centered fuzzy picker outline is missing")
}

func TestPopupOutlineKeepsBackdropAndCastsSoftShadow(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	theme := currentTheme()
	const width, height, footer = 20, 12, 3
	background := lipgloss.NewStyle().Background(theme.magenta).Render(strings.Repeat("x", width))
	background = strings.TrimSuffix(strings.Repeat(background+"\n", height), "\n")
	popup := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderBackground(theme.panel).Render(" Test ")
	pw, ph := lipgloss.Size(popup)
	left, top := (width-pw)/2, (height-footer-ph)/2
	grid := cellbuf.NewBuffer(width, height)
	cellbuf.SetContent(grid, compositeMenuPopup(background, popup, theme, width, height, footer, false))
	base := cellbuf.NewBuffer(width, height)
	cellbuf.SetContent(base, background)
	for y := top; y < top+ph; y++ {
		for x := left; x < left+pw; x++ {
			if (x == left || x == left+pw-1 || y == top || y == top+ph-1) && grid.Cell(x, y).Style.Bg != base.Cell(x, y).Style.Bg {
				t.Errorf("popup outline at (%d, %d) must show the original backdrop", x, y)
			}
		}
	}
	for _, p := range []image.Point{{X: left + pw, Y: top + 1}, {X: left + 2, Y: top + ph}} {
		cell := grid.Cell(p.X, p.Y)
		if cell.Rune != 'x' || cell.Style.Bg == nil || cell.Style.Bg == base.Cell(p.X, p.Y).Style.Bg {
			t.Errorf("shadow at %v must dim the backdrop and keep its text", p)
		}
	}
	near, _, _, _ := grid.Cell(left+pw, top+2).Style.Bg.RGBA()
	far, _, _, _ := grid.Cell(left+pw+2, top+2).Style.Bg.RGBA()
	clear, _, _, _ := base.Cell(left+pw, top+2).Style.Bg.RGBA()
	if !(near < far && far < clear) {
		t.Fatal("shadow must soften with distance from the popup")
	}
	if grid.Cell(left+2, height-footer).Style.Bg != base.Cell(left+2, height-footer).Style.Bg {
		t.Fatal("shadow must stay above the footer")
	}
}

func TestLauncherPopupFitsShortTerminal(t *testing.T) {
	m := initialModel()
	m.width, m.height = 42, 12
	m.screen = screenLauncher
	m.selected = len(m.launchers) - 1
	frame := m.View()
	lines := strings.Split(frame, "\n")
	if len(lines) != m.height || !strings.Contains(ansi.Strip(frame), "> Shell Only") {
		t.Fatalf("selected launcher is missing or frame has the wrong height:\n%s", frame)
	}
	for _, line := range lines {
		if ansi.StringWidth(line) > m.width {
			t.Fatalf("line overflows terminal: %q", line)
		}
	}
}

func TestGradientFrameFillsEdgesAndPadding(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	theme := currentTheme()
	highlight := lipgloss.NewStyle().Background(theme.blue).Render("X")
	frame := renderGradientSurface(theme, theme.magenta, highlight+"\nShort")
	width, height := lipgloss.Size(frame)
	grid := cellbuf.NewBuffer(width, height)
	cellbuf.SetContent(grid, frame)

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			inside := x > 0 && x < width-1 && y > 0 && y < height-1
			if (grid.Cell(x, y).Style.Bg != nil) != inside {
				t.Fatalf("incorrect frame background at column %d, row %d", x, y)
			}
		}
	}
	if grid.Cell(1, 1).Style.Bg == grid.Cell(1, height-2).Style.Bg {
		t.Fatal("frame gradient has the same color at both ends")
	}
	sample := cellbuf.NewBuffer(1, 1)
	cellbuf.SetContent(sample, highlight)
	if grid.Cell(3, 1).Style.Bg != sample.Cell(0, 0).Style.Bg {
		t.Fatal("gradient covered the selected entry's background")
	}
}

func TestPanelFadeBlendsForegroundAndBackground(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	theme := currentTheme()
	badge := "\x1b[38;2;249;249;249;48;2;43;228;145mW\x1b[0m"
	grid := cellbuf.NewBuffer(2, 1)
	cellbuf.SetContent(grid, fadePanelContent([]string{badge + " "}, 2, image.Rectangle{}, 0.5, theme))
	foreground, background := grid.Cell(0, 0).Style.Fg, grid.Cell(0, 0).Style.Bg
	wantFG := color.RGBA{R: 137, G: 136, B: 143, A: 255}
	wantBG := color.RGBA{R: 34, G: 126, B: 91, A: 255}
	if foreground == nil || background == nil || color.RGBAModel.Convert(foreground) != wantFG || color.RGBAModel.Convert(background) != wantBG {
		t.Errorf("unexpected faded badge colors: foreground %v, background %v", foreground, background)
	}
	if grid.Cell(1, 0).Style.Bg != nil {
		t.Fatal("fading must preserve transparent cells")
	}
	for _, phase := range []struct {
		opacity float64
		visible int
	}{
		{0.18, 16},
		{0.09, 8},
		{0.045, 4},
		{0, 0},
	} {
		rows := []string{"WWWW", "WWWW", "WWWW", "WWWW"}
		faded := fadePanelContent(rows, 4, image.Rectangle{}, phase.opacity, theme)
		if got := strings.Count(ansi.Strip(faded), "W"); got != phase.visible {
			t.Errorf("opacity %v leaves %d cells visible, want %d", phase.opacity, got, phase.visible)
		}
	}
}

func TestWeatherPanelMorphAndReverse(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	m := initialModel()
	m.width, m.height = 160, 60
	m.homeSelect = 5
	m.weather = &weatherData{
		Hourly: make([]hourlyForecast, hourlyWindowSize+1),
		Daily:  make([]dailyForecast, dailyWindowSize+1),
	}
	for i := range m.weather.Daily {
		m.weather.Daily[i] = dailyForecast{DayLabel: "Wednesday", High: 43, Low: 32, Condition: "Light freezing rain"}
	}
	var homePanel mainPanel
	m.view(&homePanel)
	homeWidth, homeHeight := lipgloss.Size(homePanel.content)
	home := m.View()
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if cmd == nil || m.screen != screenWeather || m.View() != home {
		t.Fatal("Weather must start animating from the Home frame")
	}
	started := m.panelMotion.started
	next, cmd = m.Update(panelMotionTick{started: started, now: started.Add(panelMotionDuration / 2)})
	m = next.(model)
	var weather mainPanel
	m.view(&weather)
	mid := m.panelMotion.frame(weather)
	if w, h := lipgloss.Size(weather.content); w != homeWidth || h != homeHeight {
		t.Fatalf("Weather panel is %dx%d, want Home's %dx%d", w, h, homeWidth, homeHeight)
	}
	if w, h := lipgloss.Size(mid.content); w != homeWidth || h != homeHeight {
		t.Fatalf("transition panel is %dx%d, want Home's %dx%d", w, h, homeWidth, homeHeight)
	}
	if plain := ansi.Strip(weather.content); strings.Contains(plain, "TERMINAL LOGON") || strings.Contains(plain, "Working directory") || !strings.Contains(plain, "Return to start page") {
		t.Fatal("Weather should omit the Home header and fit its controls")
	}
	if cmd == nil || mid.weatherMix != 0.5 || m.View() == home {
		t.Fatal("midpoint must show an intermediate frame and gradient")
	}
	for _, progress := range []float64{0.25, 0.45, 0.50, 0.55, 0.75} {
		motion := m.panelMotion
		motion.progress = progress
		frame := motion.frame(weather)
		if progress >= 0.45 && progress <= 0.55 && strings.Trim(ansi.Strip(frame.content), " \n╭╮╰╯─│") != "" {
			t.Errorf("panel content must be fully hidden at progress %v", progress)
		}
		grid := cellbuf.NewBuffer(homeWidth, homeHeight)
		cellbuf.SetContent(grid, frame.content)
		outline := frame.clearPanel
		corner := grid.Cell(outline.Min.X, outline.Min.Y)
		base := cellbuf.NewBuffer(homeWidth, homeHeight)
		cellbuf.SetContent(base, homePanel.content)
		want := base.Cell(homePanel.clearPanel.Min.X, homePanel.clearPanel.Min.Y)
		if corner.Rune != '╭' || corner.Style.Fg == nil || corner.Style.Fg != want.Style.Fg {
			t.Errorf("inner outline must keep its original color at progress %v", progress)
		}
	}
	for _, phase := range []struct {
		progress float64
		label    string
	}{
		{0.25, "Shortcuts"},
		{0.75, "Next 12 Hours"},
	} {
		motion := m.panelMotion
		motion.progress = phase.progress
		if !strings.Contains(ansi.Strip(motion.frame(weather).content), phase.label) {
			t.Errorf("expected %q during the fade at progress %v", phase.label, phase.progress)
		}
	}
	next, _ = m.Update(panelMotionTick{started: started, now: started.Add(panelMotionDuration)})
	m = next.(model)
	if !m.panelMotion.started.IsZero() || !strings.Contains(m.View(), "Next 12 Hours") {
		t.Fatal("forward transition must settle on Weather")
	}
	weatherView := m.View()
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if cmd == nil || m.screen != screenHome || m.View() != weatherView {
		t.Fatal("Escape must start animating from the Weather frame")
	}
	started = m.panelMotion.started
	next, _ = m.Update(panelMotionTick{started: started, now: started.Add(panelMotionDuration)})
	m = next.(model)
	if !m.panelMotion.started.IsZero() || m.View() != home {
		t.Fatal("reverse transition must restore the Home frame and selection")
	}
}

func TestWeatherContentBackgroundIsTransparent(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	m := initialModel()
	m.screen = screenWeather
	frame := m.View()
	width, height := lipgloss.Size(frame)
	grid := cellbuf.NewBuffer(width, height)
	cellbuf.SetContent(grid, frame)

	if grid.Cell(width/2, 0).Style.Bg != nil || grid.Cell(width/2, 1).Style.Bg == nil {
		t.Fatal("weather gradient strip must sit inside the frame border")
	}
	for _, corner := range []struct {
		x, y  int
		color lipgloss.Color
	}{
		{width - 2, 1, "#CF8EF4"},
		{1, height - 2, "#FA5AA4"},
	} {
		sample := cellbuf.NewBuffer(1, 1)
		cellbuf.SetContent(sample, lipgloss.NewStyle().Background(corner.color).Render("X"))
		if grid.Cell(corner.x, corner.y).Style.Bg != sample.Cell(0, 0).Style.Bg {
			t.Errorf("weather gradient corner at (%d, %d) must be %s", corner.x, corner.y, corner.color)
		}
	}
	for _, label := range []string{"Time", "Next 12 Hours", "Next 7 Days"} {
		found := false
		for y, line := range strings.Split(ansi.Strip(frame), "\n") {
			index := strings.Index(line, label)
			if index < 0 {
				continue
			}
			found = true
			x := ansi.StringWidth(line[:index])
			if grid.Cell(x, y).Style.Bg != nil {
				t.Errorf("unexpected weather background behind %q", label)
			}
			break
		}
		if !found {
			t.Errorf("weather label %q is missing", label)
		}
	}
}

func TestHomeShortcutBackgroundIsTransparent(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	m := initialModel()
	m.weatherBusy = false
	frame := m.View()
	width, height := lipgloss.Size(frame)
	grid := cellbuf.NewBuffer(width, height)
	cellbuf.SetContent(grid, frame)

	if grid.Cell(width/2, 0).Style.Bg != nil || grid.Cell(width/2, 1).Style.Bg == nil {
		t.Fatal("top gradient strip must sit inside the outer frame border")
	}
	for _, corner := range []struct {
		x, y  int
		color lipgloss.Color
	}{
		{1, 1, "#C6357E"},
		{width - 2, height - 2, "#061D4E"},
	} {
		sample := cellbuf.NewBuffer(1, 1)
		cellbuf.SetContent(sample, lipgloss.NewStyle().Background(corner.color).Render("x"))
		if grid.Cell(corner.x, corner.y).Style.Bg != sample.Cell(0, 0).Style.Bg {
			t.Errorf("gradient corner at (%d, %d) must be %s", corner.x, corner.y, corner.color)
		}
	}
	if grid.Cell(1, 1).Style.Bg == grid.Cell(width-2, 1).Style.Bg {
		t.Fatal("top gradient strip must vary horizontally")
	}

	lines := strings.Split(ansi.Strip(frame), "\n")
	titleBackground := cellbuf.NewBuffer(1, 1)
	cellbuf.SetContent(titleBackground, lipgloss.NewStyle().Background(lipgloss.Color("#2BE491")).Render("X"))
	titleFound := false
	for y, line := range lines {
		if index := strings.Index(line, "TERMINAL LOGON"); index >= 0 {
			titleFound = true
			x := ansi.StringWidth(line[:index])
			if grid.Cell(x, y).Style.Bg != titleBackground.Cell(0, 0).Style.Bg {
				t.Error("home title background must be #2BE491")
			}
			break
		}
	}
	if !titleFound {
		t.Fatal("home title is missing")
	}
	for i, shortcut := range m.shortcuts {
		text := shortcut.label + "  " + shortcut.value
		found := false
		for y, line := range lines {
			index := strings.Index(line, text)
			if index < 0 {
				continue
			}
			found = true
			start := ansi.StringWidth(line[:index])
			end := start + ansi.StringWidth(text)
			if grid.Cell(1, y).Style.Bg == nil {
				t.Errorf("outer frame lost its gradient at row %d", y)
			}
			for _, x := range []int{start - 3, end - 1, end} {
				if grid.Cell(x, y).Style.Bg != nil {
					t.Errorf("shortcut %q has a background patch at column %d", shortcut.label, x)
				}
			}
			if i != m.homeSelect && grid.Cell(start, y).Style.Bg != nil {
				t.Errorf("unselected shortcut %q has a background patch on its label", shortcut.label)
			}
			break
		}
		if !found {
			t.Errorf("shortcut %q is missing", shortcut.label)
		}
	}
}
