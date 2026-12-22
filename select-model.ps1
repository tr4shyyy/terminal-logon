Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$useInfragistics = $false
try {
  Add-Type -AssemblyName Infragistics4.Win.v25.2 -ErrorAction Stop
  Add-Type -AssemblyName Infragistics4.Win.Misc.v25.2 -ErrorAction Stop
  $useInfragistics = $true
} catch {
  $useInfragistics = $false
}

$modelDir = "R:\models"
$llamaInstallDir = "R:\llama.cpp-b12977"
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$logoCandidates = @(
  (Join-Path $scriptDir "launcher-logo.png"),
  (Join-Path $scriptDir "logo.png"),
  "R:\models\launcher-logo.png",
  "R:\models\logo.png"
)
$logoPath = $logoCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1

$allGgufFiles = Get-ChildItem $modelDir -Filter *.gguf
$models = $allGgufFiles | Where-Object { $_.Name -notmatch '(?i)mmproj' } | Select-Object -Expand Name
$mmprojModels = $allGgufFiles | Where-Object { $_.Name -match '(?i)mmproj' } | Select-Object -Expand Name

$form = New-Object System.Windows.Forms.Form
$form.Text = "llama.cpp launcher"
$form.Size = '450,560'
$form.StartPosition = 'CenterScreen'
$form.FormBorderStyle = 'FixedDialog'
$form.MaximizeBox = $false
$form.BackColor = [System.Drawing.Color]::FromArgb(0x24, 0x29, 0x35)
$form.Font = New-Object System.Drawing.Font("Segoe UI", 9)
$form.ForeColor = [System.Drawing.Color]::FromArgb(0xE6, 0xEA, 0xF2)
$form.ShowIcon = $true

if ($logoPath) {
  try {
    $titleIconBitmap = New-Object System.Drawing.Bitmap($logoPath)
    $form.Icon = [System.Drawing.Icon]::FromHandle($titleIconBitmap.GetHicon())
  } catch {
    # Keep default icon if image loading fails.
  }
}

$components = New-Object System.ComponentModel.Container
$toolTip = New-Object System.Windows.Forms.ToolTip($components)
$toolTip.AutomaticDelay = 250
$toolTip.AutoPopDelay = 30000
$toolTip.InitialDelay = 250
$toolTip.ReshowDelay = 100
$toolTip.ShowAlways = $true

$defaultHelpText = "Hover a control to see what it does."

$helpLabel = New-Object System.Windows.Forms.Label
$helpLabel.Location = '20,385'
$helpLabel.Size = '400,82'
$helpLabel.BorderStyle = 'FixedSingle'
$helpLabel.BackColor = [System.Drawing.Color]::FromArgb(0x1f, 0x24, 0x2e)
$helpLabel.ForeColor = [System.Drawing.Color]::FromArgb(0xE6, 0xEA, 0xF2)
$helpLabel.TextAlign = [System.Drawing.ContentAlignment]::MiddleCenter
$helpLabel.Text = $defaultHelpText
$form.Controls.Add($helpLabel)

$showHelpHandler = {
  param($sender, $eventArgs)
  if ($null -ne $sender -and -not [string]::IsNullOrWhiteSpace([string]$sender.Tag)) {
    $helpLabel.Text = [string]$sender.Tag
  }
}.GetNewClosure()

$clearHelpHandler = {
  param($sender, $eventArgs)
  $helpLabel.Text = $defaultHelpText
}.GetNewClosure()

function Add-HelpHint {
  param(
    [System.Windows.Forms.Control]$control,
    [string]$text
  )
  $control.Tag = $text
  $control.Add_MouseEnter($showHelpHandler)
  $control.Add_MouseLeave($clearHelpHandler)
}

$dropdown = New-Object System.Windows.Forms.ComboBox
$dropdown.Location = '55,20'
$dropdown.Size = '340,20'
$dropdown.DropDownStyle = 'DropDownList'
$dropdown.DrawMode = [System.Windows.Forms.DrawMode]::OwnerDrawFixed
$dropdown.BackColor = [System.Drawing.Color]::FromArgb(0x1f, 0x24, 0x2e)
$dropdown.ForeColor = [System.Drawing.Color]::FromArgb(0xE6, 0xEA, 0xF2)
$dropdown.Items.AddRange($models)
$form.Controls.Add($dropdown)
$dropdown.Add_DrawItem({
  param($sender, $e)
  if ($e.Index -lt 0) { return }
  $bg = [System.Drawing.Color]::FromArgb(0x1f, 0x24, 0x2e)
  $fg = [System.Drawing.Color]::FromArgb(0xE6, 0xEA, 0xF2)
  $selBg = [System.Drawing.Color]::FromArgb(0x2F, 0x39, 0x4d)
  $isSelected = ($e.State -band [System.Windows.Forms.DrawItemState]::Selected) -ne 0
  $brushBg = New-Object System.Drawing.SolidBrush($(if ($isSelected) { $selBg } else { $bg }))
  $brushFg = New-Object System.Drawing.SolidBrush($fg)
  $e.Graphics.FillRectangle($brushBg, $e.Bounds)
  $e.Graphics.DrawString($sender.Items[$e.Index].ToString(), $e.Font, $brushFg, $e.Bounds.X + 4, $e.Bounds.Y + 2)
  $e.DrawFocusRectangle()
  $brushBg.Dispose()
  $brushFg.Dispose()
})
$toolTip.SetToolTip($dropdown, "Select the GGUF model file to launch.")
Add-HelpHint $dropdown "Select the GGUF model file to launch."

$labelMmproj = New-Object System.Windows.Forms.Label
$labelMmproj.Text = "MMPROJ"
$labelMmproj.Location = '20,55'
$labelMmproj.Size = '80,20'
$form.Controls.Add($labelMmproj)
$toolTip.SetToolTip($labelMmproj, "Optional multimodal projector GGUF used with a compatible LLM.")
Add-HelpHint $labelMmproj "Optional multimodal projector GGUF used with a compatible LLM."

$dropdownMmproj = New-Object System.Windows.Forms.ComboBox
$dropdownMmproj.Location = '110,53'
$dropdownMmproj.Size = '285,20'
$dropdownMmproj.DropDownStyle = 'DropDownList'
$dropdownMmproj.DrawMode = [System.Windows.Forms.DrawMode]::OwnerDrawFixed
$dropdownMmproj.BackColor = [System.Drawing.Color]::FromArgb(0x1f, 0x24, 0x2e)
$dropdownMmproj.ForeColor = [System.Drawing.Color]::FromArgb(0xE6, 0xEA, 0xF2)
$dropdownMmproj.Items.Add("(none)") | Out-Null
if ($mmprojModels.Count -gt 0) {
  $dropdownMmproj.Items.AddRange($mmprojModels)
}
$dropdownMmproj.SelectedIndex = 0
$form.Controls.Add($dropdownMmproj)
$dropdownMmproj.Add_DrawItem({
  param($sender, $e)
  if ($e.Index -lt 0) { return }
  $bg = [System.Drawing.Color]::FromArgb(0x1f, 0x24, 0x2e)
  $fg = [System.Drawing.Color]::FromArgb(0xE6, 0xEA, 0xF2)
  $selBg = [System.Drawing.Color]::FromArgb(0x2F, 0x39, 0x4d)
  $isSelected = ($e.State -band [System.Windows.Forms.DrawItemState]::Selected) -ne 0
  $brushBg = New-Object System.Drawing.SolidBrush($(if ($isSelected) { $selBg } else { $bg }))
  $brushFg = New-Object System.Drawing.SolidBrush($fg)
  $e.Graphics.FillRectangle($brushBg, $e.Bounds)
  $e.Graphics.DrawString($sender.Items[$e.Index].ToString(), $e.Font, $brushFg, $e.Bounds.X + 4, $e.Bounds.Y + 2)
  $e.DrawFocusRectangle()
  $brushBg.Dispose()
  $brushFg.Dispose()
})
$toolTip.SetToolTip($dropdownMmproj, "Optional multimodal projector GGUF used with a compatible LLM.")
Add-HelpHint $dropdownMmproj "Optional multimodal projector GGUF used with a compatible LLM."

$labelNgl = New-Object System.Windows.Forms.Label
$labelNgl.Text = "GPU LAYERS"
$labelNgl.Location = '20,95'
$labelNgl.Size = '80,20'
$form.Controls.Add($labelNgl)
$toolTip.SetToolTip($labelNgl, "Number of layers to offload to GPU. Ignored in CPU-only mode.")
Add-HelpHint $labelNgl "Number of layers to offload to GPU. Ignored in CPU-only mode."

$textNgl = New-Object System.Windows.Forms.TextBox
$textNgl.Location = '110,93'
$textNgl.Size = '80,20'
$textNgl.Text = "30"
$form.Controls.Add($textNgl)
$toolTip.SetToolTip($textNgl, "Number of layers to offload to GPU. Ignored in CPU-only mode.")
Add-HelpHint $textNgl "Number of layers to offload to GPU. Ignored in CPU-only mode."

$cpuOnly = New-Object System.Windows.Forms.CheckBox
$cpuOnly.Text = "CPU ONLY"
$cpuOnly.Location = '200,93'
$cpuOnly.Checked = $false
$form.Controls.Add($cpuOnly)
$toolTip.SetToolTip($cpuOnly, "Run on CPU only. Disables GPU offload.")
Add-HelpHint $cpuOnly "Run on CPU only. Disables GPU offload."

$cpuOnly.Add_CheckedChanged({
  if ($cpuOnly.Checked) {
    $textNgl.Enabled = $false
  } else {
    $textNgl.Enabled = $true
  }
})

$labelB = New-Object System.Windows.Forms.Label
$labelB.Text = "BATCH SIZE"
$labelB.Location = '20,130'
$labelB.Size = '80,20'
$form.Controls.Add($labelB)
$toolTip.SetToolTip($labelB, "Prompt-processing batch size. Larger values may improve throughput.")
Add-HelpHint $labelB "Prompt-processing batch size. Larger values may improve throughput."

$valueB = New-Object System.Windows.Forms.Label
$valueB.Text = "128"
$valueB.Location = '200,130'
$valueB.Size = '60,20'
$form.Controls.Add($valueB)
$toolTip.SetToolTip($valueB, "Prompt-processing batch size. Larger values may improve throughput.")
Add-HelpHint $valueB "Prompt-processing batch size. Larger values may improve throughput."

$sliderB = New-Object System.Windows.Forms.TrackBar
$sliderB.Location = '110,120'
$sliderB.Size = '280,45'
$sliderB.BackColor = [System.Drawing.Color]::FromArgb(0x1f, 0x24, 0x2e)
$sliderB.ForeColor = [System.Drawing.Color]::FromArgb(0xE6, 0xEA, 0xF2)
$bSteps = @(64, 128, 256, 512, 1024)
$sliderB.Minimum = 0
$sliderB.Maximum = $bSteps.Count - 1
$sliderB.TickFrequency = 1
$sliderB.SmallChange = 1
$sliderB.LargeChange = 1
$sliderB.Value = 1
$sliderB.Add_Scroll({ $valueB.Text = $bSteps[$sliderB.Value].ToString() })
$form.Controls.Add($sliderB)
$toolTip.SetToolTip($sliderB, "Prompt-processing batch size. Larger values may improve throughput.")
Add-HelpHint $sliderB "Prompt-processing batch size. Larger values may improve throughput."

$labelC = New-Object System.Windows.Forms.Label
$labelC.Text = "CONTEXT LIMIT"
$labelC.Location = '20,180'
$labelC.Size = '80,30'
$form.Controls.Add($labelC)
$toolTip.SetToolTip($labelC, "Max context window size (tokens). Higher values use more memory.")
Add-HelpHint $labelC "Max context window size (tokens). Higher values use more memory."

$valueC = New-Object System.Windows.Forms.Label
$valueC.Text = "10240"
$valueC.Location = '200,180'
$valueC.Size = '60,20'
$form.Controls.Add($valueC)
$toolTip.SetToolTip($valueC, "Max context window size (tokens). Higher values use more memory.")
Add-HelpHint $valueC "Max context window size (tokens). Higher values use more memory."

$sliderC = New-Object System.Windows.Forms.TrackBar
$sliderC.Location = '110,170'
$sliderC.Size = '280,45'
$sliderC.BackColor = [System.Drawing.Color]::FromArgb(0x1f, 0x24, 0x2e)
$sliderC.ForeColor = [System.Drawing.Color]::FromArgb(0xE6, 0xEA, 0xF2)
$sliderC.Minimum = 4
$sliderC.Maximum = 16
$sliderC.TickFrequency = 1
$sliderC.SmallChange = 1
$sliderC.LargeChange = 1
$sliderC.Value = 10
$sliderC.Add_Scroll({ $valueC.Text = ($sliderC.Value * 1024).ToString() })
$form.Controls.Add($sliderC)
$toolTip.SetToolTip($sliderC, "Max context window size (tokens). Higher values use more memory.")
Add-HelpHint $sliderC "Max context window size (tokens). Higher values use more memory."

$labelT = New-Object System.Windows.Forms.Label
$labelT.Text = "CPU PROCESSES"
$labelT.Location = '20,230'
$labelT.Size = '80,30'
$form.Controls.Add($labelT)
$toolTip.SetToolTip($labelT, "Number of CPU threads used by llama-server.")
Add-HelpHint $labelT "Number of CPU threads used by llama-server."

$valueT = New-Object System.Windows.Forms.Label
$valueT.Text = "8"
$valueT.Location = '200,230'
$valueT.Size = '60,20'
$form.Controls.Add($valueT)
$toolTip.SetToolTip($valueT, "Number of CPU threads used by llama-server.")
Add-HelpHint $valueT "Number of CPU threads used by llama-server."

$sliderT = New-Object System.Windows.Forms.TrackBar
$sliderT.Location = '110,220'
$sliderT.Size = '280,45'
$sliderT.BackColor = [System.Drawing.Color]::FromArgb(0x1f, 0x24, 0x2e)
$sliderT.ForeColor = [System.Drawing.Color]::FromArgb(0xE6, 0xEA, 0xF2)
$sliderT.Minimum = 4
$sliderT.Maximum = 22
$sliderT.TickFrequency = 2
$sliderT.SmallChange = 1
$sliderT.LargeChange = 2
$sliderT.Value = 8
$sliderT.Add_Scroll({ $valueT.Text = $sliderT.Value.ToString() })
$form.Controls.Add($sliderT)
$toolTip.SetToolTip($sliderT, "Number of CPU threads used by llama-server.")
Add-HelpHint $sliderT "Number of CPU threads used by llama-server."

$labelPort = New-Object System.Windows.Forms.Label
$labelPort.Text = "--port"
$labelPort.Location = '20,280'
$labelPort.Size = '80,20'
$form.Controls.Add($labelPort)
$toolTip.SetToolTip($labelPort, "HTTP port for llama-server.")
Add-HelpHint $labelPort "HTTP port for llama-server."

$textPort = New-Object System.Windows.Forms.TextBox
$textPort.Location = '110,278'
$textPort.Size = '80,20'
$textPort.Text = "8080"
$form.Controls.Add($textPort)
$toolTip.SetToolTip($textPort, "HTTP port for llama-server.")
Add-HelpHint $textPort "HTTP port for llama-server."

$labelParallel = New-Object System.Windows.Forms.Label
$labelParallel.Text = "parallel"
$labelParallel.Location = '20,315'
$labelParallel.Size = '80,20'
$form.Controls.Add($labelParallel)
$toolTip.SetToolTip($labelParallel, "Set request parallelism mode for llama-server.")
Add-HelpHint $labelParallel "Set request parallelism mode for llama-server."

$parallelOn = New-Object System.Windows.Forms.CheckBox
$parallelOn.Text = "on"
$parallelOn.Location = '110,313'
$parallelOn.Checked = $false
$form.Controls.Add($parallelOn)
$toolTip.SetToolTip($parallelOn, "Enable --parallel 1.")
Add-HelpHint $parallelOn "Enable --parallel 1."

$parallelOff = New-Object System.Windows.Forms.CheckBox
$parallelOff.Text = "off"
$parallelOff.Location = '170,313'
$parallelOff.Checked = $true
$form.Controls.Add($parallelOff)
$toolTip.SetToolTip($parallelOff, "Disable --parallel.")
Add-HelpHint $parallelOff "Disable --parallel."

$parallelOn.Add_CheckedChanged({
  if ($parallelOn.Checked) { $parallelOff.Checked = $false }
})
$parallelOff.Add_CheckedChanged({
  if ($parallelOff.Checked) { $parallelOn.Checked = $false }
})

$cliMode = New-Object System.Windows.Forms.CheckBox
$cliMode.Text = "CLI MODE"
$cliMode.Location = '20,340'
$cliMode.Checked = $false
$form.Controls.Add($cliMode)
$toolTip.SetToolTip($cliMode, "Launch llama-cli instead of llama-server (no HTTP server).")
Add-HelpHint $cliMode "Launch llama-cli instead of llama-server (no HTTP server)."

$cliMode.Add_CheckedChanged({
  if ($cliMode.Checked) {
    $textPort.Enabled = $false
    $parallelOn.Enabled = $false
    $parallelOff.Enabled = $false
  } else {
    $textPort.Enabled = $true
    $parallelOn.Enabled = $true
    $parallelOff.Enabled = $true
  }
})

$button = $null
if ($useInfragistics) {
  try {
    $button = New-Object Infragistics.Win.Misc.UltraButton
  } catch {
    $button = New-Object System.Windows.Forms.Button
  }
} else {
  $button = New-Object System.Windows.Forms.Button
}
$button.Text = "Launch"
$button.Location = '300,485'
$button.Size = '120,30'
$form.Controls.Add($button)
$toolTip.SetToolTip($button, "Start llama-server with the selected options.")
Add-HelpHint $button "Start llama-server with the selected options."

$selected = $null
$selectedMmproj = $null
$button.Add_Click({
$script:selected = $dropdown.SelectedItem
$script:selectedMmproj = $dropdownMmproj.SelectedItem
$form.Close()
})

$form.ShowDialog() | Out-Null
if (-not $selected) { exit }

$modelPath = Join-Path $modelDir $selected
$launchArgs = @('-m', $modelPath, '-b', "$($bSteps[$sliderB.Value])", '-c', "$($sliderC.Value * 1024)", '-t', "$($sliderT.Value)")
if ($cpuOnly.Checked) {
  $launchArgs += @('--device', 'none', '-ngl', '0')
} else {
  $nglVal = 0
  if ([int]::TryParse($textNgl.Text, [ref]$nglVal)) {
    if ($nglVal -eq -1) { $launchArgs += @('-ngl', 'auto') }
    elseif ($nglVal -ge 0) { $launchArgs += @('-ngl', "$nglVal") }
  }
}
if ($selectedMmproj -and $selectedMmproj -ne "(none)") {
  $launchArgs += @('--mmproj', (Join-Path $modelDir $selectedMmproj))
  if ($cpuOnly.Checked) { $launchArgs += '--no-mmproj-offload' }
}

$launchBinary = 'llama-cli.exe'
if (-not $cliMode.Checked) {
  $launchBinary = 'llama-server.exe'
  $launchArgs += @('--host', '127.0.0.1')
  $portVal = 0
  if ([int]::TryParse($textPort.Text, [ref]$portVal) -and $portVal -gt 0) {
    $launchArgs += @('--port', "$portVal")
  }
  if ($parallelOn.Checked) { $launchArgs += @('--parallel', '1') }
}

Push-Location -LiteralPath $llamaInstallDir -ErrorAction Stop
try {
  & (Join-Path $llamaInstallDir $launchBinary) @launchArgs
  $exitCode = $LASTEXITCODE
} finally {
  Pop-Location
}
exit $exitCode
