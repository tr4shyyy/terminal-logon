package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadModelCatalogFindsRecursiveGGUFAndHFRepo(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"nested/zephyr.gguf",
		"nested/vision-mmproj.gguf",
		"README.txt",
		"mixtral.gguf",
		"hf-repo/config.json",
		"hf-repo/tokenizer.json",
		"hf-repo/model-00001-of-00001.safetensors",
	}

	for _, name := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q) failed: %v", name, err)
		}
		if err := os.WriteFile(path, []byte("test"), 0o644); err != nil {
			t.Fatalf("WriteFile(%q) failed: %v", name, err)
		}
	}

	models, mmproj, err := loadModelCatalog(dir)
	if err != nil {
		t.Fatalf("loadModelCatalog() error = %v", err)
	}

	var modelLabels []string
	for _, model := range models {
		modelLabels = append(modelLabels, model.DisplayName)
	}
	if got := strings.Join(modelLabels, ","); !strings.Contains(got, "mixtral.gguf [GGUF/llama.cpp]") || !strings.Contains(got, "nested/zephyr.gguf [GGUF/llama.cpp]") || !strings.Contains(got, "hf-repo [HF/vLLM]") {
		t.Fatalf("models = %v, want recursive GGUF and HF repo entries", modelLabels)
	}

	if len(mmproj) != 1 || mmproj[0].RelativePath != "nested/vision-mmproj.gguf" {
		t.Fatalf("mmproj = %v, want nested mmproj GGUF entry", mmproj)
	}
}

func TestBuildLaunchConfigDisablesServerOnlyOptionsInCLIMode(t *testing.T) {
	selector := newModelSelectorState()
	selector.models = []modelCatalogEntry{{DisplayName: "mistral.gguf [GGUF/llama.cpp]", RelativePath: "mistral.gguf", WSLPath: "/mnt/r/models/mistral.gguf", Backend: modelBackendLlamaCPP, Kind: modelKindGGUF}}
	selector.parallel = true
	selector.mmap = false
	selector.cliMode = true
	selector.disableReasoning = true

	config, err := selector.buildLaunchConfig()
	if err != nil {
		t.Fatalf("buildLaunchConfig() error = %v", err)
	}

	if config.parallel {
		t.Fatalf("parallel = true, want false in CLI mode")
	}
	if config.mmap {
		t.Fatalf("mmap = true, want false when disabled in selector")
	}
	if config.port != 0 {
		t.Fatalf("port = %d, want 0 in CLI mode", config.port)
	}
	if config.disableReasoning {
		t.Fatalf("disableReasoning = true, want false in CLI mode")
	}
}

func TestBuildLaunchConfigAcceptsAutoGPULayers(t *testing.T) {
	selector := newModelSelectorState()
	selector.models = []modelCatalogEntry{{DisplayName: "mistral.gguf [GGUF/llama.cpp]", RelativePath: "mistral.gguf", WSLPath: "/mnt/r/models/mistral.gguf", Backend: modelBackendLlamaCPP, Kind: modelKindGGUF}}
	selector.gpuLayers = "-1"

	config, err := selector.buildLaunchConfig()
	if err != nil {
		t.Fatalf("buildLaunchConfig() error = %v", err)
	}
	if config.gpuLayers != -1 {
		t.Fatalf("gpuLayers = %d, want -1", config.gpuLayers)
	}
}

func TestBuildModelLaunchScriptStartsNativeLlamaServer(t *testing.T) {
	config := modelLaunchConfig{
		model:            modelCatalogEntry{WindowsPath: `R:\models\user's model.gguf`, Backend: modelBackendLlamaCPP},
		mmproj:           &modelCatalogEntry{WindowsPath: `R:\models\vision projector.gguf`},
		gpuLayers:        -1,
		batchSize:        256,
		contextSize:      12288,
		threads:          12,
		port:             8080,
		parallel:         true,
		disableReasoning: true,
	}
	script := buildModelLaunchScript(config)
	for _, want := range []string{
		`Set-Location -LiteralPath 'R:\llama.cpp-b12977'`, `& '.\llama-server.exe' @launchArgs`,
		`'-m', 'R:\models\user''s model.gguf'`, `'--mmproj', 'R:\models\vision projector.gguf'`,
		"'--host', '127.0.0.1', '--port', '8080'", "'--parallel', '1'", "'--load-mode', 'none'",
		"'-ngl', 'auto'", "'-b', '256'", "'-c', '12288'", "'-t', '12'",
		"'--reasoning-budget', '0'", "'--reasoning-format', 'none'",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing %q:\n%s", want, script)
		}
	}
	for _, unwanted := range []string{"caddy", "open-webui", "wsl.exe", "netsh", "stop-process"} {
		if strings.Contains(strings.ToLower(script), unwanted) {
			t.Errorf("unexpected launcher dependency %q", unwanted)
		}
	}
}

func TestBuildModelLaunchScriptStartsCPUOnlyCLI(t *testing.T) {
	script := buildModelLaunchScript(modelLaunchConfig{
		model:     modelCatalogEntry{WindowsPath: `R:\models\model.gguf`, Backend: modelBackendLlamaCPP},
		mmproj:    &modelCatalogEntry{WindowsPath: `R:\models\projector.gguf`},
		gpuLayers: 12, batchSize: 128, contextSize: 4096, threads: 8, mmap: true,
		cpuOnly: true, cliMode: true,
	})
	for _, want := range []string{`& '.\llama-cli.exe' @launchArgs`, "'-ngl', '0'", "'--load-mode', 'mmap'", "'--device', 'none'", "'--no-mmproj-offload'"} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing %q", want)
		}
	}
	for _, unwanted := range []string{"--port", "--host", "--parallel", "llama-server.exe"} {
		if strings.Contains(script, unwanted) {
			t.Errorf("unexpected server option %q", unwanted)
		}
	}
}

func TestBuildModelLaunchScriptIncludesVLLMLaunch(t *testing.T) {
	script := buildModelLaunchScript(modelLaunchConfig{
		model:       modelCatalogEntry{WSLPath: "/mnt/r/models/hf repo", Backend: modelBackendVLLM},
		contextSize: 8192, port: 8080, vllmModule: vllmPythonModule, vllmPythonPath: vllmPythonPath,
	})
	for _, want := range []string{"wsl.exe bash -lc", vllmPythonPath, vllmPythonModule, "/mnt/r/models/hf repo", "--max-model-len'' ''8192", "--trust-remote-code"} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing %q:\n%s", want, script)
		}
	}
}
func TestActivateLauncherSelectionRoutesModelSelector(t *testing.T) {
	m := initialModel()
	cmd := m.activateLauncherSelection(m.launchers[indexOfLauncher(m.launchers, "4")])
	if cmd == nil {
		t.Fatalf("activateLauncherSelection() returned nil for model selector")
	}
	if m.screen != screenModelSelector {
		t.Fatalf("screen = %v, want %v", m.screen, screenModelSelector)
	}
	if m.modelSelector == nil {
		t.Fatalf("modelSelector = nil, want initialized state")
	}
}
