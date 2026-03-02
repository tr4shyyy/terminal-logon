# Repository Guidelines

## Project Structure & Module Organization
This repository is a small Go application that renders a terminal splash screen for PowerShell startup and now includes a local typing test mode. Keep the main TUI flow and screen routing in `main.go`, weather fetching or formatting logic in `weather.go`, typing-session and typing-layout logic in `typing.go`, and typing-profile persistence in `typing_profile.go`. PowerShell integration lives in `powershell/Start-TermLogon.ps1`. Built binaries belong in `bin/` and should not be edited by hand. Runtime typing history is stored in the root-level `typing-profile.json` file and should be treated as local data, not source. Root-level docs such as `README.md` should stay aligned with any behavior or command changes.

## Build, Test, and Development Commands
Run all commands from the repository root.

- `go run .` starts the splash app without producing a binary.
- `go build -o .\bin\term-logon.exe .` builds the executable used by the PowerShell launcher.
- `$env:GOCACHE="$PWD\\.gocache"; go test ./...` runs all Go tests using a repo-local Go build cache when the default user cache is unavailable or locked.
- `$env:GOCACHE="$PWD\\.gocache"; go build -o .\bin\term-logon.exe .` builds with the same repo-local cache fallback.
- `go fmt ./...` applies standard Go formatting across the module.
- `go mod tidy` cleans up module requirements after dependency changes.

## Coding Style & Naming Conventions
Use standard Go formatting and keep files `gofmt`-clean. Follow Go naming rules: exported identifiers use PascalCase, internal helpers use camelCase, and package-level constants use clear uppercase-like mixed case names such as `weatherLocation`. Prefer small functions, explicit error messages, and simple structs over deep abstraction. In PowerShell, use four-space indentation and clear verb-noun variable names such as `$binaryPath`.

## Testing Guidelines
Place tests next to the code they cover in `*_test.go` files. Existing coverage lives in `main_test.go`, `typing_test.go`, and `typing_profile_test.go`. Prefer table-driven tests for helpers like temperature conversion, time formatting, word generation, session scoring, and persistence aggregation. Mock network calls instead of depending on live OpenWeather responses. Run `go test ./...` before submitting changes.

## Commit & Pull Request Guidelines
Git history is not available in this workspace, so no repository-specific commit convention can be inferred. Use short, imperative commit subjects such as `Add weather refresh error handling`. Keep commits focused. Pull requests should describe the behavior change, list local verification steps, and include screenshots or terminal captures for TUI layout changes. Link related issues when applicable.

## Security & Configuration Tips
Do not commit API keys or machine-specific secrets. Prefer `OPENWEATHER_API_KEY` over local key files during development. Treat absolute paths in launcher entries as local configuration and document any new external dependency in `README.md`. The typing mode reads from the checked-in word list at `assets/typing/english_1k.json`; keep that dependency local and avoid adding network fetches for word lists.
