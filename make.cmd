@echo off
if /i "%~1"=="quality" (
    go run ./internal/quality
) else (
    make.exe %*
)
exit /b %errorlevel%
