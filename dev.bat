@echo off
REM LabProject Development Launcher (Batch)
REM Starts both backend and frontend for local development.

set ROOT=%~dp0
cd /d %ROOT%

echo ===================================================
echo   LabProject Development Launcher
echo ===================================================

REM ---- Backend ----
echo [1/2] Starting backend...
cd backend
start "LabProject Backend" /MIN cmd /c "go run ./cmd/labproject/ 2>&1"
cd ..

REM ---- Frontend ----
echo [2/2] Starting frontend...
cd frontend
if not exist "node_modules" (
    echo   Installing frontend dependencies...
    call npm install
)
start "LabProject Frontend" cmd /c "npx vite --host 0.0.0.0"
cd ..

echo.
echo ===================================================
echo   Backend  : http://localhost:8080
echo   Frontend : http://localhost:5173
echo ===================================================
echo.
echo Close the two terminal windows to stop the servers.
pause
