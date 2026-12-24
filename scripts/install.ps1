# Builds synk from this repository and installs it for the current user (Windows).
# No admin rights needed. See docs/installation.md.
#
#   powershell -ExecutionPolicy Bypass -File scripts\install.ps1                   build and install synk
#   powershell -ExecutionPolicy Bypass -File scripts\install.ps1 -InstallPrereqs   additionally install missing Go
#
# Environment:
#   SYNK_PREFIX   install prefix (default: %LOCALAPPDATA%\Programs\synk) -> binaries go to <prefix>\bin
#
# Git for Windows (which includes Git LFS) cannot be installed by this script, see docs/installation.md.

param([switch]$InstallPrereqs)

$ErrorActionPreference = 'Stop'
$MinGit = [version]'2.38'
$MinGo  = [version]'1.27'

function Fail([string]$msg) { Write-Host "error: $msg" -ForegroundColor Red; exit 1 }

$Prefix = if ($env:SYNK_PREFIX) { $env:SYNK_PREFIX } else { Join-Path $env:LOCALAPPDATA 'Programs\synk' }
$Bin = Join-Path $Prefix 'bin'
$Repo = Split-Path -Parent $PSScriptRoot
if (-not (Test-Path (Join-Path $Repo 'go.mod'))) { Fail 'run this script from the synk repository (go.mod not found)' }

$Arch = switch ($env:PROCESSOR_ARCHITECTURE) {
  'AMD64' { 'amd64' }
  'ARM64' { 'arm64' }
  default { Fail "unsupported CPU architecture $($env:PROCESSOR_ARCHITECTURE)" }
}

New-Item -ItemType Directory -Force -Path $Bin | Out-Null
$env:Path = "$Bin;$(Join-Path $Prefix 'go\bin');$env:Path"

function Get-ToolVersion([string]$text) {
  if ($text -match '(\d+)\.(\d+)') { return [version]"$($Matches[1]).$($Matches[2])" }
  return $null
}

# --- Git and Git LFS ---------------------------------------------------------------
if (-not (Get-Command git -ErrorAction SilentlyContinue)) {
  Fail "git not found. Install Git for Windows (includes Git LFS), e.g.: winget install --id Git.Git -e --scope user"
}
$gitV = Get-ToolVersion (git version)
if ($gitV -lt $MinGit) { Fail "git $gitV is too old, $MinGit or newer is required" }
Write-Host "git ${gitV}: ok"

git lfs version 2>$null | Out-Null
if ($LASTEXITCODE -ne 0) { Fail 'Git LFS not found. Git for Windows includes it; reinstall or update Git for Windows.' }
if (-not (git config --global --get filter.lfs.process)) { git lfs install | Out-Null }
Write-Host "$((git lfs version).Split(' ')[0]): ok"

# --- Go ----------------------------------------------------------------------------------
function Install-Go {
  $goDir = Join-Path $Prefix 'go'
  if (Test-Path $goDir) { Fail "$goDir already exists but no usable Go was found; remove it or fix PATH" }
  Write-Host "Installing Go into $goDir ..."
  $v = ((Invoke-WebRequest -UseBasicParsing 'https://go.dev/VERSION?m=text').Content -split "`n")[0].Trim()
  $file = "$v.windows-$Arch.zip"
  $tmp = Join-Path ([IO.Path]::GetTempPath()) ("synk-install-" + [guid]::NewGuid())
  New-Item -ItemType Directory -Path $tmp | Out-Null
  $zip = Join-Path $tmp $file
  Invoke-WebRequest -UseBasicParsing -OutFile $zip "https://dl.google.com/go/$file"
  $want = (Invoke-WebRequest -UseBasicParsing "https://dl.google.com/go/$file.sha256").Content.Trim()
  $got = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLower()
  if ($want -ne $got) { Remove-Item -Recurse -Force $tmp; Fail "checksum mismatch for $file" }
  Expand-Archive -Path $zip -DestinationPath $Prefix
  Remove-Item -Recurse -Force $tmp
}

$goOk = $false
if (Get-Command go -ErrorAction SilentlyContinue) {
  $goV = Get-ToolVersion (go env GOVERSION)
  if ($goV -ge $MinGo) { $goOk = $true }
}
if (-not $goOk) {
  if (-not $InstallPrereqs) { Fail "Go $MinGo or newer not found. Re-run with -InstallPrereqs or see docs/installation.md" }
  Install-Go
  $goV = Get-ToolVersion (go env GOVERSION)
}
Write-Host "go ${goV}: ok"

# --- Build and install synk --------------------------------------------------------------
Push-Location $Repo
try {
  $version = git describe --tags --always --dirty 2>$null
  if ($LASTEXITCODE -ne 0 -or -not $version) { $version = 'dev' }
  Write-Host "Building synk $version ..."
  $env:CGO_ENABLED = '0'
  go build -trimpath -ldflags "-s -w -X main.version=$version" -o (Join-Path $Bin 'synk.exe') ./cmd/synk
  if ($LASTEXITCODE -ne 0) { Fail 'build failed' }
} finally {
  Pop-Location
}
& (Join-Path $Bin 'synk.exe') version

# --- Add bin directory to the user's PATH -----------------------------------------------------
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (-not $userPath) { $userPath = '' }
if (($userPath -split ';') -notcontains $Bin) {
  [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ";$Bin").TrimStart(';'), 'User')
  Write-Host "Added $Bin to your user PATH. Open a new terminal to use 'synk'."
}
Write-Host ""
Write-Host "synk installed to $(Join-Path $Bin 'synk.exe')"
