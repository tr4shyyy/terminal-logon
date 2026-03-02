param()

$workspaceRoot = Split-Path -Parent $PSScriptRoot
$binaryPath = Join-Path $workspaceRoot "bin\term-logon.exe"
$goExe = Get-Command go -ErrorAction SilentlyContinue

if ($env:TERM_LOGON_DISABLE -eq "1") {
    return
}

if ($env:CODEX_THREAD_ID -or $env:CODEX_MANAGED_BY_NPM) {
    return
}

if (-not [Environment]::UserInteractive) {
    return
}

if ($Host.Name -notin @("ConsoleHost", "Visual Studio Code Host")) {
    return
}

if ($null -eq $Host.UI -or $null -eq $Host.UI.RawUI) {
    return
}

if (Test-Path $binaryPath) {
    $env:TERM_LOGON_HOME = $workspaceRoot
    & $binaryPath
    return
}

if ($null -ne $goExe) {
    Push-Location $workspaceRoot
    try {
        $env:TERM_LOGON_HOME = $workspaceRoot
        & $goExe.Source run .
    } finally {
        Pop-Location
    }
}
