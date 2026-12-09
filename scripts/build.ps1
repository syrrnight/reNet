# Builds the Windows installer into dist\.
#   scripts\build.ps1 -Version 1.0.1 -VersionCode 1
# Needs Go and Inno Setup 6 (ISCC.exe on PATH, in a default install dir, or in $env:ISCC).
param(
    [string]$Version = '1.0.1',
    [string]$VersionCode = '1',
    [string]$RepoUrl = ''
)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)

function Invoke-Native {
    param([string]$What, [scriptblock]$Cmd)
    & $Cmd
    if ($LASTEXITCODE -ne 0) { throw "$What failed (exit $LASTEXITCODE)" }
}

if ($Version -notmatch '^\d+(\.\d+){0,2}$') { throw "Version must contain one to three numeric components, got '$Version'" }
if ($VersionCode -notmatch '^\d+$') { throw "Version code must be numeric, got '$VersionCode'" }
$FileVersion = ((@($Version.Split('.')) + @('0', '0', '0')) | Select-Object -First 4) -join '.'

if (Test-Path dist) { Remove-Item dist -Recurse -Force }
New-Item -ItemType Directory dist | Out-Null

Invoke-Native 'go vet'  { go vet ./... }
Invoke-Native 'go test' { go test ./... }

# Version info, icon and manifest for each exe: antivirus ML models flag bare unsigned Go exes
# (Microsoft's Trojan:Win32/Wacatac.B!ml).
function New-Resources([string]$Exe, [string]$Description) {
    Invoke-Native "resources $Exe" { go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --out cmd\renet\rsrc --icon internal\icon\renet.png --manifest cli --product-name reNet --file-description $Description --original-filename $Exe --product-version $FileVersion --file-version $FileVersion --copyright 'night' }
}

# One source, two exes: a console CLI, and a windowless build that defaults to the tray.
New-Resources 'renet.exe' 'reNet'
Invoke-Native 'build cli'  { go build -trimpath -ldflags "-s -w -X main.version=$Version -X main.versionCode=$VersionCode" -o dist\renet.exe .\cmd\renet }
New-Resources 'renet-tray.exe' 'reNet tray'
Invoke-Native 'build tray' { go build -trimpath -ldflags "-s -w -H=windowsgui -X main.defaultCmd=tray -X main.version=$Version -X main.versionCode=$VersionCode" -o dist\renet-tray.exe .\cmd\renet }
Remove-Item cmd\renet\rsrc_windows_amd64.syso
Invoke-Native 'icon' { .\dist\renet.exe _icon dist\renet.ico }

& "$PSScriptRoot\fetch-wintun.ps1" -OutDir dist

$iscc = $env:ISCC
if (-not $iscc) { $iscc = (Get-Command ISCC.exe -ErrorAction SilentlyContinue).Source }
if (-not $iscc) {
    $iscc = Get-ChildItem 'C:\Program Files (x86)\Inno Setup 6\ISCC.exe', 'C:\Program Files\Inno Setup 6\ISCC.exe' -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty FullName
}
if (-not $iscc) { throw 'ISCC.exe not found. Install Inno Setup 6 or set $env:ISCC.' }

$isccArgs = @("/DVersion=$Version", "/DFileVersion=$FileVersion")
if ($RepoUrl) { $isccArgs += "/DRepoUrl=$RepoUrl" }
Invoke-Native 'inno setup' { & $iscc @isccArgs installer\renet.iss }

Get-ChildItem dist\renet-setup.exe | ForEach-Object { '{0}  {1:N1} MB' -f $_.Name, ($_.Length / 1MB) }
