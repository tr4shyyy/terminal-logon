package main

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type shortcut struct {
	key   string
	label string
	value string
}

type launcherItem struct {
	key         string
	name        string
	description string
	path        string
	command     string
}

type shellItem struct {
	key         string
	name        string
	description string
	command     string
	args        []string
}

type screen int

const (
	screenHome screen = iota
	screenLauncher
	screenShells
	screenWeather
	screenTyping
	screenTypingResults
)

type model struct {
	width         int
	height        int
	shortcuts     []shortcut
	launchers     []launcherItem
	shells        []shellItem
	homeSelect    int
	selected      int
	shellSelect   int
	hourlyStart   int
	dailyStart    int
	now           time.Time
	status        string
	statusIsErr   bool
	screen        screen
	typing        *typingSession
	typingAction  int
	typingDetails bool
	typingProfile typingProfile
	weather       *weatherData
	weatherBusy   bool
}

type tickMsg time.Time
type launchResultMsg struct {
	err    error
	label  string
	launch bool
}
type weatherResultMsg struct {
	data *weatherData
	err  error
}
type weatherRefreshMsg struct{}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func weatherRefreshCmd() tea.Cmd {
	return tea.Tick(10*time.Minute, func(time.Time) tea.Msg {
		return weatherRefreshMsg{}
	})
}

func initialModel() model {
	return model{
		now: time.Now(),
		shortcuts: []shortcut{
			{key: "Enter", label: "Continue", value: "Start your shell"},
			{key: "L", label: "Launcher", value: "Open app launcher"},
			{key: "S", label: "Shells", value: "Choose a different shell"},
			{key: "T", label: "Typing", value: "Start a typing test"},
			{key: "W", label: "Weather", value: "Open forecast page"},
			{key: "Q", label: "Quit", value: "Close the splash"},
		},
		launchers: []launcherItem{
			{key: "1", name: "Neo", description: "Forge Neo", path: `S:\sd-webui-forge-neo`, command: `webui-user.bat`},
			{key: "2", name: "Classic", description: "Forge Classic", path: `S:\sd-webui-forge-classic`, command: `venv\Scripts\activate.bat && webui-user.bat`},
			{key: "3", name: "DEV", description: "Forge Dev", path: `S:\sd-webui-forge-dev`, command: `webui-user.bat`},
			{key: "4", name: "LLAMACPP SERVER", description: "Model selector", path: `R:\Models`, command: `select-model.bat`},
			{key: "5", name: "Image Server", description: "Infinite image browsing", path: `S:\infinite-image-browsing`, command: `venv\scripts\activate && python app.py --host 0.0.0.0 --port 7666 --sd_webui_config S:\sd-webui-forge-neo\config.json`},
			{key: "6", name: "ComfyUI", description: "Port 6769", path: `S:\ComfyUI`, command: `venv\scripts\activate.bat && python.exe main.py --port 6769`},
			{key: "7", name: "Kohya GUI", description: "Training UI", path: `N:\kohya_ss`, command: `gui-uv.bat`},
			{key: "8", name: "KoboldCpp", description: "LLM runtime", path: `N:\LLMs`, command: `koboldcpp.exe`},
			{key: "9", name: "SillyTavern", description: "Chat frontend", path: `N:\SillyTavern`, command: `updateandstart.bat`},
			{key: "0", name: "Shell Only", description: "Skip launcher", path: ``, command: ``},
		},
		shells:      availableShells(),
		status:      homeStatus(),
		screen:      screenHome,
		weatherBusy: true,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tickCmd(), fetchWeatherCmd(), weatherRefreshCmd(), loadTypingProfileCmd())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tickMsg:
		m.now = time.Time(msg)
		cmds := []tea.Cmd{tickCmd()}
		if m.typing != nil {
			m.typing.advanceTime(m.now)
			if cmd := m.finalizeTypingSession(); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return m, tea.Batch(cmds...)
	case weatherRefreshMsg:
		m.weatherBusy = true
		return m, tea.Batch(fetchWeatherCmd(), weatherRefreshCmd())
	case weatherResultMsg:
		m.weatherBusy = false
		if msg.err != nil {
			m.status = msg.err.Error()
			m.statusIsErr = true
			return m, nil
		}
		m.weather = msg.data
		if m.screen == screenHome {
			m.status = homeStatus()
			m.statusIsErr = false
		}
		return m, nil
	case typingProfileLoadedMsg:
		if msg.err == nil {
			m.typingProfile = msg.profile
		}
		return m, nil
	case typingProfileSavedMsg:
		if msg.err != nil {
			m.status = "Typing stats could not be saved: " + msg.err.Error()
			m.statusIsErr = true
		}
		return m, nil
	case typingRestartMsg:
		m.typing = newTypingSession(msg.now)
		m.typingAction = 0
		m.typingDetails = false
		m.screen = screenTyping
		m.status = "New test loaded. The 30 second timer starts on your first keystroke."
		m.statusIsErr = false
		return m, nil
	case launchResultMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
			m.statusIsErr = true
			return m, nil
		}

		if msg.launch {
			m.status = "Launching " + msg.label + "..."
			m.statusIsErr = false
			return m, tea.Quit
		}
	case tea.KeyMsg:
		key := strings.ToLower(msg.String())
		altEnter := msg.Alt && msg.Type == tea.KeyEnter
		switch key {
		case "ctrl+c":
			return m, tea.Quit
		case "q":
			if m.screen != screenTyping {
				return m, tea.Quit
			}
		case "esc":
			if m.screen == screenLauncher || m.screen == screenShells || m.screen == screenWeather || m.screen == screenTyping || m.screen == screenTypingResults {
				m.screen = screenHome
				m.status = homeStatus()
				m.statusIsErr = false
				return m, nil
			}
			return m, tea.Quit
		}

		if m.screen == screenHome {
			switch key {
			case "up", "k":
				if m.homeSelect > 0 {
					m.homeSelect--
				}
				return m, nil
			case "down", "j":
				if m.homeSelect < len(m.shortcuts)-1 {
					m.homeSelect++
				}
				return m, nil
			case "enter":
				return m, m.activateHomeSelection()
			case "l":
				m.homeSelect = 1
				m.screen = screenLauncher
				m.status = "Choose an app to launch, or press Esc to go back."
				m.statusIsErr = false
				return m, nil
			case "s":
				m.homeSelect = 2
				if len(m.shells) == 0 {
					m.status = "No alternate shells were detected."
					m.statusIsErr = true
					return m, nil
				}
				m.screen = screenShells
				m.status = "Choose a shell to launch in a new window, or press Esc to go back."
				m.statusIsErr = false
				return m, nil
			case "t":
				m.homeSelect = 3
				m.screen = screenTyping
				m.typing = newTypingSession(m.now)
				m.typingAction = 0
				m.typingDetails = false
				m.status = "Type the prompt. The 30 second timer starts on your first keystroke."
				m.statusIsErr = false
				return m, nil
			case "w":
				m.homeSelect = 4
				m.screen = screenWeather
				m.status = "Weather outlook for the next 12 hours and 7 days. Press Esc to go back."
				m.statusIsErr = false
				m.hourlyStart = 0
				m.dailyStart = 0
				return m, nil
			}
		}

		if m.screen == screenLauncher {
			switch key {
			case "up", "k":
				if m.selected > 0 {
					m.selected--
				}
				return m, nil
			case "down", "j":
				if m.selected < len(m.launchers)-1 {
					m.selected++
				}
				return m, nil
			case "enter":
				return m, launchCmd(m.launchers[m.selected])
			case "1", "2", "3", "4", "5", "6", "7", "8", "9", "0":
				for i, item := range m.launchers {
					if item.key == key {
						m.selected = i
						return m, launchCmd(item)
					}
				}
			}
		}

		if m.screen == screenShells {
			switch key {
			case "up", "k":
				if m.shellSelect > 0 {
					m.shellSelect--
				}
				return m, nil
			case "down", "j":
				if m.shellSelect < len(m.shells)-1 {
					m.shellSelect++
				}
				return m, nil
			case "enter":
				return m, launchShellCmd(m.shells[m.shellSelect])
			}

			for _, item := range m.shells {
				if item.key == key {
					return m, launchShellCmd(item)
				}
			}
		}

		if m.screen == screenWeather {
			switch key {
			case "up", "k":
				if m.hourlyStart > 0 {
					m.hourlyStart--
				}
				return m, nil
			case "down", "j":
				maxStart := max(0, len(m.weatherOrEmpty().Hourly)-hourlyWindowSize)
				if m.hourlyStart < maxStart {
					m.hourlyStart++
				}
				return m, nil
			case "left", "h":
				if m.dailyStart > 0 {
					m.dailyStart--
				}
				return m, nil
			case "right", "l":
				maxStart := max(0, len(m.weatherOrEmpty().Daily)-dailyWindowSize)
				if m.dailyStart < maxStart {
					m.dailyStart++
				}
				return m, nil
			case "r":
				m.weatherBusy = true
				m.status = "Refreshing weather..."
				m.statusIsErr = false
				return m, fetchWeatherCmd()
			}
		}

		if m.screen == screenTyping {
			switch key {
			case "alt+enter":
				return m, startFreshTypingTest(m.now)
			case "left":
				if m.typingAction > 0 {
					m.typingAction--
				}
				return m, nil
			case "right":
				if m.typingAction < len(typingActions)-1 {
					m.typingAction++
				}
				return m, nil
			case "enter":
				if !m.typingDetails {
					m.typingDetails = true
					m.status = "Detailed stats are visible. Finish the test or choose an action."
					m.statusIsErr = false
					return m, nil
				}
				return m, m.activateTypingAction()
			case "up", "down":
				return m, nil
			}
			if altEnter {
				return m, startFreshTypingTest(m.now)
			}

			if m.typing == nil {
				m.typing = newTypingSession(m.now)
			}

			if m.typing.handleKey(msg.String(), m.now) {
				return m, m.finalizeTypingSession()
			}
			return m, nil
		}

		if m.screen == screenTypingResults {
			switch key {
			case "alt+enter":
				return m, startFreshTypingTest(m.now)
			case "left":
				if m.typingAction > 0 {
					m.typingAction--
				}
				return m, nil
			case "right":
				if m.typingAction < len(typingActions)-1 {
					m.typingAction++
				}
				return m, nil
			case "enter":
				return m, m.activateTypingAction()
			}
			if altEnter {
				return m, startFreshTypingTest(m.now)
			}
		}
	}

	return m, nil
}

func (m model) View() string {
	accent := lipgloss.Color("#F97316")
	muted := lipgloss.Color("#94A3B8")
	panel := lipgloss.Color("#111827")
	panelAlt := lipgloss.Color("#1F2937")
	text := lipgloss.Color("#E5E7EB")

	titleStyle := lipgloss.NewStyle().
		Foreground(text).
		Background(accent).
		Padding(0, 1).
		Bold(true)

	cardStyle := lipgloss.NewStyle().
		Background(panel).
		Foreground(text).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent)

	chipStyle := lipgloss.NewStyle().
		Foreground(accent).
		Background(panelAlt).
		Padding(0, 1).
		Bold(true)

	labelStyle := lipgloss.NewStyle().
		Foreground(text).
		Bold(true)

	valueStyle := lipgloss.NewStyle().
		Foreground(muted)

	host, _ := os.Hostname()
	now := m.now.Format("Monday, Jan 2 2006  3:04 PM")
	cwd, _ := os.Getwd()

	listItemStyle := lipgloss.NewStyle().
		Foreground(text).
		Background(panelAlt).
		Padding(0, 1)

	selectedItemStyle := lipgloss.NewStyle().
		Foreground(text).
		Background(accent).
		Padding(0, 1).
		Bold(true)

	launcherNameStyle := lipgloss.NewStyle().
		Foreground(text).
		Bold(true)

	statusStyle := lipgloss.NewStyle().
		Foreground(muted).
		MarginTop(1)

	if m.statusIsErr {
		statusStyle = statusStyle.Foreground(lipgloss.Color("#FCA5A5"))
	}

	if m.screen == screenTyping {
		return renderTypingView(m, titleStyle, cardStyle, chipStyle, labelStyle, valueStyle, listItemStyle, selectedItemStyle, launcherNameStyle, statusStyle)
	}

	if m.screen == screenTypingResults {
		return renderTypingResultsView(m, titleStyle, cardStyle, chipStyle, labelStyle, valueStyle, listItemStyle, selectedItemStyle, launcherNameStyle, statusStyle)
	}

	var rows []string
	for i, item := range m.launchers {
		rows = append(rows, renderSelectionRow(i == m.selected, item.key, item.name, item.description, chipStyle, launcherNameStyle, valueStyle, listItemStyle, selectedItemStyle))
	}

	var shellRows []string
	for i, item := range m.shells {
		shellRows = append(shellRows, renderSelectionRow(i == m.shellSelect, item.key, item.name, item.description, chipStyle, launcherNameStyle, valueStyle, listItemStyle, selectedItemStyle))
	}

	var helpRows []string
	for i, item := range m.shortcuts {
		row := renderSelectionRow(i == m.homeSelect, item.key, item.label, item.value, chipStyle, launcherNameStyle, valueStyle, listItemStyle, selectedItemStyle)
		helpRows = append(helpRows, row)
	}

	info := lipgloss.JoinVertical(
		lipgloss.Left,
		titleStyle.Render("TERMINAL LOGON"),
		labelStyle.Render("Host"),
		valueStyle.Render(host),
		"",
		labelStyle.Render("Working directory"),
		valueStyle.Render(cwd),
		"",
		labelStyle.Render("Time"),
		valueStyle.Render(now),
	)

	if m.screen == screenHome {
		weatherSummary := renderCurrentWeather(m, labelStyle, valueStyle)
		info = lipgloss.JoinVertical(
			lipgloss.Left,
			info,
			"",
			labelStyle.Render("Weather"),
			weatherSummary,
			"",
			labelStyle.Render("Shortcuts"),
			strings.Join(helpRows, "\n"),
			"",
			labelStyle.Render("Controls"),
			strings.Join([]string{
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Up/Down"), "  ", labelStyle.Render("Move"), "  ", valueStyle.Render("Change selection")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Enter"), "  ", labelStyle.Render("Select"), "  ", valueStyle.Render("Open the highlighted item")),
			}, "\n"),
		)
	}

	if m.screen == screenLauncher {
		info = lipgloss.JoinVertical(
			lipgloss.Left,
			info,
			"",
			labelStyle.Render("Launchers"),
			strings.Join(rows, "\n"),
			"",
			labelStyle.Render("Controls"),
			strings.Join([]string{
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Up/Down"), "  ", labelStyle.Render("Move"), "  ", valueStyle.Render("Change selection")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Enter"), "  ", labelStyle.Render("Launch"), "  ", valueStyle.Render("Open selected app")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("1-0"), "  ", labelStyle.Render("Hotkeys"), "  ", valueStyle.Render("Launch directly")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Esc"), "  ", labelStyle.Render("Back"), "  ", valueStyle.Render("Return to start page")),
			}, "\n"),
		)
	}

	if m.screen == screenShells {
		info = lipgloss.JoinVertical(
			lipgloss.Left,
			info,
			"",
			labelStyle.Render("Shells"),
			strings.Join(shellRows, "\n"),
			"",
			labelStyle.Render("Controls"),
			strings.Join([]string{
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Up/Down"), "  ", labelStyle.Render("Move"), "  ", valueStyle.Render("Change selection")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Enter"), "  ", labelStyle.Render("Launch"), "  ", valueStyle.Render("Open selected shell")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("1-9"), "  ", labelStyle.Render("Hotkeys"), "  ", valueStyle.Render("Launch directly")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Esc"), "  ", labelStyle.Render("Back"), "  ", valueStyle.Render("Return to start page")),
			}, "\n"),
		)
	}

	if m.screen == screenWeather {
		info = lipgloss.JoinVertical(
			lipgloss.Left,
			info,
			"",
			labelStyle.Render("Current"),
			renderCurrentWeather(m, labelStyle, valueStyle),
			"",
			labelStyle.Render("Next 12 Hours"),
			renderHourlyForecast(m, chipStyle, valueStyle),
			"",
			labelStyle.Render("Next 7 Days"),
			renderDailyForecast(m, chipStyle, valueStyle),
			"",
			labelStyle.Render("Controls"),
			strings.Join([]string{
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Up/Down"), "  ", labelStyle.Render("Hourly"), "  ", valueStyle.Render("Scroll 12-hour view")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Left/Right"), "  ", labelStyle.Render("Daily"), "  ", valueStyle.Render("Scroll 7-day view")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("R"), "  ", labelStyle.Render("Refresh"), "  ", valueStyle.Render("Update weather now")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Esc"), "  ", labelStyle.Render("Back"), "  ", valueStyle.Render("Return to start page")),
			}, "\n"),
		)
	}

	footer := statusStyle.Render(m.status)

	content := lipgloss.JoinVertical(lipgloss.Center, cardStyle.Render(info), footer)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func fetchWeatherCmd() tea.Cmd {
	return func() tea.Msg {
		data, err := fetchWeatherData()
		return weatherResultMsg{data: data, err: err}
	}
}

func renderCurrentWeather(m model, labelStyle, valueStyle lipgloss.Style) string {
	if m.weatherBusy && m.weather == nil {
		return valueStyle.Render("Loading weather...")
	}
	if m.weather == nil {
		return valueStyle.Render("Weather unavailable.")
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		valueStyle.Render(fmt.Sprintf("%s  %d°%s  %s", m.weather.Location, m.weather.Temperature, m.weather.Scale, m.weather.Condition)),
	)
}

func renderHourlyForecast(m model, chipStyle, valueStyle lipgloss.Style) string {
	if m.weatherBusy && m.weather == nil {
		return valueStyle.Render("Loading hourly forecast...")
	}
	if m.weather == nil || len(m.weather.Hourly) == 0 {
		return valueStyle.Render("Hourly forecast unavailable.")
	}

	var rows []string
	start := clamp(m.hourlyStart, 0, max(0, len(m.weather.Hourly)-hourlyWindowSize))
	end := min(len(m.weather.Hourly), start+hourlyWindowSize)
	for _, item := range m.weather.Hourly[start:end] {
		rows = append(rows, lipgloss.JoinHorizontal(
			lipgloss.Top,
			chipStyle.Render(item.TimeLabel),
			"  ",
			valueStyle.Render(fmt.Sprintf("%d°%s  %s", item.Temperature, m.weather.Scale, item.Condition)),
		))
	}

	rows = append(rows, valueStyle.Render(fmt.Sprintf("Showing %d-%d of %d", start+1, end, len(m.weather.Hourly))))
	return strings.Join(rows, "\n")
}

func renderDailyForecast(m model, chipStyle, valueStyle lipgloss.Style) string {
	if m.weatherBusy && m.weather == nil {
		return valueStyle.Render("Loading daily forecast...")
	}
	if m.weather == nil || len(m.weather.Daily) == 0 {
		return valueStyle.Render("Daily forecast unavailable.")
	}

	cardStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#1F2937")).
		Padding(0, 1)

	var cards []string
	start := clamp(m.dailyStart, 0, max(0, len(m.weather.Daily)-dailyWindowSize))
	end := min(len(m.weather.Daily), start+dailyWindowSize)
	for _, item := range m.weather.Daily[start:end] {
		card := lipgloss.JoinVertical(
			lipgloss.Left,
			chipStyle.Render(item.DayLabel),
			valueStyle.Render(fmt.Sprintf("%d/%d°%s", item.High, item.Low, m.weather.Scale)),
			valueStyle.Render(item.Condition),
		)
		cards = append(cards, cardStyle.Render(card))
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		lipgloss.JoinHorizontal(lipgloss.Top, cards...),
		valueStyle.Render(fmt.Sprintf("Showing %d-%d of %d", start+1, end, len(m.weather.Daily))),
	)
}

const (
	hourlyWindowSize = 6
	dailyWindowSize  = 4
)

func (m model) weatherOrEmpty() weatherData {
	if m.weather == nil {
		return weatherData{}
	}
	return *m.weather
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func clamp(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}

func launchCmd(item launcherItem) tea.Cmd {
	return func() tea.Msg {
		if item.command == "" {
			return launchResultMsg{label: item.name, launch: true}
		}

		info, err := os.Stat(item.path)
		if err != nil {
			return launchResultMsg{err: fmt.Errorf("launch failed for %s: %w", item.name, err)}
		}
		if !info.IsDir() {
			return launchResultMsg{err: fmt.Errorf("launch path is not a directory: %s", item.path)}
		}

		psCommand := fmt.Sprintf(
			"Start-Process -WorkingDirectory '%s' cmd.exe -ArgumentList '/k', '%s'",
			escapePowerShellSingleQuoted(item.path),
			escapePowerShellSingleQuoted(item.command),
		)

		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psCommand)
		if err := cmd.Start(); err != nil {
			return launchResultMsg{err: fmt.Errorf("launch failed for %s: %w", item.name, err)}
		}

		return launchResultMsg{label: item.name, launch: true}
	}
}

func launchShellCmd(item shellItem) tea.Cmd {
	return func() tea.Msg {
		cmd := exec.Command(item.command, item.args...)
		if err := cmd.Start(); err != nil {
			return launchResultMsg{err: fmt.Errorf("launch failed for %s: %w", item.name, err)}
		}

		return launchResultMsg{label: item.name, launch: true}
	}
}

func availableShells() []shellItem {
	candidates := []shellItem{
		{key: "1", name: "PowerShell", description: "Windows PowerShell", command: "powershell.exe", args: []string{"-NoLogo"}},
		{key: "2", name: "PowerShell 7", description: "Modern pwsh shell", command: "pwsh.exe", args: []string{"-NoLogo"}},
		{key: "3", name: "Command Prompt", description: "Classic cmd.exe", command: "cmd.exe"},
		{key: "4", name: "WSL", description: "Windows Subsystem for Linux", command: "wsl.exe"},
		{key: "5", name: "Git Bash", description: "Git for Windows bash", command: "git-bash.exe"},
	}

	var shells []shellItem
	for _, item := range candidates {
		if shellExists(item.command) {
			shells = append(shells, item)
		}
	}

	return shells
}

var shellExists = func(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

func renderSelectionRow(selected bool, key, name, description string, chipStyle, nameStyle, valueStyle, listItemStyle, selectedItemStyle lipgloss.Style) string {
	chip := chipStyle.Render(key)
	title := nameStyle.Render(name)
	desc := valueStyle.Render(description)
	row := lipgloss.JoinHorizontal(lipgloss.Top, chip, "  ", title, "  ", desc)
	if selected {
		return selectedItemStyle.Render("> " + row)
	}
	return listItemStyle.Render("  " + row)
}

func homeStatus() string {
	return "Use Up/Down to choose an option, then Enter to select it."
}

func (m *model) activateHomeSelection() tea.Cmd {
	switch m.homeSelect {
	case 0, 5:
		return tea.Quit
	case 1:
		m.screen = screenLauncher
		m.status = "Choose an app to launch, or press Esc to go back."
		m.statusIsErr = false
	case 2:
		if len(m.shells) == 0 {
			m.status = "No alternate shells were detected."
			m.statusIsErr = true
			return nil
		}
		m.screen = screenShells
		m.status = "Choose a shell to launch in a new window, or press Esc to go back."
		m.statusIsErr = false
	case 3:
		m.screen = screenTyping
		m.typing = newTypingSession(m.now)
		m.typingAction = 0
		m.typingDetails = false
		m.status = "Type the prompt. The 30 second timer starts on your first keystroke."
		m.statusIsErr = false
	case 4:
		m.screen = screenWeather
		m.status = "Weather outlook for the next 12 hours and 7 days. Press Esc to go back."
		m.statusIsErr = false
		m.hourlyStart = 0
		m.dailyStart = 0
	}

	return nil
}

func (m *model) activateTypingAction() tea.Cmd {
	switch m.typingAction {
	case 0:
		m.typing = newTypingSession(m.now)
		m.screen = screenTyping
		m.status = "Typing test reset. The 30 second timer starts on your first keystroke."
		m.statusIsErr = false
		m.typingDetails = false
	case 1:
		m.screen = screenHome
		m.status = homeStatus()
		m.statusIsErr = false
	}

	return nil
}

func (m *model) finalizeTypingSession() tea.Cmd {
	if m.typing == nil {
		return nil
	}

	m.status = typingStatus(*m.typing)
	m.statusIsErr = false

	if !m.typing.completed || m.typing.recorded {
		return nil
	}

	m.typingDetails = true
	m.typing.recorded = true
	m.screen = screenTypingResults
	result := m.typing.result()
	m.typingProfile.record(result)
	return saveTypingProfileCmd(m.typingProfile)
}

func escapePowerShellSingleQuoted(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

func runningInCodexTerminal() bool {
	if os.Getenv("CODEX_THREAD_ID") != "" || os.Getenv("CODEX_MANAGED_BY_NPM") != "" {
		return true
	}

	termProgram := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	return slices.Contains([]string{"codex", "openai-codex"}, termProgram)
}

func main() {
	options := []tea.ProgramOption{}
	if !runningInCodexTerminal() {
		options = append(options, tea.WithAltScreen())
	}

	program := tea.NewProgram(initialModel(), options...)
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "terminal logon failed: %v\n", err)
		os.Exit(1)
	}
}
