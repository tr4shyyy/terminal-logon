# Terminal Logon

A small Go + Charmbracelet splash page for PowerShell startup.

## What it does

When your terminal opens, PowerShell can launch this TUI before dropping you into the shell. The app shows:

- hostname
- current working directory
- local time
- a few key hints

Press `Enter` to close the splash and continue into your current shell. Press `S` to open a list of alternate shells detected on the machine.

## Files

- `main.go`: Bubble Tea app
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
& "C:\Users\nolyn\term_logon\powershell\Start-TermLogon.ps1"
```

## Notes

- Store your weather secret in a local `.env` file as `OPENWEATHER_API_KEY=...` or set the `OPENWEATHER_API_KEY` environment variable. `.env` is ignored by git; use `.env.example` as the template.
- Set `TERM_LOGON_DISABLE=1` to skip the splash for a session.
- The PowerShell launcher skips Codex-managed terminals automatically to avoid TTY/input corruption.
- Typing history is persisted to `typing-profile.json` in the term-logon workspace root.
- Typing prompts are generated from the local word list at `assets/typing/english_1k.json`.
- The launcher falls back to `go run .` if the binary is missing, but building once is faster.
