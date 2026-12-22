package main

import (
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
	for _, label := range []string{"TERMINAL LOGON", "Next 12 Hours", "Next 7 Days"} {
		found := false
		for y, line := range strings.Split(ansi.Strip(frame), "\n") {
			index := strings.Index(line, label)
			if index < 0 {
				continue
			}
			found = true
			x := ansi.StringWidth(line[:index])
			var want color.Color
			if label == "TERMINAL LOGON" {
				sample := cellbuf.NewBuffer(1, 1)
				cellbuf.SetContent(sample, lipgloss.NewStyle().Background(currentTheme().yellow).Render("X"))
				want = sample.Cell(0, 0).Style.Bg
			}
			if grid.Cell(x, y).Style.Bg != want {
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
