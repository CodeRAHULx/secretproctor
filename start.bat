@echo off
title SecureMeet Go API
cd /d "%~dp0"
go run ./backend/cmd/server
pause
