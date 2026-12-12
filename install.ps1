# Installs the latest limitd release for the current user on Windows.
#   irm https://raw.githubusercontent.com/muztahiddurjoy/claude-status-ttgo/main/install.ps1 | iex
$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$base = 'https://github.com/muztahiddurjoy/claude-status-ttgo/releases/latest/download'
$name = 'limitd-windows-amd64.exe' # also runs on Windows on Arm
$dir = Join-Path $env:LOCALAPPDATA 'Programs\limitd'
$exe = Join-Path $dir 'limitd.exe'
New-Item -ItemType Directory -Force $dir | Out-Null

$new = Join-Path $dir 'limitd.new.exe'
Invoke-WebRequest -UseBasicParsing "$base/$name" -OutFile $new
$sums = Join-Path $dir 'checksums.txt'
Invoke-WebRequest -UseBasicParsing "$base/checksums.txt" -OutFile $sums
$line = Get-Content $sums | Where-Object { $_.EndsWith(" $name") }
Remove-Item $sums
if (-not $line -or $line.Split(' ')[0] -ne (Get-FileHash $new -Algorithm SHA256).Hash.ToLower()) {
    Remove-Item $new
    throw 'The download is damaged: the checksum does not match.'
}

if (Test-Path $exe) { & $exe stop } # a running program cannot be replaced
Move-Item -Force $new $exe

$path = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($path -split ';') -notcontains $dir) {
    [Environment]::SetEnvironmentVariable('Path', "$path;$dir", 'User')
    $env:Path += ";$dir"
}
Write-Host "Installed $exe ($(& $exe version)). Run: limitd"
