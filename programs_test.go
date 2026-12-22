package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadProgramsMissingConfigReturnsEmptyList(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("TERM_LOGON_HOME", tempDir)

	programs, configPath, err := loadPrograms()
	if err != nil {
		t.Fatalf("loadPrograms() error = %v, want nil", err)
	}
	if len(programs) != 0 {
		t.Fatalf("len(programs) = %d, want 0", len(programs))
	}

	wantPath := filepath.Join(tempDir, programsConfigFileName)
	if configPath != wantPath {
		t.Fatalf("configPath = %q, want %q", configPath, wantPath)
	}
}

func TestLoadProgramsParsesConfigAndNormalizesEntries(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("TERM_LOGON_HOME", tempDir)

	config := `{
  "programs": [
    {
      "name": "Notepad",
      "description": "Scratch pad",
      "path": "C:\\Windows\\System32\\notepad.exe",
      "args": ["notes.txt"],
      "runAsAdmin": true
    },
    {
      "path": "C:\\Apps\\Toolbox\\toolbox.exe"
    },
    {
      "path": "   "
    }
  ]
}`

	if err := os.WriteFile(filepath.Join(tempDir, programsConfigFileName), []byte(config), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	programs, _, err := loadPrograms()
	if err != nil {
		t.Fatalf("loadPrograms() error = %v, want nil", err)
	}
	if len(programs) != 2 {
		t.Fatalf("len(programs) = %d, want 2", len(programs))
	}

	if programs[0].key != "1" {
		t.Fatalf("programs[0].key = %q, want 1", programs[0].key)
	}
	if programs[0].name != "Notepad" {
		t.Fatalf("programs[0].name = %q, want Notepad", programs[0].name)
	}
	if programs[0].description != "Scratch pad" {
		t.Fatalf("programs[0].description = %q, want Scratch pad", programs[0].description)
	}
	if len(programs[0].args) != 1 || programs[0].args[0] != "notes.txt" {
		t.Fatalf("programs[0].args = %#v, want [notes.txt]", programs[0].args)
	}
	if !programs[0].runAsAdmin {
		t.Fatalf("programs[0].runAsAdmin = false, want true")
	}

	if programs[1].name != "toolbox" {
		t.Fatalf("programs[1].name = %q, want toolbox", programs[1].name)
	}
	if programs[1].description != `C:\Apps\Toolbox\toolbox.exe` {
		t.Fatalf("programs[1].description = %q, want path fallback", programs[1].description)
	}
}

func TestReadProgramsConfigSupportsArrayRoot(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, programsConfigFileName)
	config := `[
  {
    "name": "Paint",
    "path": "C:\\Windows\\System32\\mspaint.exe"
  }
]`

	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	parsed, err := readProgramsConfig(configPath)
	if err != nil {
		t.Fatalf("readProgramsConfig() error = %v, want nil", err)
	}
	if len(parsed.Programs) != 1 {
		t.Fatalf("len(parsed.Programs) = %d, want 1", len(parsed.Programs))
	}
	if parsed.Programs[0].Name != "Paint" {
		t.Fatalf("parsed.Programs[0].Name = %q, want Paint", parsed.Programs[0].Name)
	}
}

func TestProgramKeyLabel(t *testing.T) {
	cases := []struct {
		index int
		want  string
	}{
		{index: 0, want: "1"},
		{index: 8, want: "9"},
		{index: 9, want: "0"},
		{index: 10, want: "A"},
		{index: 35, want: "Z"},
		{index: 36, want: "37"},
	}

	for _, tc := range cases {
		if got := programKeyLabel(tc.index); got != tc.want {
			t.Fatalf("programKeyLabel(%d) = %q, want %q", tc.index, got, tc.want)
		}
	}
}

func TestBuildProgramStartProcessCommandIncludesRunAsVerb(t *testing.T) {
	item := programItem{
		path:       `C:\Users\tr4shy\scripts\AutoHotkey\window-resize.exe`,
		args:       []string{"--flag", "value"},
		runAsAdmin: true,
	}

	got := buildProgramStartProcessCommand(item)

	if want := "-Verb RunAs"; !strings.Contains(got, want) {
		t.Fatalf("buildProgramStartProcessCommand() = %q, want substring %q", got, want)
	}
	if want := "'--flag', 'value'"; !strings.Contains(got, want) {
		t.Fatalf("buildProgramStartProcessCommand() = %q, want argument list %q", got, want)
	}
}

func TestProgramCommandSuggestionsMatchesPrefixes(t *testing.T) {
	items := []programItem{
		{name: "Notepad"},
		{name: "Node"},
		{name: "Paint"},
	}

	got := programCommandSuggestions(items, "no")

	if len(got) != 2 {
		t.Fatalf("len(programCommandSuggestions()) = %d, want 2", len(got))
	}
	if got[0].name != "Notepad" || got[1].name != "Node" {
		t.Fatalf("programCommandSuggestions() = %#v, want Notepad and Node", got)
	}
}

func TestResolveProgramCommandSupportsExactAndUniquePrefix(t *testing.T) {
	items := []programItem{
		{name: "Notepad"},
		{name: "Paint"},
	}

	exact, err := resolveProgramCommand(items, "notepad")
	if err != nil {
		t.Fatalf("resolveProgramCommand(exact) error = %v, want nil", err)
	}
	if exact.name != "Notepad" {
		t.Fatalf("resolveProgramCommand(exact).name = %q, want Notepad", exact.name)
	}

	prefix, err := resolveProgramCommand(items, "pai")
	if err != nil {
		t.Fatalf("resolveProgramCommand(prefix) error = %v, want nil", err)
	}
	if prefix.name != "Paint" {
		t.Fatalf("resolveProgramCommand(prefix).name = %q, want Paint", prefix.name)
	}
}

func TestResolveProgramCommandRejectsAmbiguousNames(t *testing.T) {
	items := []programItem{
		{name: "Notepad"},
		{name: "Node"},
	}

	_, err := resolveProgramCommand(items, "n")
	if err == nil {
		t.Fatalf("resolveProgramCommand(ambiguous) error = nil, want error")
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("resolveProgramCommand(ambiguous) error = %q, want ambiguous hint", err.Error())
	}
}
