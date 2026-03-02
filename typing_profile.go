package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const typingProfileFileName = "typing-profile.json"

type typingProfileLoadedMsg struct {
	profile typingProfile
	err     error
}

type typingProfileSavedMsg struct {
	err error
}

type typingProfile struct {
	Sessions      int            `json:"sessions"`
	BestWPM       int            `json:"best_wpm"`
	BestRawWPM    int            `json:"best_raw_wpm"`
	BestAccuracy  int            `json:"best_accuracy"`
	TotalWPM      int            `json:"total_wpm"`
	TotalRawWPM   int            `json:"total_raw_wpm"`
	TotalAccuracy int            `json:"total_accuracy"`
	LastResult    typingResult   `json:"last_result"`
	MissedWords   map[string]int `json:"missed_words"`
}

type typingResult struct {
	FinishedAt  time.Time      `json:"finished_at"`
	WPM         int            `json:"wpm"`
	RawWPM      int            `json:"raw_wpm"`
	Accuracy    int            `json:"accuracy"`
	Mistakes    int            `json:"mistakes"`
	MissedWords map[string]int `json:"missed_words"`
}

type missedWordStat struct {
	Word  string
	Count int
}

func loadTypingProfileCmd() tea.Cmd {
	return func() tea.Msg {
		profile, err := loadTypingProfile()
		return typingProfileLoadedMsg{profile: profile, err: err}
	}
}

func saveTypingProfileCmd(profile typingProfile) tea.Cmd {
	return func() tea.Msg {
		return typingProfileSavedMsg{err: saveTypingProfile(profile)}
	}
}

func loadTypingProfile() (typingProfile, error) {
	path, err := typingProfilePath()
	if err != nil {
		return typingProfile{}, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return typingProfile{MissedWords: map[string]int{}}, nil
		}
		return typingProfile{}, err
	}

	var profile typingProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		return typingProfile{}, err
	}

	if profile.MissedWords == nil {
		profile.MissedWords = map[string]int{}
	}

	if profile.LastResult.MissedWords == nil {
		profile.LastResult.MissedWords = map[string]int{}
	}

	return profile, nil
}

func saveTypingProfile(profile typingProfile) error {
	path, err := typingProfilePath()
	if err != nil {
		return err
	}

	if profile.MissedWords == nil {
		profile.MissedWords = map[string]int{}
	}

	data, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0o644)
}

func typingProfilePath() (string, error) {
	dir, err := termLogonDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, typingProfileFileName), nil
}

func termLogonDataDir() (string, error) {
	if root := strings.TrimSpace(os.Getenv("TERM_LOGON_HOME")); root != "" {
		return root, nil
	}

	exePath, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exePath)
		if strings.EqualFold(filepath.Base(exeDir), "bin") {
			return filepath.Dir(exeDir), nil
		}
	}

	return os.Getwd()
}

func (p *typingProfile) record(result typingResult) {
	if p.MissedWords == nil {
		p.MissedWords = map[string]int{}
	}

	p.Sessions++
	p.TotalWPM += result.WPM
	p.TotalRawWPM += result.RawWPM
	p.TotalAccuracy += result.Accuracy
	p.BestWPM = max(p.BestWPM, result.WPM)
	p.BestRawWPM = max(p.BestRawWPM, result.RawWPM)
	p.BestAccuracy = max(p.BestAccuracy, result.Accuracy)
	p.LastResult = result

	for word, count := range result.MissedWords {
		p.MissedWords[word] += count
	}
}

func (p typingProfile) averageWPM() int {
	if p.Sessions == 0 {
		return 0
	}
	return int(float64(p.TotalWPM)/float64(p.Sessions) + 0.5)
}

func (p typingProfile) averageRawWPM() int {
	if p.Sessions == 0 {
		return 0
	}
	return int(float64(p.TotalRawWPM)/float64(p.Sessions) + 0.5)
}

func (p typingProfile) averageAccuracy() int {
	if p.Sessions == 0 {
		return 0
	}
	return int(float64(p.TotalAccuracy)/float64(p.Sessions) + 0.5)
}

func (p typingProfile) topMissedWords(limit int) []missedWordStat {
	if limit <= 0 || len(p.MissedWords) == 0 {
		return nil
	}

	stats := make([]missedWordStat, 0, len(p.MissedWords))
	for word, count := range p.MissedWords {
		stats = append(stats, missedWordStat{Word: word, Count: count})
	}

	sort.Slice(stats, func(i, j int) bool {
		if stats[i].Count == stats[j].Count {
			return stats[i].Word < stats[j].Word
		}
		return stats[i].Count > stats[j].Count
	})

	if len(stats) > limit {
		stats = stats[:limit]
	}
	return stats
}
