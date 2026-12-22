package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadWeatherAPIKeyFromEnvironment(t *testing.T) {
	t.Setenv("OPENWEATHER_API_KEY", "env-secret")

	key, err := loadWeatherAPIKey()
	if err != nil {
		t.Fatalf("loadWeatherAPIKey returned error: %v", err)
	}

	if key != "env-secret" {
		t.Fatalf("expected environment key, got %q", key)
	}
}

func TestLoadWeatherAPIKeyFromDotEnv(t *testing.T) {
	t.Setenv("OPENWEATHER_API_KEY", "")

	tempDir := t.TempDir()
	previousDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd failed: %v", err)
	}

	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("Chdir failed: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(previousDir)
	})

	envPath := filepath.Join(tempDir, weatherEnvFile)
	if err := os.WriteFile(envPath, []byte("OPENWEATHER_API_KEY=dotenv-secret\n"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	key, err := loadWeatherAPIKey()
	if err != nil {
		t.Fatalf("loadWeatherAPIKey returned error: %v", err)
	}

	if key != "dotenv-secret" {
		t.Fatalf("expected dotenv key, got %q", key)
	}
}

func TestLoadWeatherAPIKeyFromTermLogonHome(t *testing.T) {
	t.Setenv("OPENWEATHER_API_KEY", "")

	tempDir := t.TempDir()
	t.Setenv("TERM_LOGON_HOME", tempDir)

	envPath := filepath.Join(tempDir, weatherEnvFile)
	if err := os.WriteFile(envPath, []byte("OPENWEATHER_API_KEY=home-secret\n"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	key, err := loadWeatherAPIKey()
	if err != nil {
		t.Fatalf("loadWeatherAPIKey returned error: %v", err)
	}

	if key != "home-secret" {
		t.Fatalf("expected TERM_LOGON_HOME key, got %q", key)
	}
}

func TestLoadWeatherAPIKeyMissing(t *testing.T) {
	t.Setenv("OPENWEATHER_API_KEY", "")

	tempDir := t.TempDir()
	previousDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd failed: %v", err)
	}

	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("Chdir failed: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(previousDir)
	})

	_, err = loadWeatherAPIKey()
	if err == nil {
		t.Fatal("expected missing key error")
	}

	if !strings.Contains(err.Error(), "OPENWEATHER_API_KEY not set") {
		t.Fatalf("expected missing key error message, got %v", err)
	}
}
