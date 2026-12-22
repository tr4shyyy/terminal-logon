package main

import (
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	llamaInstallDir                   = `R:\llama.cpp-b12977`
	modelSelectorModelDir             = `R:\models`
	vllmPythonModule                  = "vllm.entrypoints.openai.api_server"
	vllmPythonPath                    = "/mnt/r/models/.venvs/vllm313/bin/python"
	modelBackendLlamaCPP              = "llama.cpp"
	modelBackendVLLM                  = "vllm"
	modelKindGGUF                     = "gguf"
	modelKindMMProj                   = "mmproj"
	modelKindHFRepo                   = "hf_repo"
	modelSelectorDefaultGPULayers     = "30"
	modelSelectorDefaultPort          = "8080"
	modelSelectorDefaultContextFactor = 10
	modelSelectorDefaultThreads       = 8
)

type modelSelectorField int

const (
	modelFieldPrimary modelSelectorField = iota
	modelFieldMMProj
	modelFieldGPULayers
	modelFieldBatchSize
	modelFieldContext
	modelFieldThreads
	modelFieldPort
	modelFieldParallel
	modelFieldMMap
	modelFieldCPUOnly
	modelFieldCLIMode
	modelFieldDisableReasoning
	modelFieldLaunch
	modelFieldBack
	modelFieldCount
)

type modelCatalogEntry struct {
	DisplayName  string
	RelativePath string
	WindowsPath  string
	WSLPath      string
	Kind         string
	Backend      string
}

type modelSelectorLoadedMsg struct {
	models   []modelCatalogEntry
	mmproj   []modelCatalogEntry
	modelDir string
	err      error
}

type modelSelectorState struct {
	modelDir         string
	models           []modelCatalogEntry
	mmprojModels     []modelCatalogEntry
	selectedModel    int
	selectedMMProj   int
	batchOptions     []int
	batchIndex       int
	contextFactor    int
	threadCount      int
	gpuLayers        string
	port             string
	parallel         bool
	mmap             bool
	cpuOnly          bool
	cliMode          bool
	disableReasoning bool
	cursor           modelSelectorField
	loading          bool
}

type modelLaunchConfig struct {
	model            modelCatalogEntry
	mmproj           *modelCatalogEntry
	gpuLayers        int
	batchSize        int
	contextSize      int
	threads          int
	port             int
	parallel         bool
	mmap             bool
	cpuOnly          bool
	cliMode          bool
	disableReasoning bool
	vllmModule       string
	vllmPythonPath   string
}

func newModelSelectorState() *modelSelectorState {
	return &modelSelectorState{
		modelDir:       modelSelectorModelDir,
		batchOptions:   []int{64, 128, 256, 512, 1024},
		batchIndex:     1,
		contextFactor:  modelSelectorDefaultContextFactor,
		threadCount:    modelSelectorDefaultThreads,
		gpuLayers:      modelSelectorDefaultGPULayers,
		port:           modelSelectorDefaultPort,
		mmap:           true,
		selectedMMProj: 0,
	}
}
func loadModelCatalogCmd(modelDir string) tea.Cmd {
	return func() tea.Msg {
		models, mmproj, err := loadModelCatalog(modelDir)
		return modelSelectorLoadedMsg{
			models:   models,
			mmproj:   mmproj,
			modelDir: modelDir,
			err:      err,
		}
	}
}

func loadModelCatalog(modelDir string) ([]modelCatalogEntry, []modelCatalogEntry, error) {
	var models []modelCatalogEntry
	var mmproj []modelCatalogEntry

	err := filepath.WalkDir(modelDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if strings.EqualFold(d.Name(), ".git") {
				return filepath.SkipDir
			}
			if path != modelDir {
				ok, err := looksLikeHuggingFaceRepo(path)
				if err != nil {
					return err
				}
				if ok {
					models = append(models, newModelCatalogEntry(modelDir, path, modelKindHFRepo, modelBackendVLLM))
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".gguf") {
			return nil
		}
		kind := modelKindGGUF
		if strings.Contains(strings.ToLower(filepath.Base(path)), "mmproj") {
			kind = modelKindMMProj
		}
		entry := newModelCatalogEntry(modelDir, path, kind, modelBackendLlamaCPP)
		if kind == modelKindMMProj {
			mmproj = append(mmproj, entry)
		} else {
			models = append(models, entry)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	sort.Slice(models, func(i, j int) bool { return models[i].RelativePath < models[j].RelativePath })
	sort.Slice(mmproj, func(i, j int) bool { return mmproj[i].RelativePath < mmproj[j].RelativePath })
	return models, mmproj, nil
}

func looksLikeHuggingFaceRepo(dir string) (bool, error) {
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if !(fileExists(filepath.Join(dir, "tokenizer.json")) || fileExists(filepath.Join(dir, "tokenizer_config.json"))) {
		return false, nil
	}
	if fileExists(filepath.Join(dir, "model.safetensors.index.json")) {
		return true, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".safetensors") {
			return true, nil
		}
	}
	return false, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func newModelCatalogEntry(modelDir, fullPath, kind, backend string) modelCatalogEntry {
	relativePath, err := filepath.Rel(modelDir, fullPath)
	if err != nil {
		relativePath = fullPath
	}
	relativePath = filepath.ToSlash(relativePath)
	displayName := relativePath
	switch kind {
	case modelKindGGUF:
		displayName += " [GGUF/llama.cpp]"
	case modelKindHFRepo:
		displayName += " [HF/vLLM]"
	}
	return modelCatalogEntry{
		DisplayName:  displayName,
		RelativePath: relativePath,
		WindowsPath:  fullPath,
		WSLPath:      convertWindowsPathToWSL(fullPath),
		Kind:         kind,
		Backend:      backend,
	}
}

func convertWindowsPathToWSL(path string) string {
	volume := filepath.VolumeName(path)
	rest := filepath.ToSlash(strings.TrimPrefix(path, volume))
	if len(volume) == 2 && volume[1] == ':' {
		return "/mnt/" + strings.ToLower(volume[:1]) + rest
	}
	return filepath.ToSlash(path)
}

func (s *modelSelectorState) applyCatalog(models, mmproj []modelCatalogEntry) {
	currentModel := s.currentModelRelativePath()
	currentMMProj := s.currentMMProjRelativePath()

	s.models = models
	s.mmprojModels = mmproj
	s.selectedModel = indexOfCatalogEntry(models, currentModel)
	if s.selectedModel < 0 {
		s.selectedModel = 0
	}

	s.selectedMMProj = 0
	if currentMMProj != "" {
		if idx := indexOfCatalogEntry(mmproj, currentMMProj); idx >= 0 {
			s.selectedMMProj = idx + 1
		}
	}
	if !s.isLlamaModelSelected() {
		s.selectedMMProj = 0
		s.cliMode = false
		s.cpuOnly = false
		s.parallel = false
		s.mmap = true
		s.disableReasoning = false
	}
}

func indexOfCatalogEntry(values []modelCatalogEntry, target string) int {
	for i, value := range values {
		if value.RelativePath == target {
			return i
		}
	}
	return -1
}

func (s *modelSelectorState) currentModel() *modelCatalogEntry {
	if s == nil || len(s.models) == 0 || s.selectedModel < 0 || s.selectedModel >= len(s.models) {
		return nil
	}
	return &s.models[s.selectedModel]
}

func (s *modelSelectorState) currentMMProj() *modelCatalogEntry {
	if s == nil || s.selectedMMProj <= 0 {
		return nil
	}
	index := s.selectedMMProj - 1
	if index < 0 || index >= len(s.mmprojModels) {
		return nil
	}
	return &s.mmprojModels[index]
}

func (s *modelSelectorState) currentModelDisplay() string {
	if model := s.currentModel(); model != nil {
		return model.DisplayName
	}
	return ""
}

func (s *modelSelectorState) currentMMProjDisplay() string {
	if mmproj := s.currentMMProj(); mmproj != nil {
		return mmproj.RelativePath
	}
	return ""
}

func (s *modelSelectorState) currentModelRelativePath() string {
	if model := s.currentModel(); model != nil {
		return model.RelativePath
	}
	return ""
}

func (s *modelSelectorState) currentMMProjRelativePath() string {
	if mmproj := s.currentMMProj(); mmproj != nil {
		return mmproj.RelativePath
	}
	return ""
}

func (s *modelSelectorState) currentBackend() string {
	if model := s.currentModel(); model != nil {
		return model.Backend
	}
	return ""
}

func (s *modelSelectorState) isLlamaModelSelected() bool {
	return s.currentBackend() == modelBackendLlamaCPP
}

func (s *modelSelectorState) isVLLMModelSelected() bool {
	return s.currentBackend() == modelBackendVLLM
}
func (s *modelSelectorState) moveCursor(delta int) {
	next := int(s.cursor) + delta
	if next < 0 {
		next = 0
	}
	if next >= int(modelFieldCount) {
		next = int(modelFieldCount) - 1
	}
	s.cursor = modelSelectorField(next)
}

func (s *modelSelectorState) adjustFocused(delta int) {
	supportsLlama := s.isLlamaModelSelected()
	supportsVLLM := s.isVLLMModelSelected()

	switch s.cursor {
	case modelFieldPrimary:
		if len(s.models) == 0 {
			return
		}
		s.selectedModel = cycleIndex(s.selectedModel, delta, len(s.models))
		if !s.isLlamaModelSelected() {
			s.selectedMMProj = 0
			s.cliMode = false
			s.cpuOnly = false
			s.parallel = false
			s.mmap = true
			s.disableReasoning = false
		}
	case modelFieldMMProj:
		if !supportsLlama {
			return
		}
		total := len(s.mmprojModels) + 1
		s.selectedMMProj = cycleIndex(s.selectedMMProj, delta, total)
	case modelFieldGPULayers:
		if !supportsLlama {
			return
		}
		value := s.parseIntValue(s.gpuLayers, 0)
		value = clamp(value+delta, -1, 200)
		s.gpuLayers = strconv.Itoa(value)
	case modelFieldBatchSize:
		if supportsVLLM {
			return
		}
		s.batchIndex = cycleIndex(s.batchIndex, delta, len(s.batchOptions))
	case modelFieldContext:
		s.contextFactor = clamp(s.contextFactor+delta, 4, 16)
	case modelFieldThreads:
		if supportsVLLM {
			return
		}
		s.threadCount = clamp(s.threadCount+delta, 4, 22)
	case modelFieldPort:
		if s.cliMode {
			return
		}
		value := s.parseIntValue(s.port, 8080)
		value = clamp(value+delta, 1, 65535)
		s.port = strconv.Itoa(value)
	case modelFieldParallel:
		if s.cliMode || !supportsLlama {
			return
		}
		s.parallel = !s.parallel
	case modelFieldMMap:
		if !supportsLlama {
			return
		}
		s.mmap = !s.mmap
	case modelFieldCPUOnly:
		if !supportsLlama {
			return
		}
		s.cpuOnly = !s.cpuOnly
	case modelFieldCLIMode:
		if !supportsLlama {
			return
		}
		s.cliMode = !s.cliMode
	case modelFieldDisableReasoning:
		if s.cliMode || !supportsLlama {
			return
		}
		s.disableReasoning = !s.disableReasoning
	}
}

func (s *modelSelectorState) handleTextInput(key string) bool {
	var target *string
	switch s.cursor {
	case modelFieldGPULayers:
		if !s.isLlamaModelSelected() {
			return false
		}
		target = &s.gpuLayers
	case modelFieldPort:
		if s.cliMode {
			return false
		}
		target = &s.port
	default:
		return false
	}

	switch key {
	case "backspace", "ctrl+h":
		if len(*target) == 0 {
			return false
		}
		*target = (*target)[:len(*target)-1]
		return true
	}

	if key == "-" && s.cursor == modelFieldGPULayers {
		if *target == "" {
			*target = "-"
			return true
		}
		if *target == "-" {
			return false
		}
		*target = "-" + strings.TrimPrefix(*target, "-")
		return true
	}

	if len(key) != 1 || key[0] < '0' || key[0] > '9' {
		return false
	}

	maxLen := 5
	if s.cursor == modelFieldGPULayers {
		maxLen = 4
	}
	if len(*target) >= maxLen {
		return false
	}

	if *target == "0" {
		*target = key
		return true
	}

	*target += key
	return true
}

func (s *modelSelectorState) parseIntValue(value string, fallback int) int {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "-" {
		return fallback
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil {
		return fallback
	}
	return parsed
}

func (s *modelSelectorState) buildLaunchConfig() (modelLaunchConfig, error) {
	selectedModel := s.currentModel()
	if selectedModel == nil {
		return modelLaunchConfig{}, fmt.Errorf("select a model before launching")
	}

	gpuLayers, err := parseNumericField(s.gpuLayers, "GPU layers", -1, 200)
	if err != nil {
		return modelLaunchConfig{}, err
	}

	port := 0
	if !s.cliMode {
		port, err = parseNumericField(s.port, "port", 1, 65535)
		if err != nil {
			return modelLaunchConfig{}, err
		}
	}

	supportsLlama := selectedModel.Backend == modelBackendLlamaCPP
	if !supportsLlama {
		if s.cliMode {
			return modelLaunchConfig{}, fmt.Errorf("CLI mode is only available for GGUF/llama.cpp models")
		}
		if s.cpuOnly {
			return modelLaunchConfig{}, fmt.Errorf("CPU-only mode is only available for GGUF/llama.cpp models")
		}
	}

	var mmproj *modelCatalogEntry
	if supportsLlama {
		if selected := s.currentMMProj(); selected != nil {
			copy := *selected
			mmproj = &copy
		}
	}

	return modelLaunchConfig{
		model:            *selectedModel,
		mmproj:           mmproj,
		gpuLayers:        gpuLayers,
		batchSize:        s.batchOptions[s.batchIndex],
		contextSize:      s.contextFactor * 1024,
		threads:          s.threadCount,
		port:             port,
		parallel:         supportsLlama && s.parallel && !s.cliMode,
		mmap:             supportsLlama && s.mmap,
		cpuOnly:          supportsLlama && s.cpuOnly,
		cliMode:          supportsLlama && s.cliMode,
		disableReasoning: supportsLlama && s.disableReasoning && !s.cliMode,
		vllmModule:       vllmPythonModule,
		vllmPythonPath:   vllmPythonPath,
	}, nil
}
func parseNumericField(value, name string, minValue, maxValue int) (int, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, fmt.Errorf("%s cannot be empty", name)
	}

	parsed, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", name)
	}

	if parsed < minValue || parsed > maxValue {
		return 0, fmt.Errorf("%s must be between %d and %d", name, minValue, maxValue)
	}

	return parsed, nil
}

func cycleIndex(current, delta, length int) int {
	if length <= 0 {
		return 0
	}

	next := current + delta
	for next < 0 {
		next += length
	}
	return next % length
}

func launchModelSelectorCmd(config modelLaunchConfig) tea.Cmd {
	return func() tea.Msg {
		script := buildModelLaunchScript(config)
		encoded := encodePowerShellCommand(script)
		psCommand := fmt.Sprintf(
			"Start-Process powershell.exe -ArgumentList '-NoExit','-NoProfile','-ExecutionPolicy','Bypass','-EncodedCommand','%s'",
			encoded,
		)

		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psCommand)
		if err := cmd.Start(); err != nil {
			return launchResultMsg{err: fmt.Errorf("launch failed for %s: %w", config.model.RelativePath, err)}
		}

		return launchResultMsg{label: config.model.RelativePath, launch: true}
	}
}

func buildModelLaunchScript(config modelLaunchConfig) string {
	if config.model.Backend == modelBackendVLLM {
		args := []string{config.vllmPythonPath, "-m", config.vllmModule, "--model", config.model.WSLPath,
			"--host", "0.0.0.0", "--port", strconv.Itoa(config.port),
			"--max-model-len", strconv.Itoa(config.contextSize), "--trust-remote-code"}
		for i, arg := range args {
			args[i] = bashSingleQuoted(arg)
		}
		return fmt.Sprintf("$ErrorActionPreference = 'Stop'\nwsl.exe bash -lc %s\nexit $LASTEXITCODE\n",
			powershellSingleQuoted("exec "+strings.Join(args, " ")))
	}

	binary := "llama-server.exe"
	if config.cliMode {
		binary = "llama-cli.exe"
	}

	gpuLayers := strconv.Itoa(config.gpuLayers)
	if config.gpuLayers == -1 {
		gpuLayers = "auto"
	}
	if config.cpuOnly {
		gpuLayers = "0"
	}
	loadMode := "none"
	if config.mmap {
		loadMode = "mmap"
	}
	args := []string{"-m", config.model.WindowsPath, "-ngl", gpuLayers,
		"-b", strconv.Itoa(config.batchSize), "-c", strconv.Itoa(config.contextSize),
		"-t", strconv.Itoa(config.threads), "--load-mode", loadMode}
	if config.cpuOnly {
		args = append(args, "--device", "none")
	}
	if config.mmproj != nil {
		args = append(args, "--mmproj", config.mmproj.WindowsPath)
		if config.cpuOnly {
			args = append(args, "--no-mmproj-offload")
		}
	}
	if !config.cliMode {
		args = append(args, "--host", "127.0.0.1", "--port", strconv.Itoa(config.port))
		if config.parallel {
			args = append(args, "--parallel", "1")
		}
		if config.disableReasoning {
			args = append(args, "--reasoning-budget", "0", "--reasoning-format", "none")
		}
	}

	for i, arg := range args {
		args[i] = powershellSingleQuoted(arg)
	}
	return fmt.Sprintf("$ErrorActionPreference = 'Stop'\nSet-Location -LiteralPath %s\n$launchArgs = @(%s)\n& %s @launchArgs\nif ($LASTEXITCODE -ne 0) { Write-Host \"llama.cpp exited with code $LASTEXITCODE\" }\n",
		powershellSingleQuoted(llamaInstallDir), strings.Join(args, ", "), powershellSingleQuoted(".\\"+binary))
}
func encodePowerShellCommand(command string) string {
	encoded := utf16.Encode([]rune(command))
	bytes := make([]byte, len(encoded)*2)
	for i, r := range encoded {
		bytes[i*2] = byte(r)
		bytes[i*2+1] = byte(r >> 8)
	}
	return base64.StdEncoding.EncodeToString(bytes)
}

func powershellSingleQuoted(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func bashSingleQuoted(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

func renderModelSelectorView(
	m model,
	titleStyle, cardStyle, chipStyle, labelStyle, valueStyle,
	listItemStyle, selectedItemStyle, actionNameStyle, statusStyle lipgloss.Style,
) string {
	theme := currentTheme()
	if m.modelSelector == nil {
		m.modelSelector = newModelSelectorState()
	}

	selector := m.modelSelector
	stageWidth := clamp(m.width-8, 58, 108)

	bodyCardStyle := lipgloss.NewStyle().
		Background(theme.panel).
		Foreground(theme.foreground).
		Width(stageWidth).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.blue)

	disabledValueStyle := valueStyle.Foreground(theme.panelAlt)
	disabledNameStyle := actionNameStyle.Foreground(theme.cyan)
	selectedItemStyle = lipgloss.NewStyle().
		Foreground(theme.background).
		Background(theme.blue).
		Padding(0, 1).
		Bold(true)

	rows := []string{
		renderModelSelectorRow(selector.cursor == modelFieldPrimary, "MODEL", fallbackSelectorValue(selector.currentModelDisplay(), "no supported models found"), "GGUF files and Hugging Face repo folders are both supported.", false, chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldMMProj, "MMPROJ", fallbackSelectorValue(selector.currentMMProjDisplay(), "(none)"), "Optional multimodal projector GGUF for llama.cpp models.", !selector.isLlamaModelSelected(), chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldGPULayers, "GPU", selector.gpuLayers, "Layers to offload to GPU for llama.cpp.", !selector.isLlamaModelSelected(), chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldBatchSize, "BATCH", fmt.Sprintf("%d", selector.batchOptions[selector.batchIndex]), "Prompt batch size for llama.cpp.", selector.isVLLMModelSelected(), chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldContext, "CTX", fmt.Sprintf("%d", selector.contextFactor*1024), "Context window / max model length.", false, chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldThreads, "CPU", fmt.Sprintf("%d", selector.threadCount), "CPU threads used by llama.cpp.", selector.isVLLMModelSelected(), chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldPort, "PORT", selector.port, "HTTP port for the runtime server.", selector.cliMode, chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldParallel, "PAR", onOffLabel(selector.parallel), "Enable --parallel 1 for llama.cpp server.", selector.cliMode || !selector.isLlamaModelSelected(), chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldMMap, "MMAP", onOffLabel(selector.mmap), "Toggle memory-mapped model loading for llama.cpp.", !selector.isLlamaModelSelected(), chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldCPUOnly, "CPU ONLY", onOffLabel(selector.cpuOnly), "Disable GPU acceleration for llama.cpp.", !selector.isLlamaModelSelected(), chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldCLIMode, "CLI", onOffLabel(selector.cliMode), "Launch llama-cli instead of llama-server.", !selector.isLlamaModelSelected(), chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldDisableReasoning, "DISABLE REASONING", onOffLabel(selector.disableReasoning), "Append reasoning-disable flags for llama.cpp.", selector.cliMode || !selector.isLlamaModelSelected(), chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldLaunch, "ENTER", "Launch", "Start the selected model in a new PowerShell window.", false, chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
		renderModelSelectorRow(selector.cursor == modelFieldBack, "ESC", "Back", "Return to the launcher list.", false, chipStyle, actionNameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle),
	}

	summaryBar := renderModelSelectorSettingsSummaryBar(*selector, stageWidth-4)

	directoryStatus := selector.modelDir
	if selector.loading {
		directoryStatus += "  (loading)"
	}

	body := lipgloss.JoinVertical(
		lipgloss.Left,
		labelStyle.Render("Directory"),
		valueStyle.Render(directoryStatus),
		"",
		labelStyle.Render("Settings"),
		strings.Join(rows, "\n"),
		"",
		summaryBar,
		"",
		labelStyle.Render("Controls"),
		strings.Join([]string{
			lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Up/Down"), "  ", labelStyle.Render("Move"), "  ", valueStyle.Render("Change the focused field")),
			lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Left/Right"), "  ", labelStyle.Render("Adjust"), "  ", valueStyle.Render("Cycle models, toggles, and numeric values")),
			lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("0-9"), "  ", labelStyle.Render("Type"), "  ", valueStyle.Render("Edit GPU layers or port when one is focused")),
			lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Enter"), "  ", labelStyle.Render("Activate"), "  ", valueStyle.Render("Toggle the focused field or launch")),
			lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("R"), "  ", labelStyle.Render("Refresh"), "  ", valueStyle.Render("Reload GGUF files from the model directory")),
			lipgloss.JoinHorizontal(lipgloss.Top, chipStyle.Render("Esc"), "  ", labelStyle.Render("Back"), "  ", valueStyle.Render("Return to the launcher list")),
		}, "\n"),
	)

	content := lipgloss.JoinVertical(
		lipgloss.Center,
		titleStyle.Render("MODEL SELECTOR"),
		"",
		renderCommandLine(m, theme, theme.green, stageWidth),
		"",
		bodyCardStyle.Render(body),
	)
	content = renderGradientSurface(theme, theme.green, content)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func renderModelSelectorRow(
	selected bool,
	keyLabel, name, description string,
	disabled bool,
	chipStyle, nameStyle, valueStyle, disabledNameStyle, disabledValueStyle, listItemStyle, selectedItemStyle lipgloss.Style,
) string {
	chip := chipStyle.Render(keyLabel)
	currentNameStyle := nameStyle
	currentValueStyle := valueStyle
	if disabled {
		currentNameStyle = disabledNameStyle
		currentValueStyle = disabledValueStyle
	}

	row := lipgloss.JoinHorizontal(
		lipgloss.Top,
		chip,
		"  ",
		currentNameStyle.Render(name),
		"  ",
		currentValueStyle.Render(description),
	)

	if selected {
		return selectedItemStyle.Render("> " + row)
	}
	return listItemStyle.Render("  " + row)
}

func fallbackSelectorValue(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func onOffLabel(value bool) string {
	if value {
		return "on"
	}
	return "off"
}

func renderModelSelectorSettingsSummaryBar(selector modelSelectorState, width int) string {
	theme := currentTheme()
	barStyle := lipgloss.NewStyle().
		Background(theme.blue).
		Foreground(theme.background).
		Width(width).
		Padding(1, 2).
		Bold(true)

	itemStyle := lipgloss.NewStyle().
		Background(theme.blue).
		Foreground(theme.background).
		Bold(true)

	rowStyle := lipgloss.NewStyle().
		Background(theme.blue).
		Foreground(theme.background).
		Width(max(0, width-4)).
		Align(lipgloss.Center)

	rowOne := renderSummaryParts([]string{fallbackSelectorValue(selector.currentModelDisplay(), "none")}, itemStyle)
	rowTwo := renderSummaryParts([]string{fmt.Sprintf("BACKEND %s", selectorSummaryBackend(selector)), fmt.Sprintf("CTX %d", selector.contextFactor*1024), fmt.Sprintf("PORT %s", selectorSummaryPort(selector))}, itemStyle)
	rowThreeParts := []string{selectorSummaryComputeMode(selector), fmt.Sprintf("CLI %s", selectorSummaryCLI(selector)), fmt.Sprintf("REASON %s", selectorSummaryReasoning(selector))}
	if selector.isLlamaModelSelected() {
		rowThreeParts = append(rowThreeParts, fmt.Sprintf("BATCH %d", selector.batchOptions[selector.batchIndex]), fmt.Sprintf("CPU %d", selector.threadCount), fmt.Sprintf("PAR %s", selectorSummaryParallel(selector)), fmt.Sprintf("MMAP %s", selectorSummaryMMap(selector)))
	}
	if selector.currentMMProj() != nil {
		rowThreeParts = append(rowThreeParts, "MMPROJ selected")
	}
	rowThree := renderSummaryParts(rowThreeParts, itemStyle)
	rows := []string{rowStyle.Render(rowOne), rowStyle.Render(rowTwo), rowStyle.Render(rowThree)}
	return barStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
}

func renderSummaryParts(parts []string, itemStyle lipgloss.Style) string {
	if len(parts) == 0 {
		return ""
	}
	rendered := make([]string, 0, len(parts))
	for _, part := range parts {
		rendered = append(rendered, itemStyle.Render(part))
	}
	separator := itemStyle.Render(" | ")
	return strings.Join(rendered, separator)
}

func selectorSummaryCLI(selector modelSelectorState) string {
	if !selector.isLlamaModelSelected() {
		return "n/a"
	}
	return onOffLabel(selector.cliMode)
}

func selectorSummaryBackend(selector modelSelectorState) string {
	if selector.isVLLMModelSelected() {
		return "vLLM"
	}
	if selector.isLlamaModelSelected() {
		if selector.cliMode {
			return "llama-cli"
		}
		return "llama-server"
	}
	return "none"
}

func selectorSummaryPort(selector modelSelectorState) string {
	if selector.cliMode {
		return "cli"
	}
	return selector.port
}

func selectorSummaryParallel(selector modelSelectorState) string {
	if selector.cliMode || !selector.isLlamaModelSelected() {
		return "n/a"
	}
	return onOffLabel(selector.parallel)
}

func selectorSummaryMMap(selector modelSelectorState) string {
	if !selector.isLlamaModelSelected() {
		return "n/a"
	}
	return onOffLabel(selector.mmap)
}

func selectorSummaryReasoning(selector modelSelectorState) string {
	if selector.cliMode || !selector.isLlamaModelSelected() {
		return "n/a"
	}
	if selector.disableReasoning {
		return "off"
	}
	return "on"
}

func selectorSummaryComputeMode(selector modelSelectorState) string {
	if selector.isVLLMModelSelected() {
		return "CUDA REQUIRED"
	}
	if selector.cpuOnly {
		return "CPU ONLY"
	}
	return "CUDA"
}
