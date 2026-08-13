# Build compiled demos into demo/bin for easycgi.
# Uses Go, rustc, and MSYS/MinGW gcc when available.
$ErrorActionPreference = "Stop"
$Root = $PSScriptRoot
$Bin = Join-Path $Root "bin"
New-Item -ItemType Directory -Force -Path $Bin | Out-Null

function Find-Exe([string[]]$candidates) {
    foreach ($c in $candidates) {
        if (Test-Path $c) { return $c }
        $cmd = Get-Command $c -EA SilentlyContinue
        if ($cmd) { return $cmd.Source }
    }
    return $null
}

Write-Host "==> Go binary"
$go = Find-Exe @("go")
if ($go) {
    Push-Location (Join-Path $Root "go")
    & go build -o (Join-Path $Bin "gohello.exe") .
    Pop-Location
    Write-Host "    bin/gohello.exe"
} else {
    Write-Host "    SKIP (go not found)"
}

Write-Host "==> Rust binary"
$rustc = Find-Exe @("rustc")
if ($rustc) {
    $out = Join-Path $Bin "rusthello.exe"
    & rustc (Join-Path $Root "rust\main.rs") -O -o $out
    Write-Host "    bin/rusthello.exe"
} else {
    Write-Host "    SKIP (rustc not found)"
}

Write-Host "==> C binary (MSYS/MinGW)"
# gcc needs its own bin dir on PATH for cc1/collect2 DLLs
foreach ($d in @("C:\msys64\ucrt64\bin", "C:\msys64\mingw64\bin", "C:\msys64\usr\bin")) {
    if (Test-Path $d) { $env:PATH = "$d;$env:PATH" }
}
$gcc = Find-Exe @(
    "C:\msys64\ucrt64\bin\gcc.exe",
    "C:\msys64\mingw64\bin\gcc.exe",
    "gcc"
)
if ($gcc) {
    $out = Join-Path $Bin "chello.exe"
    $src = Join-Path $Root "c\hello.c"
    & $gcc $src -O2 -o $out
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path $out)) {
        Write-Host "    FAIL gcc exit=$LASTEXITCODE"
    } else {
        Write-Host "    bin/chello.exe  (via $gcc)"
    }
} else {
    Write-Host "    SKIP (gcc not found)"
}

Write-Host ""
Write-Host "Done. Run:  .\demo\run.ps1"
Get-ChildItem $Bin -ErrorAction SilentlyContinue | ForEach-Object { "  $($_.Name)  $($_.Length) bytes" }
