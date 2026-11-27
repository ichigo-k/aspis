# Install asp (client) and/or aspd (server) from GitHub Releases on Windows.
#   irm https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.ps1 | iex
#   & ([scriptblock]::Create((irm https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.ps1))) -Server
#   ... -Both
# Installs to %LOCALAPPDATA%\Programs\aspis and adds it to your user PATH. No admin needed.
param(
  [switch]$Server,
  [switch]$Both
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$repo = 'ichigo-k/aspis-releases'
$tools = @('asp')
if ($Server) { $tools = @('aspd') }
if ($Both) { $tools = @('asp', 'aspd') }

switch ($env:PROCESSOR_ARCHITECTURE) {
  'AMD64' { $arch = 'amd64' }
  'ARM64' { $arch = 'arm64' }
  default { throw "Unsupported CPU $($env:PROCESSOR_ARCHITECTURE)" }
}

$tag = $env:ASPIS_VERSION
if (-not $tag) {
  $rel = Invoke-RestMethod "https://api.github.com/repos/$repo/releases/latest"
  $tag = $rel.tag_name
}
if ($tag -notmatch '^v\d') { throw 'Could not find the latest release (is the repo public and released?)' }
$ver = $tag.TrimStart('v')

$dir = if ($env:ASPIS_INSTALL_DIR) { $env:ASPIS_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\aspis' }
New-Item -ItemType Directory -Force -Path $dir | Out-Null

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("aspis-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  $base = "https://github.com/$repo/releases/download/$tag"
  $sums = Join-Path $tmp 'checksums.txt'
  Invoke-WebRequest "$base/checksums.txt" -OutFile $sums
  foreach ($tool in $tools) {
    $file = "${tool}_${ver}_windows_${arch}.zip"
    Write-Host "Downloading $file"
    $zip = Join-Path $tmp $file
    Invoke-WebRequest "$base/$file" -OutFile $zip
    $line = Get-Content $sums | Where-Object { ($_ -split '\s+')[1] -eq $file } | Select-Object -First 1
    if (-not $line) { throw "$file is not in checksums.txt" }
    $expect = ($line -split '\s+')[0]
    $actual = (Get-FileHash $zip -Algorithm SHA256).Hash
    if ($actual -ne $expect) { throw "Checksum mismatch for $file, nothing installed" }
    Expand-Archive -Path $zip -DestinationPath $tmp -Force
    Copy-Item (Join-Path $tmp "$tool.exe") (Join-Path $dir "$tool.exe") -Force
    Write-Host "Installed $tool $ver to $dir\$tool.exe"
  }
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
  [Environment]::SetEnvironmentVariable('Path', "$userPath;$dir", 'User')
  Write-Host "Added $dir to your PATH. Open a new terminal to use it."
}
