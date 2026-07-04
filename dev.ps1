# LabProject Development Launcher (PowerShell)
# Starts both backend and frontend for local development.

param(
  [switch]$NoBuild,
  [switch]$Stop
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $Root

# ---- Helpers ----
function Write-Step($msg) {
  Write-Host "==> $msg" -ForegroundColor Cyan
}

function Check-Command($name, $checkCmd) {
  try {
    $null = Invoke-Expression $checkCmd 2>&1
    Write-Host "  [OK] $name" -ForegroundColor Green
    return $true
  } catch {
    Write-Host "  [SKIP] $name not found" -ForegroundColor Yellow
    return $false
  }
}

# ---- Stop existing ----
if ($Stop) {
  Write-Step "Stopping running processes..."
  Get-Process -Name "labproject" -ErrorAction SilentlyContinue | Stop-Process -Force
  Get-Process -Name "node" -ErrorAction SilentlyContinue | Where-Object { $_.CommandLine -like "*vite*" } | Stop-Process -Force
  Write-Host "  Stopped." -ForegroundColor Green
  exit 0
}

# ---- Prerequisites ----
Write-Step "Checking prerequisites..."
$hasGo = Check-Command "Go" "go version"
$hasNode = Check-Command "Node.js" "node --version"
$hasNpm = Check-Command "npm" "npm --version"

if (-not $hasGo -or -not $hasNode) {
  Write-Host "Please install Go (https://go.dev/dl/) and Node.js (https://nodejs.org/)." -ForegroundColor Red
  exit 1
}

# ---- Backend ----
Write-Step "Starting backend (Go)..."

if (-not $NoBuild) {
  Write-Host "  Building backend..." -ForegroundColor Gray
  Push-Location "$Root\backend"
  try {
    go build -o labproject.exe ./cmd/labproject/
  } finally {
    Pop-Location
  }
}

$backend = Start-Process -FilePath "$Root\backend\labproject.exe" -PassThru -WindowStyle Minimized

Write-Host "  Backend started (PID: $($backend.Id)) on http://localhost:8080" -ForegroundColor Green

# ---- Frontend ----
Write-Step "Starting frontend (Vite dev server)..."

Push-Location "$Root\frontend"
try {
  if (-not $NoBuild -and -not (Test-Path "node_modules")) {
    Write-Host "  Installing frontend dependencies..." -ForegroundColor Gray
    npm install
  }
  $frontend = Start-Process -FilePath "npx" -ArgumentList "vite","--host","0.0.0.0" -PassThru
} finally {
  Pop-Location
}

Write-Host "  Frontend started (PID: $($frontend.Id)) on http://localhost:5173" -ForegroundColor Green

# ---- Ready ----
Write-Host ""
Write-Host "===================================================" -ForegroundColor Green
Write-Host "  LabProject is running!" -ForegroundColor Green
Write-Host "  Frontend : http://localhost:5173" -ForegroundColor Green
Write-Host "  Backend  : http://localhost:8080" -ForegroundColor Green
Write-Host "  Backend PID: $($backend.Id)" -ForegroundColor Green
Write-Host "  Frontend PID: $($frontend.Id)" -ForegroundColor Green
Write-Host "===================================================" -ForegroundColor Green
Write-Host ""
Write-Host "Press Ctrl+C to stop all processes." -ForegroundColor Yellow

# ---- Cleanup on Ctrl+C ----
$cleanup = {
  Write-Host "`nShutting down..." -ForegroundColor Yellow
  if ($backend -and !$backend.HasExited) { $backend.Kill() }
  if ($frontend -and !$frontend.HasExited) { $frontend.Kill() }
  Write-Host "Stopped." -ForegroundColor Green
}

try {
  Wait-Process -Id $backend.Id, $frontend.Id
} finally {
  & $cleanup
}
