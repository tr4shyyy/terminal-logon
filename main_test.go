package main

import "testing"

func TestHomeStatus(t *testing.T) {
	got := homeStatus()
	want := "Use Up/Down to choose an option, then Enter to select it."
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
