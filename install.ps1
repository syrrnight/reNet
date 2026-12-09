# Installs renet on Windows. In PowerShell:
#
#   irm https://raw.githubusercontent.com/syrrnight/reNet/main/install.ps1 | iex
#
# Downloads the newest installer into your Downloads folder and runs it with its progress window
# showing; it asks for admin rights itself. Then starts the tray. Set $env:RENET_NO_START = '1'
# first to leave the tray off. It does what you would do by hand, in plain sight: antivirus such as
# Kaspersky stops scripts that drop a program in Temp, run it hidden and elevated, then delete it.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # the progress bar makes downloads very slow in Windows PowerShell

$url = 'https://github.com/syrrnight/reNet/releases/latest/download/renet-setup.exe'
$setup = Join-Path $env:USERPROFILE 'Downloads\renet-setup.exe'
Write-Host "==> Downloading reNet to $setup"
New-Item -ItemType Directory -Force (Split-Path $setup) | Out-Null
Invoke-WebRequest $url -OutFile $setup -UseBasicParsing
Write-Host '==> Installing (approve the admin prompt)'
$installerArgs = @('/SILENT', '/NORESTART')
if ($env:RENET_NO_START -eq '1') { $installerArgs += '/REN_NoStart=1' }
$p = Start-Process $setup -ArgumentList $installerArgs -Wait -PassThru
if ($p.ExitCode -ne 0) { throw "the installer failed (exit code $($p.ExitCode))" }

$dir = Join-Path $env:ProgramFiles 'renet'
Write-Host "==> Installed $(& (Join-Path $dir 'renet.exe') version)"
if ($env:RENET_NO_START -eq '1') {
Write-Host '==> Start it from the Start menu: reNet'
} else {
    Write-Host '==> Started: the icon is in the tray (maybe behind the ^ arrow next to the clock)'
}
