# Convenience wrapper — plain `easycgi ./demo` also works (auto-discovers MSYS tools).
$ErrorActionPreference = "Stop"
$Root = $PSScriptRoot
$Repo = Split-Path $Root -Parent

$easycgi = Join-Path $Repo "easycgi.exe"
if (-not (Test-Path $easycgi)) {
    Write-Host "Building easycgi.exe…"
    Push-Location $Repo
    go build -o easycgi.exe .
    Pop-Location
}

if (-not (Test-Path (Join-Path $Root "bin\gohello.exe"))) {
    Write-Host "Compiled demos missing — running build.ps1…"
    & (Join-Path $Root "build.ps1")
}

$addr = if ($args.Count -gt 0) { $args[0] } else { "127.0.0.1:8080" }
Write-Host "Serving $Root"
Write-Host "  easycgi -addr $addr -debug -sqlite=off $Root"
Write-Host "Hub: http://$addr/"
Write-Host ""

& $easycgi -addr $addr -debug -sqlite=off -root $Root
