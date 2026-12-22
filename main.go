package main

import (
	"fmt"
	"image"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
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
	screenPrograms
	screenShells
	screenWeather
	screenTyping
	screenTypingResults
	screenModelSelector
)

type model struct {
	width         int
	height        int
	shortcuts     []shortcut
	launchers     []launcherItem
	programs      []programItem
	shells        []shellItem
	homeSelect    int
	selected      int
	programSelect int
	shellSelect   int
	hourlyStart   int
	dailyStart    int
	now           time.Time
	status        string
	statusIsErr   bool
	commandMode   bool
	commandInput  string
	commandSeed   string
	commandIndex  int
	screen        screen
	typing        *typingSession
	typingAction  int
	typingDetails bool
	typingProfile typingProfile
	modelSelector *modelSelectorState
	programConfig string
	weather       *weatherData
	weatherBusy   bool
	particleFrame int
	panelMotion   panelMotion
	panelBackdrop lipgloss.Color
	useFA         bool
	faQuery       string
}

type tickMsg time.Time
type particleTickMsg struct{}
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
			{key: "P", label: "Programs", value: "Launch a configured program"},
			{key: "S", label: "Shells", value: "Choose a different shell"},
			{key: "T", label: "Typing", value: "Start a typing test"},
			{key: "W", label: "Weather", value: "Open forecast page"},
			{key: "Q", label: "Quit", value: "Close the splash"},
		},
		launchers: []launcherItem{
			{key: "1", name: "Neo", description: "Forge Neo", path: `S:\sd-webui-forge-neo`, command: `webui-user.bat`},
			{key: "4", name: "LLAMACPP SERVER", description: "Model selector"},
			{key: "5", name: "Image Server", description: "Infinite image browsing", path: `S:\infinite-image-browsing`, command: `venv\scripts\activate && python app.py --host 0.0.0.0 --port 7666 --sd_webui_config S:\sd-webui-forge-neo\config.json`},
			{key: "6", name: "ComfyUI", description: "Port 6769", path: `S:\ComfyUI`, command: `venv\scripts\activate.bat && python.exe main.py --port 6769`},
			{key: "7", name: "Kohya GUI", description: "Training UI", path: `N:\kohya_ss`, command: `gui-uv.bat`},
			{key: "8", name: "KoboldCpp", description: "LLM runtime", path: `N:\LLMs`, command: `koboldcpp.exe`},
			{key: "9", name: "SillyTavern", description: "Chat frontend", path: `N:\SillyTavern`, command: `updateandstart.bat`},
			{key: "0", name: "Shell Only", description: "Skip launcher", path: ``, command: ``},
		},
		shells:        availableShells(),
		status:        homeStatus(),
		screen:        screenHome,
		modelSelector: newModelSelectorState(),
		weatherBusy:   true,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tickCmd(), particleTickCmd(true), fetchWeatherCmd(), weatherRefreshCmd(), loadTypingProfileCmd(), loadProgramsCmd())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case panelMotionTick:
		return m.advancePanelMotion(msg)
	case particleTickMsg:
		active := m.screen <= screenWeather
		if active {
			m.particleFrame++
		}
		return m, particleTickCmd(active)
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
	case modelSelectorLoadedMsg:
		if m.modelSelector == nil {
			m.modelSelector = newModelSelectorState()
		}
		m.modelSelector.loading = false
		if msg.err != nil {
			m.status = fmt.Sprintf("Model list could not be loaded from %s: %v", msg.modelDir, msg.err)
			m.statusIsErr = true
			return m, nil
		}
		m.modelSelector.applyCatalog(msg.models, msg.mmproj)
		if len(msg.models) == 0 {
			m.status = fmt.Sprintf("No GGUF model files were found in %s.", msg.modelDir)
			m.statusIsErr = true
			return m, nil
		}
		m.status = fmt.Sprintf("Loaded %d model(s) and %d mmproj file(s).", len(msg.models), len(msg.mmproj))
		m.statusIsErr = false
		return m, nil
	case typingProfileLoadedMsg:
		if msg.err == nil {
			m.typingProfile = msg.profile
		}
		return m, nil
	case programsLoadedMsg:
		m.programs = msg.programs
		m.programConfig = msg.configPath
		if len(m.programs) == 0 {
			m.programSelect = 0
		} else {
			m.programSelect = clamp(m.programSelect, 0, len(m.programs)-1)
		}
		if msg.err != nil {
			m.status = "Programs could not be loaded: " + msg.err.Error()
			m.statusIsErr = true
			return m, nil
		}
		if m.screen == screenPrograms {
			m.status = programsScreenStatus(m.programConfig, len(m.programs))
			m.statusIsErr = false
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

		if m.commandMode {
			return m.handleCommandKey(msg)
		}
		if m.screen == screenPrograms && m.useFA && key != "esc" && key != "ctrl+c" {
			return m.updateFAPrograms(msg)
		}
		if key == ":" {
			m.commandMode = true
			m.commandInput = ""
			return m, nil
		}

		switch key {
		case "ctrl+c":
			return m, tea.Quit
		case "q":
			if m.screen != screenTyping {
				return m, tea.Quit
			}
		case "esc":
			if m.screen == screenWeather {
				cmd := m.showHomeOrWeather(screenHome)
				return m, cmd
			}
			if m.screen == screenLauncher || m.screen == screenPrograms || m.screen == screenShells || m.screen == screenTyping || m.screen == screenTypingResults {
				m.screen = screenHome
				m.status = homeStatus()
				m.statusIsErr = false
				return m, nil
			}
			if m.screen == screenModelSelector {
				m.screen = screenLauncher
				m.status = "Choose an app to launch, or press Esc to go back."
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
			case "enter", "l":
				return m, m.activateHomeSelection()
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
			case "enter", "l":
				return m, m.activateLauncherSelection(m.launchers[m.selected])
			case "left", "h":
				m.screen = screenHome
				m.status = homeStatus()
				m.statusIsErr = false
				return m, nil
			}
		}

		if m.screen == screenPrograms {
			switch key {
			case "up", "k":
				if m.programSelect > 0 {
					m.programSelect--
				}
				return m, nil
			case "down", "j":
				if m.programSelect < len(m.programs)-1 {
					m.programSelect++
				}
				return m, nil
			case "enter", "l":
				if len(m.programs) == 0 {
					return m, nil
				}
				return m, launchProgramCmd(m.programs[m.programSelect])
			case "left", "h":
				m.screen = screenHome
				m.status = homeStatus()
				m.statusIsErr = false
				return m, nil
			case "r":
				m.status = "Reloading programs config..."
				m.statusIsErr = false
				return m, loadProgramsCmd()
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
			case "enter", "l":
				return m, launchShellCmd(m.shells[m.shellSelect])
			case "left", "h":
				m.screen = screenHome
				m.status = homeStatus()
				m.statusIsErr = false
				return m, nil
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
			case "h":
				if m.typingDetails && m.typingAction > 0 {
					m.typingAction--
					return m, nil
				}
			case "l":
				if m.typingDetails && m.typingAction < len(typingActions)-1 {
					m.typingAction++
					return m, nil
				}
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
			case "left", "h":
				if m.typingAction > 0 {
					m.typingAction--
				}
				return m, nil
			case "right", "l":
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

		if m.screen == screenModelSelector {
			if m.modelSelector == nil {
				m.modelSelector = newModelSelectorState()
			}

			if m.modelSelector.handleTextInput(key) {
				return m, nil
			}

			switch key {
			case "up", "k":
				m.modelSelector.moveCursor(-1)
				return m, nil
			case "down", "j":
				m.modelSelector.moveCursor(1)
				return m, nil
			case "left", "h":
				m.modelSelector.adjustFocused(-1)
				return m, nil
			case "right", "l":
				m.modelSelector.adjustFocused(1)
				return m, nil
			case "r":
				m.modelSelector.loading = true
				m.status = "Refreshing model list..."
				m.statusIsErr = false
				return m, loadModelCatalogCmd(m.modelSelector.modelDir)
			case "enter":
				switch m.modelSelector.cursor {
				case modelFieldLaunch:
					config, err := m.modelSelector.buildLaunchConfig()
					if err != nil {
						m.status = err.Error()
						m.statusIsErr = true
						return m, nil
					}
					return m, launchModelSelectorCmd(config)
				case modelFieldBack:
					m.screen = screenLauncher
					m.status = "Choose an app to launch, or press Esc to go back."
					m.statusIsErr = false
					return m, nil
				default:
					m.modelSelector.adjustFocused(1)
					return m, nil
				}
			}
		}
	}

	return m, nil
}

func (m model) View() string {
	return m.view(nil)
}

func (m model) view(capture *mainPanel) string {
	theme := currentTheme()
	muted := theme.cyan
	panel := theme.panel
	text := theme.foreground

	cardStyle := lipgloss.NewStyle().
		Foreground(text).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.blue)

	chipStyle := lipgloss.NewStyle().
		Foreground(theme.background).
		Background(theme.blue).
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
		Background(panel).
		Padding(0, 1)

	selectedItemStyle := lipgloss.NewStyle().
		Foreground(theme.background).
		Background(theme.blue).
		Padding(0, 1).
		Bold(true)

	launcherNameStyle := lipgloss.NewStyle().
		Foreground(text).
		Bold(true)

	statusStyle := lipgloss.NewStyle().
		Foreground(muted).
		MarginTop(1)

	if m.statusIsErr {
		statusStyle = statusStyle.Foreground(theme.red)
	}

	if m.screen == screenTyping {
		titleStyle := lipgloss.NewStyle().
			Foreground(theme.background).
			Background(theme.magenta).
			Padding(0, 1).
			Bold(true)
		return renderTypingView(m, titleStyle, cardStyle, chipStyle, labelStyle, valueStyle, listItemStyle, selectedItemStyle, launcherNameStyle, statusStyle)
	}

	if m.screen == screenTypingResults {
		titleStyle := lipgloss.NewStyle().
			Foreground(theme.background).
			Background(theme.magenta).
			Padding(0, 1).
			Bold(true)
		return renderTypingResultsView(m, titleStyle, cardStyle, chipStyle, labelStyle, valueStyle, listItemStyle, selectedItemStyle, launcherNameStyle, statusStyle)
	}

	if m.screen == screenModelSelector {
		titleStyle := lipgloss.NewStyle().
			Foreground(theme.background).
			Background(theme.green).
			Padding(0, 1).
			Bold(true)
		return renderModelSelectorView(m, titleStyle, cardStyle, chipStyle, labelStyle, valueStyle, listItemStyle, selectedItemStyle, launcherNameStyle, statusStyle)
	}

	titleAccent := theme.magenta
	titleBackground := theme.green
	if m.screen == screenWeather {
		titleAccent = theme.yellow
		titleBackground = titleAccent
	}

	titleStyle := lipgloss.NewStyle().
		Foreground(theme.background).
		Background(titleBackground).
		Padding(0, 1).
		Bold(true)

	var popupTitle, popupHelp string
	var popupAccent lipgloss.Color
	var popupRows []string
	var popupSelection int
	switch m.screen {
	case screenLauncher:
		popupTitle, popupAccent, popupSelection = "Launcher", theme.cyan, m.selected
		for i, item := range m.launchers {
			popupRows = append(popupRows, renderSelectionRow(i == m.selected, "", item.name, item.description, chipStyle, launcherNameStyle, valueStyle, listItemStyle, selectedItemStyle))
		}
	case screenPrograms:
		popupTitle, popupAccent, popupSelection = "Programs", theme.green, m.programSelect
		popupHelp = ": Search  •  R Reload"
		items := m.programs
		if m.useFA {
			popupTitle = "Programs · Apps > " + m.faQuery + "█"
			popupHelp = "Type to filter  •  Backspace to edit"
			items = filterFAPrograms(items, m.faQuery)
		}
		for i, item := range items {
			popupRows = append(popupRows, renderSelectionRow(i == m.programSelect, "", item.name, item.description, chipStyle, launcherNameStyle, valueStyle, listItemStyle, selectedItemStyle))
		}
		if len(popupRows) == 0 {
			empty := "Add programs in programs.json."
			if m.useFA {
				empty = "No apps available."
				if m.faQuery != "" {
					empty = "No matching apps."
				}
			}
			popupRows = append(popupRows, valueStyle.Render(empty))
		}
	case screenShells:
		popupTitle, popupAccent, popupSelection = "Shells", theme.blue, m.shellSelect
		for i, item := range m.shells {
			popupRows = append(popupRows, renderSelectionRow(i == m.shellSelect, "", item.name, item.description, chipStyle, launcherNameStyle, valueStyle, listItemStyle, selectedItemStyle))
		}
	}

	var helpRows []string
	for i, item := range m.shortcuts {
		name := "  " + launcherNameStyle.Render(item.label)
		if i == m.homeSelect {
			name = selectedItemStyle.Padding(0).Render("> " + item.label)
		}
		row := " " + name + "  " + valueStyle.Render(item.value)
		helpRows = append(helpRows, row)
	}

	info := lipgloss.JoinVertical(lipgloss.Left, labelStyle.Render("Time"), valueStyle.Render(now))
	var homePanel mainPanel
	if m.screen == screenWeather {
		home := m
		home.screen = screenHome
		home.status = homeStatus()
		home.view(&homePanel)
	} else {
		info = lipgloss.JoinVertical(
			lipgloss.Left,
			titleStyle.Render("TERMINAL LOGON"),
			labelStyle.Render("Host"),
			valueStyle.Render(host),
			"",
			labelStyle.Render("Working directory"),
			valueStyle.Render(cwd),
			"",
			info,
		)
	}

	if m.screen == screenHome || popupTitle != "" {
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
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("J/K"), "  ", labelStyle.Render("Move"), "  ", valueStyle.Render("Change selection")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Enter"), "  ", labelStyle.Render("Select"), "  ", valueStyle.Render("Open the highlighted item")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Q"), "  ", labelStyle.Render("Quit"), "  ", valueStyle.Render("Close the splash")),
			}, "\n"),
		)
	}

	if m.screen == screenWeather {
		info = lipgloss.JoinVertical(
			lipgloss.Left,
			info,
			labelStyle.Render("Current"),
			renderCurrentWeather(m, labelStyle, valueStyle),
			"",
			labelStyle.Render("Next 12 Hours"),
			renderHourlyForecast(m, chipStyle, valueStyle),
			"",
			labelStyle.Render("Next 7 Days"),
			renderDailyForecast(m, chipStyle, valueStyle, homePanel.clearPanel.Dx()-cardStyle.GetHorizontalFrameSize()),
			labelStyle.Render("Controls"),
			strings.Join([]string{
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("J/K"), "  ", labelStyle.Render("Hourly"), "  ", valueStyle.Render("Scroll 12-hour view")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("H/L"), "  ", labelStyle.Render("Daily"), "  ", valueStyle.Render("Scroll 7-day view")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("R"), "  ", labelStyle.Render("Refresh"), "  ", valueStyle.Render("Update weather now")),
				lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Esc"), "  ", labelStyle.Render("Back"), "  ", valueStyle.Render("Return to start page")),
			}, "\n"),
		)
	}

	cardWidth := max(lipgloss.Width(info), 48)
	if m.screen == screenWeather {
		cardWidth = homePanel.clearPanel.Dx() - cardStyle.GetHorizontalBorderSize()
		cardStyle = cardStyle.Height(homePanel.clearPanel.Dy() - cardStyle.GetVerticalBorderSize())
		lines := strings.Split(info, "\n")
		for i, line := range lines {
			lines[i] = ansi.Truncate(line, cardWidth-cardStyle.GetHorizontalPadding(), "…")
		}
		info = strings.Join(lines, "\n")
	}
	card := cardStyle.Width(cardWidth).Render(info)
	commandLine := renderCommandLine(m, theme, titleAccent, lipgloss.Width(card))
	spacer := ""
	if m.screen == screenWeather {
		rows := lipgloss.Height(homePanel.content) - lipgloss.Height(card) - lipgloss.Height(commandLine)
		spacer = strings.Repeat("\n", max(0, rows-1))
	}
	content := lipgloss.JoinVertical(lipgloss.Center, card, spacer, commandLine)
	cardWidth, cardHeight := lipgloss.Size(card)
	left := (lipgloss.Width(content) - cardWidth + 1) / 2
	clearPanel := image.Rect(left, 0, left+cardWidth, cardHeight)
	panelView := mainPanel{content: content, clearPanel: clearPanel, accent: titleAccent}
	if m.screen == screenWeather {
		panelView.weatherMix = 1
	}
	if capture != nil {
		*capture = panelView
		return ""
	}
	if !m.panelMotion.started.IsZero() && m.panelMotion.target == m.screen {
		panelView = m.panelMotion.frame(panelView)
	}
	content = panelView.render(theme)
	if popupTitle == "" {
		return renderParticleBackground(m.width, m.height, theme, content, m.particleFrame)
	}
	return renderMenuPopup(m, theme, popupAccent, popupTitle, popupHelp, popupRows, popupSelection, content, lipgloss.Height(commandLine)+2)
}

func renderMenuPopup(m model, theme appTheme, accent lipgloss.Color, title, extraHelp string, rows []string, selected int, background string, footerHeight int) string {
	width, height := m.width, m.height
	if width <= 0 {
		width = lipgloss.Width(background)
	}
	if height <= 0 {
		height = lipgloss.Height(background)
	}
	if width < 8 || height <= footerHeight {
		return ansi.Truncate(title, width, "")
	}

	help := "↑/↓ Move  •  Enter Launch  •  Esc Close"
	if extraHelp != "" {
		help += "\n" + extraHelp
	}
	helpLines := strings.Split(help, "\n")
	centerPicker := m.screen == screenPrograms && m.useFA
	reservedHeight := footerHeight
	if centerPicker {
		reservedHeight += footerHeight
	}
	visibleCount := clamp(height-reservedHeight-len(helpLines)-6, 1, max(1, len(rows)))
	start := clamp(selected-visibleCount+1, 0, max(0, len(rows)-visibleCount))
	end := min(start+visibleCount, len(rows))

	header := title
	if end-start < len(rows) {
		header = fmt.Sprintf("%s  %d–%d/%d", title, start+1, end, len(rows))
	}
	lines := append([]string{lipgloss.NewStyle().Foreground(accent).Bold(true).Render(header), ""}, rows[start:end]...)
	lines = append(lines, "")
	hintStyle := lipgloss.NewStyle().Foreground(theme.cyan)
	for _, line := range helpLines {
		lines = append(lines, hintStyle.Render(line))
	}

	box := lipgloss.NewStyle().
		Background(theme.panel).
		Foreground(theme.foreground).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent).
		BorderBackground(theme.panel).
		Padding(0, 2)
	innerWidth := min(max(46, lipgloss.Width(strings.Join(lines, "\n"))), width-box.GetHorizontalFrameSize())
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, innerWidth, "…")
	}
	popup := box.Width(innerWidth + box.GetHorizontalPadding()).Render(strings.Join(lines, "\n"))
	if lipgloss.Height(popup) > height-footerHeight {
		// Keep the selected entry and command line accessible in very short windows.
		compact := []string{header}
		if len(rows) > 0 && height-footerHeight > 1 {
			compact = append(compact, rows[clamp(selected, 0, len(rows)-1)])
		}
		popup = lipgloss.NewStyle().Background(theme.panel).Render(strings.Join(compact, "\n"))
	}

	canvas := renderParticleBackground(width, height, theme, background, m.particleFrame)
	return compositeMenuPopup(canvas, popup, theme, width, height, footerHeight, centerPicker)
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

func renderDailyForecast(m model, chipStyle, valueStyle lipgloss.Style, width int) string {
	if m.weatherBusy && m.weather == nil {
		return valueStyle.Render("Loading daily forecast...")
	}
	if m.weather == nil || len(m.weather.Daily) == 0 {
		return valueStyle.Render("Daily forecast unavailable.")
	}

	theme := currentTheme()
	cardStyle := lipgloss.NewStyle().
		Background(theme.panel).
		Foreground(theme.foreground).
		Border(lipgloss.NormalBorder()).
		BorderForeground(theme.blue).
		Padding(0, 1)

	var cards []string
	start := clamp(m.dailyStart, 0, max(0, len(m.weather.Daily)-dailyWindowSize))
	end := min(len(m.weather.Daily), start+dailyWindowSize)
	cardWidth := width/(end-start) - cardStyle.GetHorizontalFrameSize()
	for _, item := range m.weather.Daily[start:end] {
		card := lipgloss.JoinVertical(
			lipgloss.Left,
			ansi.Truncate(chipStyle.Render(item.DayLabel), cardWidth, "…"),
			valueStyle.Render(ansi.Truncate(fmt.Sprintf("%d/%d°%s", item.High, item.Low, m.weather.Scale), cardWidth, "…")),
			valueStyle.Render(ansi.Truncate(item.Condition, cardWidth, "…")),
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
	title := nameStyle.Render(name)
	desc := valueStyle.Render(description)
	segments := []string{title, "  ", desc}
	if strings.TrimSpace(key) != "" {
		segments = append([]string{chipStyle.Render(key), "  "}, segments...)
	}
	row := lipgloss.JoinHorizontal(lipgloss.Top, segments...)
	if selected {
		return selectedItemStyle.Render("> " + row)
	}
	return listItemStyle.Render("  " + row)
}

func renderCommandLine(m model, theme appTheme, accent lipgloss.Color, width int) string {
	lineStyle := lipgloss.NewStyle().
		Width(width).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent).
		Background(blendColor(theme.panel, accent, 0.12)).
		Padding(0, 1)

	promptStyle := lipgloss.NewStyle().
		Foreground(accent).
		Bold(true)

	inputStyle := lipgloss.NewStyle().
		Foreground(theme.foreground)

	selectedSuggestionStyle := lipgloss.NewStyle().
		Foreground(theme.background).
		Background(accent).
		Padding(0, 1)

	placeholderStyle := lipgloss.NewStyle().
		Foreground(theme.cyan)
	if m.statusIsErr {
		placeholderStyle = placeholderStyle.Foreground(theme.red)
	}

	var body string
	if m.commandMode {
		inputRow := lipgloss.JoinHorizontal(
			lipgloss.Top,
			promptStyle.Render(":"),
			inputStyle.Render(m.commandInput+"█"),
		)
		suggestionsRow := renderProgramCommandSuggestions(m, placeholderStyle, selectedSuggestionStyle)
		if suggestionsRow != "" {
			body = lipgloss.JoinVertical(lipgloss.Left, inputRow, suggestionsRow)
		} else {
			body = inputRow
		}
	} else {
		body = placeholderStyle.Render(commandPlaceholder(m))
	}

	return lineStyle.Render(body)
}

func renderDashboardPanel(theme appTheme, width int, accent lipgloss.Color, title, body string) string {
	headerStyle := lipgloss.NewStyle().
		Foreground(theme.background).
		Background(accent).
		Padding(0, 1).
		Bold(true)

	panelStyle := lipgloss.NewStyle().
		Width(width).
		Background(theme.panel).
		Foreground(theme.foreground).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent).
		Padding(1, 2)

	return panelStyle.Render(
		lipgloss.JoinVertical(
			lipgloss.Left,
			headerStyle.Render(title),
			renderGradientBar(max(8, width-6), accent, theme.cyan),
			"",
			body,
		),
	)
}

func homeStatus() string {
	return "Use j/k to choose an option, Enter to select it, or type :help for commands."
}

func (m *model) activateLauncherSelection(item launcherItem) tea.Cmd {
	if item.key != "4" {
		return launchCmd(item)
	}

	if m.modelSelector == nil {
		m.modelSelector = newModelSelectorState()
	}

	m.screen = screenModelSelector
	m.modelSelector.loading = true
	m.status = "Choose a model and launch settings, or press Esc to return to the launcher."
	m.statusIsErr = false
	return loadModelCatalogCmd(m.modelSelector.modelDir)
}

func (m *model) handleCommandKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return *m, tea.Quit
	case tea.KeyEsc:
		m.clearCommandInput()
		return *m, nil
	case tea.KeyEnter:
		command := m.commandInput
		m.clearCommandInput()
		return *m, m.executeCommand(command)
	case tea.KeyBackspace, tea.KeyCtrlH:
		if m.commandInput == "" {
			m.clearCommandInput()
			return *m, nil
		}
		m.resetCommandCompletion()
		runes := []rune(m.commandInput)
		m.commandInput = string(runes[:len(runes)-1])
		return *m, nil
	case tea.KeyTab:
		if m.screen == screenPrograms {
			m.cycleProgramCommandSuggestion(1)
			return *m, nil
		}
	case tea.KeyShiftTab:
		if m.screen == screenPrograms {
			m.cycleProgramCommandSuggestion(-1)
			return *m, nil
		}
	}

	if msg.Type == tea.KeyRunes {
		text := msg.String()
		if text != ":" {
			m.resetCommandCompletion()
			m.commandInput += text
		}
	}

	return *m, nil
}

func (m *model) executeCommand(raw string) tea.Cmd {
	command := strings.TrimSpace(strings.TrimPrefix(raw, ":"))
	switch strings.ToLower(command) {
	case "", "help", "?":
		m.status = commandHelpText()
		m.statusIsErr = false
		return nil
	case "home":
		return m.showHomeOrWeather(screenHome)
	case "launcher", "launchers":
		m.homeSelect = 1
		return m.activateHomeSelection()
	case "program", "programs":
		m.homeSelect = 2
		return m.activateHomeSelection()
	case "shell", "shells":
		m.homeSelect = 3
		return m.activateHomeSelection()
	case "typing", "type":
		m.homeSelect = 4
		return m.activateHomeSelection()
	case "weather":
		m.homeSelect = 5
		return m.activateHomeSelection()
	case "continue", "start", "quit", "exit", "q":
		return tea.Quit
	case "model", "models":
		return m.openModelSelectorCommand()
	case "refresh", "reload":
		return m.refreshCurrentScreen()
	default:
		if m.screen == screenPrograms {
			item, err := resolveProgramCommand(m.programs, command)
			if err == nil {
				m.status = "Launching " + item.name + "..."
				m.statusIsErr = false
				return programLauncherCmd(item)
			}
			m.status = err.Error() + ". Press Tab to cycle matches."
			m.statusIsErr = true
			return nil
		}
		m.status = fmt.Sprintf("Unknown command: %s. Type :help for available commands.", command)
		m.statusIsErr = true
		return nil
	}
}

func (m *model) clearCommandInput() {
	m.commandMode = false
	m.commandInput = ""
	m.resetCommandCompletion()
}

func (m *model) resetCommandCompletion() {
	m.commandSeed = ""
	m.commandIndex = 0
}

func (m *model) cycleProgramCommandSuggestion(delta int) {
	matches := programCommandSuggestions(m.programs, m.commandSeed)
	if m.commandSeed == "" || len(matches) == 0 {
		m.commandSeed = m.commandInput
		m.commandIndex = 0
		matches = programCommandSuggestions(m.programs, m.commandSeed)
		if len(matches) == 0 {
			return
		}
		if delta < 0 {
			m.commandIndex = len(matches) - 1
		}
	} else {
		m.commandIndex = (m.commandIndex + delta + len(matches)) % len(matches)
	}

	m.commandInput = matches[m.commandIndex].name
}

func renderProgramCommandSuggestions(m model, valueStyle, selectedSuggestionStyle lipgloss.Style) string {
	if m.screen != screenPrograms {
		return ""
	}

	query := m.commandInput
	selected := 0
	if m.commandSeed != "" {
		query = m.commandSeed
		selected = m.commandIndex
	}

	matches := programCommandSuggestions(m.programs, query)
	if len(matches) == 0 {
		if len(m.programs) == 0 {
			return valueStyle.Render("No configured programs to complete.")
		}
		return valueStyle.Render("Tab cycles listed program names.")
	}

	if selected >= len(matches) {
		selected = 0
	}

	parts := make([]string, 0, min(len(matches), 4)+1)
	parts = append(parts, valueStyle.Render("Matches"))
	for i, item := range matches[:min(len(matches), 4)] {
		if i == selected {
			parts = append(parts, selectedSuggestionStyle.Render(item.name))
			continue
		}
		parts = append(parts, valueStyle.Render(item.name))
	}
	if len(matches) > 4 {
		parts = append(parts, valueStyle.Render("..."))
	}
	return strings.Join(parts, "  ")
}

func (m *model) openModelSelectorCommand() tea.Cmd {
	for _, item := range m.launchers {
		if item.key == "4" || strings.EqualFold(item.description, "Model selector") {
			m.selected = max(0, indexOfLauncher(m.launchers, item.key))
			return m.activateLauncherSelection(item)
		}
	}

	m.status = "Model selector launcher was not found."
	m.statusIsErr = true
	return nil
}

func indexOfLauncher(items []launcherItem, key string) int {
	for i, item := range items {
		if item.key == key {
			return i
		}
	}
	return 0
}

func (m *model) refreshCurrentScreen() tea.Cmd {
	switch m.screen {
	case screenPrograms:
		m.status = "Reloading programs config..."
		m.statusIsErr = false
		return loadProgramsCmd()
	case screenWeather:
		m.weatherBusy = true
		m.status = "Refreshing weather..."
		m.statusIsErr = false
		return fetchWeatherCmd()
	case screenModelSelector:
		if m.modelSelector == nil {
			m.modelSelector = newModelSelectorState()
		}
		m.modelSelector.loading = true
		m.status = "Refreshing model list..."
		m.statusIsErr = false
		return loadModelCatalogCmd(m.modelSelector.modelDir)
	default:
		m.status = "Nothing to refresh on this screen."
		m.statusIsErr = true
		return nil
	}
}

func commandPlaceholder(m model) string {
	if text := strings.TrimSpace(m.status); text != "" {
		return text
	}
	return "Type :help for commands."
}

func commandHelpText() string {
	return "Commands: home, launcher, programs, shells, typing, weather, model, refresh, continue, quit. On the Programs page, type a program name and use Tab to cycle matches."
}

func (m *model) activateHomeSelection() tea.Cmd {
	switch m.homeSelect {
	case 0, 6:
		return tea.Quit
	case 1:
		m.screen = screenLauncher
		m.status = "Choose an app to launch, or press Esc to go back."
		m.statusIsErr = false
	case 2:
		m.screen = screenPrograms
		if m.useFA {
			m.faQuery = ""
			m.programSelect = 0
			if !m.statusIsErr {
				m.status = "Type to filter the app list."
			}
			return nil
		}
		m.status = programsScreenStatus(m.programConfig, len(m.programs))
		m.statusIsErr = false
	case 3:
		if len(m.shells) == 0 {
			m.status = "No alternate shells were detected."
			m.statusIsErr = true
			return nil
		}
		m.screen = screenShells
		m.status = "Choose a shell to launch in a new window, or press Esc to go back."
		m.statusIsErr = false
	case 4:
		m.screen = screenTyping
		m.typing = newTypingSession(m.now)
		m.typingAction = 0
		m.typingDetails = false
		m.status = "Type the prompt. The 30 second timer starts on your first keystroke."
		m.statusIsErr = false
	case 5:
		return m.showHomeOrWeather(screenWeather)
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
	options := []tea.ProgramOption{tea.WithFPS(panelMotionFPS)}
	if !runningInCodexTerminal() {
		options = append(options, tea.WithAltScreen())
	}

	m := initialModel()
	m.panelBackdrop = terminalPanelBackdrop()
	if faProgramsAvailable() {
		m.useFA = true
		m.shortcuts[2].value = "Open the fuzzy app picker"
	}
	program := tea.NewProgram(m, options...)
	_, err := program.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "terminal logon failed: %v\n", err)
		os.Exit(1)
	}
}
