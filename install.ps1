# Run from a checkout or a release bundle. All arguments are optional.
[CmdletBinding()]
param(
    [string] $Agents = 'auto',
    [switch] $DryRun,
    [switch] $SkillsOnly,
    [switch] $FromSource,
    [string] $Repository,
    [ValidatePattern('^v[0-9]+\.[0-9]+\.[0-9]+([.-][a-zA-Z0-9.-]+)?$')]
    [string] $Version = 'v0.1.3'
)
$ErrorActionPreference = 'Stop'
$root = $PSScriptRoot
if (!$root) { $root = (Get-Location).Path }
$architecture = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
switch ($architecture) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw "Unsupported architecture $architecture" }
}
$asset = "starafter-windows-$arch.exe"
$binary = Join-Path $root "dist\$asset"
$checksum = Join-Path $root 'dist\SHA256SUMS'
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("starafter-" + [guid]::NewGuid().ToString('N'))
$build = $FromSource -or (!$Repository -and !(Test-Path -LiteralPath $binary) -and
    (Test-Path -LiteralPath (Join-Path $root 'go.mod')) -and (Get-Command go -ErrorAction SilentlyContinue))
try {
    if ($build) {
        $binary = "$tmp.exe"
        Push-Location -LiteralPath $root
        try {
            go build -trimpath -o $binary ./cmd/starafter
            if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
        } finally { Pop-Location }
    } else {
        if ($Repository -or !(Test-Path -LiteralPath $binary)) {
            # A source ZIP has no Git origin. Forks can set -Repository explicitly.
            if (!$Repository) { $Repository = 'sadalsuud233/StarAfter' }
            if ($Repository -notmatch '^[A-Za-z0-9-]+/[A-Za-z0-9_.-]+$' -or $Repository -match '/\.{1,2}$') {
                throw 'Use a release bundle, install Go, or supply -Repository OWNER/StarAfter.'
            }
            $base = "https://github.com/$Repository/releases/download/$Version"
            $binary = "$tmp.exe"
            $checksum = "$tmp.sha256"
            Invoke-WebRequest -UseBasicParsing -Uri "$base/SHA256SUMS-windows" -OutFile $checksum
            Invoke-WebRequest -UseBasicParsing -Uri "$base/$asset" -OutFile $binary
        }
        $pattern = '^([0-9a-fA-F]{64})  ' + [regex]::Escape($asset) + '$'
        $lines = @(Get-Content -LiteralPath $checksum | Where-Object { $_ -match $pattern })
        if ($lines.Count -ne 1 -or $lines[0].Substring(0,64) -ne (Get-FileHash -LiteralPath $binary -Algorithm SHA256).Hash) {
            throw "SHA256 mismatch for $asset"
        }
    }
    $options = @('install','--agents',$Agents)
    if ($DryRun) { $options += '--dry-run' }
    if ($SkillsOnly) { $options += '--skills-only' }
    & $binary @options
    if ($LASTEXITCODE -ne 0) { throw "StarAfter installer exited with code $LASTEXITCODE" }
} finally {
    foreach ($file in @("$tmp.exe","$tmp.sha256")) {
        if (Test-Path -LiteralPath $file -PathType Leaf) { Remove-Item -LiteralPath $file -Force }
    }
}
