package main

import (
	"testing"
	"time"
)

func TestTypingSessionRawWPMAndMissedWords(t *testing.T) {
	start := time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)
	session := &typingSession{
		prompt:       "quick amber",
		duration:     typingDuration,
		mistakeWords: map[string]int{},
	}

	session.handleKey("q", start)
	session.handleKey("x", start.Add(2*time.Second))
	session.handleKey("backspace", start.Add(3*time.Second))
	session.handleKey("u", start.Add(4*time.Second))
	session.handleKey("i", start.Add(5*time.Second))
	session.handleKey("c", start.Add(6*time.Second))
	session.handleKey("k", start.Add(7*time.Second))
	session.finish(start.Add(10*time.Second), false)

	if got := session.rawWPM(session.finishedAt); got != 7 {
		t.Fatalf("expected raw WPM 7, got %d", got)
	}
	if got := session.wpm(session.finishedAt); got != 6 {
		t.Fatalf("expected WPM 6, got %d", got)
	}
	if session.mistakeWords["quick"] != 1 {
		t.Fatalf("expected quick to have 1 recorded miss, got %d", session.mistakeWords["quick"])
	}
}

func TestTypingProfileRecordAggregatesHistory(t *testing.T) {
	profile := typingProfile{MissedWords: map[string]int{}}
	profile.record(typingResult{
		FinishedAt: time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC),
		WPM:        50,
		RawWPM:     62,
		Accuracy:   91,
		Mistakes:   3,
		MissedWords: map[string]int{
			"quick": 2,
			"amber": 1,
		},
	})
	profile.record(typingResult{
		FinishedAt: time.Date(2026, time.March, 2, 10, 5, 0, 0, time.UTC),
		WPM:        70,
		RawWPM:     78,
		Accuracy:   96,
		Mistakes:   1,
		MissedWords: map[string]int{
			"quick": 1,
		},
	})

	if profile.Sessions != 2 {
		t.Fatalf("expected 2 sessions, got %d", profile.Sessions)
	}
	if profile.averageWPM() != 60 {
		t.Fatalf("expected average WPM 60, got %d", profile.averageWPM())
	}
	if profile.averageRawWPM() != 70 {
		t.Fatalf("expected average raw WPM 70, got %d", profile.averageRawWPM())
	}
	if profile.averageAccuracy() != 94 {
		t.Fatalf("expected average accuracy 94, got %d", profile.averageAccuracy())
	}
	if profile.BestWPM != 70 || profile.BestRawWPM != 78 || profile.BestAccuracy != 96 {
		t.Fatalf("unexpected best metrics: %+v", profile)
	}

	top := profile.topMissedWords(2)
	if len(top) != 2 {
		t.Fatalf("expected 2 top missed words, got %d", len(top))
	}
	if top[0].Word != "quick" || top[0].Count != 3 {
		t.Fatalf("expected quick to be top missed word, got %+v", top[0])
	}
}
