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

$catalog = Get-Command Get-FzfLaunchEntries -CommandType Function -ErrorAction SilentlyContinue
$launch = Get-Command Invoke-FzfLaunchTarget -CommandType Function -ErrorAction SilentlyContinue
$variables = @('TERM_LOGON_FA_CATALOG', 'TERM_LOGON_FA_LAUNCH', 'TERM_LOGON_FA_POWERSHELL')
$previous = @{}
foreach ($name in $variables) {
    $previous[$name] = [Environment]::GetEnvironmentVariable($name)
    [Environment]::SetEnvironmentVariable($name, $null)
}

try {
    if ((Get-Alias fa -ErrorAction SilentlyContinue) -and $catalog -and $launch) {
        $env:TERM_LOGON_FA_CATALOG = $catalog.Definition
        $env:TERM_LOGON_FA_LAUNCH = $launch.Definition
        $env:TERM_LOGON_FA_POWERSHELL = (Get-Process -Id $PID).Path
    }
    if (Test-Path $binaryPath) {
        $env:TERM_LOGON_HOME = $workspaceRoot
        & $binaryPath
    } elseif ($null -ne $goExe) {
        Push-Location $workspaceRoot
        try {
            $env:TERM_LOGON_HOME = $workspaceRoot
            & $goExe.Source run .
        } finally {
            Pop-Location
        }
    }
} finally {
    foreach ($name in $variables) {
        [Environment]::SetEnvironmentVariable($name, $previous[$name])
    }
}
