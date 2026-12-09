# Writes release downloads and the matching CHANGELOG.md entry.
param(
    [Parameter(Mandatory)][string]$Version,
    [string]$Out = 'release-notes.md'
)
$ErrorActionPreference = 'Stop'
$changelog = Get-Content (Join-Path (Split-Path $PSScriptRoot -Parent) 'CHANGELOG.md') -Raw
$m = [regex]::Match($changelog, "(?ms)^## \[$([regex]::Escape($Version))\][^\r\n]*\r?\n(.*?)(?=^## \[|\z)")
if (-not $m.Success -or -not $m.Groups[1].Value.Trim()) {
    throw "CHANGELOG.md has no entry for $Version. Add a '## [$Version] - <date>' section first."
}
$install = "**Version code:** 1`n`n" +
    "**Downloads:** ``renet-setup.exe`` (Windows x64), ``renet-linux-universal.tar.gz`` (Linux x86_64/ARM64), " +
    "``renet-macos-intel.pkg`` (Intel), and ``renet-macos-apple-silicon.pkg`` (Apple silicon)."
# UTF-8 without a BOM (Windows PowerShell's -Encoding utf8 adds one, which GitHub would show)
$path = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Out)
[IO.File]::WriteAllText($path, $install + "`n`n" + $m.Groups[1].Value.Trim() + "`n", (New-Object Text.UTF8Encoding $false))
Write-Host "wrote $Out"
