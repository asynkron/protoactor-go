@echo off
setlocal
if not defined FAKTORIAL_WORKTREE_PATH set "FAKTORIAL_WORKTREE_PATH=."
if /i "%~1"=="quality" (
    go run ./internal/quality
) else if /i "%~1"=="coverage" (
    go run ./internal/quality -coverage
) else if /i "%~1"=="lint" (
    go run ./internal/quality -lint
) else if /i "%~1"=="worktree" (
    go -C "%FAKTORIAL_WORKTREE_PATH%" mod download
) else (
    make.exe %*
)
exit /b %errorlevel%
