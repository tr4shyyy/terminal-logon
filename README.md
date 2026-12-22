# Terminal Logon

A small Go + Charmbracelet splash page for PowerShell startup.

## What it does

When your terminal opens, PowerShell can launch this TUI before dropping you into the shell. The app shows:

- hostname
- current working directory
- local time
- a few key hints
- pop-ups for apps, configured programs, and shells, plus dedicated views for weather, typing tests, and the built-in llama model selector

Select Launcher, Programs, or Shells from the main menu to open a pop-up. Use the arrow keys or `J`/`K` to move, `Enter` to select, and `Esc` to close it. Select Continue to drop into your current shell.

When the PowerShell profile defines `fa` and its catalog and launch helpers before calling the launcher script, Programs shows the same app catalog in a pop-up over the dashboard. Type to filter, use the arrow keys to move, press `Enter` to launch, or press `Esc` to return to the dashboard. When the helpers are unavailable, Programs uses `programs.json`.

## Files

- `main.go`: Bubble Tea app and screen routing
- `programs.go`: configurable program list loading and launch handling
- `programs.json`: repo-local programs config
- `model_selector.go`: built-in llama model selector and launch script builder
- `typing.go`: typing test UI and session logic
- `typing_profile.go`: typing history persistence
- `weather.go`: weather fetch and formatting
- `powershell/Start-TermLogon.ps1`: launcher script for your PowerShell profile

## Setup

1. Install Go.
2. From this folder, fetch dependencies:

```powershell
go mod tidy
```

3. Build the binary:

```powershell
go build -o .\bin\term-logon.exe .
```

4. Create your PowerShell profile file if it does not exist:

```powershell
New-Item -ItemType File -Force -Path $PROFILE
```

5. Add this line to your profile:

```powershell
& "C:\Users\tr4shy\term_logon\powershell\Start-TermLogon.ps1"
```

## Notes

- Store your weather secret in a local `.env` file as `OPENWEATHER_API_KEY=...` or set the `OPENWEATHER_API_KEY` environment variable. `.env` is ignored by git; use `.env.example` as the template.
- Set `TERM_LOGON_DISABLE=1` to skip the splash for a session.
- The PowerShell launcher skips Codex-managed terminals automatically to avoid TTY/input corruption.
- Typing history is persisted to `typing-profile.json` in the term-logon workspace root.
- Add `.exe` launch targets to `programs.json` to populate the Programs screen. Each entry supports `name`, `description`, `path`, optional `args`, and optional `runAsAdmin`.
- Example:

```json
{
  "programs": [
    {
      "name": "Notepad",
      "description": "Quick notes",
      "path": "C:\\Windows\\System32\\notepad.exe",
      "args": ["todo.txt"],
      "runAsAdmin": false
    }
  ]
}
```

- Typing prompts are generated from the local word list at `assets/typing/english_1k.json`.
- The **LLAMACPP SERVER** selector reads models from `R:\models` and runs the Windows `llama-server.exe` or `llama-cli.exe` directly from `R:\llama.cpp-b12977`. The server listens on `127.0.0.1:8080` by default. Hugging Face models still use vLLM through WSL.
- The launcher falls back to `go run .` if the binary is missing, but building once is faster.
