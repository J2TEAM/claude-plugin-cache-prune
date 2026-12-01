# Installs claude-plugin-cache-prune on Windows:
#   irm https://raw.githubusercontent.com/OWNER/claude-plugin-cache-prune/main/install.ps1 | iex
$ErrorActionPreference = 'Stop'

$Repo = if ($env:CLAUDE_PLUGIN_CACHE_PRUNE_REPO) { $env:CLAUDE_PLUGIN_CACHE_PRUNE_REPO } else { 'OWNER/claude-plugin-cache-prune' }
$Name = 'claude-plugin-cache-prune'
$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\$Name"

$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$asset = "$Name-windows-$arch.exe"
$base = "https://github.com/$Repo/releases/latest/download"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null

try {
  Write-Host "Downloading $asset..."
  Invoke-WebRequest "$base/$asset" -OutFile (Join-Path $tmp $asset) -UseBasicParsing
  Invoke-WebRequest "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt') -UseBasicParsing

  $line = Get-Content (Join-Path $tmp 'checksums.txt') | Where-Object { $_ -match " $([regex]::Escape($asset))$" }
  $expected = if ($line) { ($line -split ' ')[0] } else { '' }
  $actual = (Get-FileHash (Join-Path $tmp $asset) -Algorithm SHA256).Hash.ToLower()
  if (-not $expected -or $expected -ne $actual) { throw "Checksum mismatch for $asset, aborting." }

  New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
  Move-Item -Force (Join-Path $tmp $asset) (Join-Path $InstallDir "$Name.exe")
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $InstallDir) {
  [Environment]::SetEnvironmentVariable('Path', "$userPath;$InstallDir", 'User')
  Write-Host "Added $InstallDir to your PATH. Open a new terminal, then run: $Name"
} else {
  Write-Host "Installed. Run: $Name"
}
