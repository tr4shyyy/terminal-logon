package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
)

type faEntry struct {
	Name, Source, Kind, Target string
}

func faProgramsAvailable() bool {
	return os.Getenv("TERM_LOGON_FA_POWERSHELL") != "" &&
		os.Getenv("TERM_LOGON_FA_CATALOG") != "" && os.Getenv("TERM_LOGON_FA_LAUNCH") != ""
}

func faPowerShell(script string) *exec.Cmd {
	return exec.Command(os.Getenv("TERM_LOGON_FA_POWERSHELL"), "-NoProfile", "-NonInteractive", "-Command",
		"$ErrorActionPreference = 'Stop'; [Console]::InputEncoding = [Console]::OutputEncoding = [Text.UTF8Encoding]::new($false); "+script)
}

func loadFAPrograms() ([]programItem, error) {
	cmd := faPowerShell("$entries = @(& ([scriptblock]::Create($env:TERM_LOGON_FA_CATALOG))); ConvertTo-Json -InputObject $entries -Compress")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("could not read the fa app list: %w", err)
	}

	var entries []faEntry
	if err := json.Unmarshal(output, &entries); err != nil {
		return nil, fmt.Errorf("could not decode the fa app list: %w", err)
	}
	items := make([]programItem, 0, len(entries))
	for _, entry := range entries {
		items = append(items, programItem{name: entry.Name, description: entry.Source, kind: entry.Kind, path: entry.Target})
	}
	return items, nil
}

func launchFAProgramCmd(item programItem) tea.Cmd {
	return func() tea.Msg {
		target, err := json.Marshal(faEntry{Name: item.name, Source: item.description, Kind: item.kind, Target: item.path})
		if err != nil {
			return launchResultMsg{err: err}
		}
		cmd := faPowerShell("$target = [Console]::In.ReadToEnd() | ConvertFrom-Json; & ([scriptblock]::Create($env:TERM_LOGON_FA_LAUNCH)) -Target $target")
		cmd.Stdin = strings.NewReader(string(target))
		if err := cmd.Run(); err != nil {
			return launchResultMsg{err: fmt.Errorf("launch failed for %s: %w", item.name, err)}
		}
		return launchResultMsg{label: item.name, launch: true}
	}
}

func filterFAPrograms(items []programItem, query string) []programItem {
	needle := []rune(strings.ToLower(strings.TrimSpace(query)))
	if len(needle) == 0 {
		return items
	}
	var matches []programItem
	for _, item := range items {
		matched := 0
		for _, char := range item.name + " " + item.description {
			if unicode.ToLower(char) == needle[matched] {
				matched++
				if matched == len(needle) {
					matches = append(matches, item)
					break
				}
			}
		}
	}
	return matches
}

func (m model) updateFAPrograms(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	items := filterFAPrograms(m.programs, m.faQuery)
	switch msg.Type {
	case tea.KeyUp:
		m.programSelect = max(0, m.programSelect-1)
	case tea.KeyDown:
		m.programSelect = min(max(0, len(items)-1), m.programSelect+1)
	case tea.KeyEnter:
		if len(items) != 0 {
			return m, launchProgramCmd(items[m.programSelect])
		}
	case tea.KeyBackspace:
		query := []rune(m.faQuery)
		if len(query) != 0 {
			m.faQuery = string(query[:len(query)-1])
			m.programSelect = 0
		}
	case tea.KeyCtrlU:
		m.faQuery = ""
		m.programSelect = 0
	case tea.KeyRunes, tea.KeySpace:
		m.faQuery += string(msg.Runes)
		m.programSelect = 0
	}
	return m, nil
}
