@echo off
setlocal
pushd "%~dp0.." || exit /b 1

git config --file ".gitmodules" --list >nul
if errorlevel 1 goto :failed

for /f "tokens=1,*" %%A in ('git config --file ".gitmodules" --get-regexp "^submodule\..*\.path$"') do (
    call :pull "%%A" "%%B"
    if errorlevel 1 goto :failed
)

echo All submodules pulled successfully.
popd
exit /b 0

:pull
set "branch="
set "key=%~1"
set "key=%key:~0,-5%.branch"
for /f "delims=" %%B in ('git config --file ".gitmodules" --get "%key%"') do set "branch=%%B"
if not defined branch (
    echo ERROR: No branch configured for %~2 in .gitmodules. 1>&2
    exit /b 1
)
if not exist "%~2\.git" (
    echo ERROR: %~2 is not initialised. Run git submodule update --init first. 1>&2
    exit /b 1
)
echo.
echo [%~2] git pull --ff-only origin "%branch%"
git -C "%~2" pull --ff-only origin "%branch%"
exit /b %errorlevel%

:failed
echo ERROR: Stopping; submodules were not all updated. 1>&2
popd
exit /b 1
