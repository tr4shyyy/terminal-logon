package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

const programsConfigFileName = "programs.json"

type programEntry struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Path        string   `json:"path"`
	Args        []string `json:"args"`
	RunAsAdmin  bool     `json:"runAsAdmin"`
}

type programConfig struct {
	Programs []programEntry `json:"programs"`
}

type programItem struct {
	key         string
	name        string
	description string
	path        string
	args        []string
	runAsAdmin  bool
	kind        string
}

type programsLoadedMsg struct {
	programs   []programItem
	configPath string
	err        error
}

var programLauncherCmd = launchProgramCmd

func loadProgramsCmd() tea.Cmd {
	return func() tea.Msg {
		programs, configPath, err := loadPrograms()
		return programsLoadedMsg{
			programs:   programs,
			configPath: configPath,
			err:        err,
		}
	}
}

func loadPrograms() ([]programItem, string, error) {
	if faProgramsAvailable() {
		items, err := loadFAPrograms()
		return items, "fa", err
	}
	configPath, err := programsConfigPath()
	if err != nil {
		return nil, "", err
	}

	config, err := readProgramsConfig(configPath)
	if err != nil {
		return nil, configPath, err
	}

	return configToProgramItems(config.Programs), configPath, nil
}

func readProgramsConfig(path string) (programConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return programConfig{}, nil
		}
		return programConfig{}, err
	}

	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return programConfig{}, nil
	}

	if data[0] == '[' {
		var entries []programEntry
		if err := json.Unmarshal(data, &entries); err != nil {
			return programConfig{}, err
		}
		return programConfig{Programs: entries}, nil
	}

	var config programConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return programConfig{}, err
	}
	return config, nil
}

func configToProgramItems(entries []programEntry) []programItem {
	items := make([]programItem, 0, len(entries))
	for _, entry := range entries {
		path := strings.TrimSpace(entry.Path)
		if path == "" {
			continue
		}

		items = append(items, programItem{
			key:         programKeyLabel(len(items)),
			name:        programDisplayName(entry, len(items)+1),
			description: programDescription(entry),
			path:        path,
			args:        append([]string(nil), entry.Args...),
			runAsAdmin:  entry.RunAsAdmin,
		})
	}
	return items
}

func programsConfigPath() (string, error) {
	dir, err := termLogonDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, programsConfigFileName), nil
}

func launchProgramCmd(item programItem) tea.Cmd {
	if item.kind != "" {
		return launchFAProgramCmd(item)
	}
	return func() tea.Msg {
		exePath := strings.TrimSpace(item.path)
		if exePath == "" {
			return launchResultMsg{err: fmt.Errorf("launch failed for %s: executable path is empty", item.name)}
		}

		info, err := os.Stat(exePath)
		if err != nil {
			return launchResultMsg{err: fmt.Errorf("launch failed for %s: %w", item.name, err)}
		}
		if info.IsDir() {
			return launchResultMsg{err: fmt.Errorf("launch path is a directory: %s", exePath)}
		}

		psCommand := buildProgramStartProcessCommand(item)

		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psCommand)
		if err := cmd.Start(); err != nil {
			return launchResultMsg{err: fmt.Errorf("launch failed for %s: %w", item.name, err)}
		}

		return launchResultMsg{label: item.name, launch: true}
	}
}

func normalizedProgramCommand(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func programCommandSuggestions(items []programItem, raw string) []programItem {
	query := normalizedProgramCommand(raw)
	if len(items) == 0 {
		return nil
	}
	if query == "" {
		return append([]programItem(nil), items...)
	}

	matches := make([]programItem, 0, len(items))
	for _, item := range items {
		name := normalizedProgramCommand(item.name)
		if strings.HasPrefix(name, query) {
			matches = append(matches, item)
		}
	}
	return matches
}

func resolveProgramCommand(items []programItem, raw string) (programItem, error) {
	query := strings.TrimSpace(raw)
	if query == "" {
		return programItem{}, fmt.Errorf("type a program name or press Tab to browse program matches")
	}

	normalizedQuery := normalizedProgramCommand(query)
	for _, item := range items {
		if normalizedProgramCommand(item.name) == normalizedQuery {
			return item, nil
		}
	}

	matches := programCommandSuggestions(items, query)
	switch len(matches) {
	case 0:
		return programItem{}, fmt.Errorf("no configured program matches %q", query)
	case 1:
		return matches[0], nil
	default:
		names := make([]string, 0, min(len(matches), 4))
		for _, item := range matches[:min(len(matches), 4)] {
			names = append(names, item.name)
		}
		suffix := ""
		if len(matches) > len(names) {
			suffix = ", ..."
		}
		return programItem{}, fmt.Errorf("program name %q is ambiguous: %s%s", query, strings.Join(names, ", "), suffix)
	}
}

func formatPowerShellArgumentList(args []string) string {
	if len(args) == 0 {
		return ""
	}

	escaped := make([]string, 0, len(args))
	for _, arg := range args {
		escaped = append(escaped, fmt.Sprintf("'%s'", escapePowerShellSingleQuoted(arg)))
	}

	return " -ArgumentList " + strings.Join(escaped, ", ")
}

func buildProgramStartProcessCommand(item programItem) string {
	verbClause := ""
	if item.runAsAdmin {
		verbClause = " -Verb RunAs"
	}

	return fmt.Sprintf(
		"Start-Process -FilePath '%s' -WorkingDirectory '%s'%s%s",
		escapePowerShellSingleQuoted(item.path),
		escapePowerShellSingleQuoted(filepath.Dir(item.path)),
		formatPowerShellArgumentList(item.args),
		verbClause,
	)
}

func programDisplayName(entry programEntry, index int) string {
	if name := strings.TrimSpace(entry.Name); name != "" {
		return name
	}

	base := strings.TrimSuffix(filepath.Base(strings.TrimSpace(entry.Path)), filepath.Ext(strings.TrimSpace(entry.Path)))
	if base != "" && base != "." {
		return base
	}

	return "Program " + strconv.Itoa(index)
}

func programDescription(entry programEntry) string {
	if description := strings.TrimSpace(entry.Description); description != "" {
		return description
	}
	return strings.TrimSpace(entry.Path)
}

func programKeyLabel(index int) string {
	switch {
	case index < 9:
		return strconv.Itoa(index + 1)
	case index == 9:
		return "0"
	case index < 36:
		return strings.ToUpper(string(rune('a' + index - 10)))
	default:
		return strconv.Itoa(index + 1)
	}
}

func programsScreenStatus(configPath string, count int) string {
	if configPath == "fa" {
		return fmt.Sprintf("%d apps from fa. Type to filter the list.", count)
	}
	configName := programsConfigFileName
	if trimmed := strings.TrimSpace(configPath); trimmed != "" {
		configName = filepath.Base(trimmed)
	}

	if count == 0 {
		return "No programs configured. Add .exe paths to " + configName + " and press R to reload."
	}

	return "Choose a program to launch, or type : plus a name on this page. Press R to reload " + configName + "."
}
