#!/usr/bin/env bash
# Builds the Windows app from app/: build/bin/WoW Tools Forever.exe (the window and, as `bridge <command>`,
# every calculation of sim/), and with --installer also build/bin/WoW-Tools-Forever-Setup-<version>.exe.
# Runs in Git Bash on Windows and in WSL or Linux (cross-compiled; Wails needs no cgo on Windows). The
# installer needs makensis (NSIS 3): on Windows from https://nsis.sourceforge.io or `choco install nsis`, in
# WSL `sudo apt install nsis`.
#
#   ./build.sh               the exe as the installer ships it (-X main.packaged=1: it looks for its data next
#                            to itself and updates itself)
#   ./build.sh --source      an exe that behaves like a start from source: it finds the checkout above it
#   ./build.sh --installer   the exe and the installer
#
# The two steps a signed release adds (release.yml; see docs/code-signing.md):
#   ./build.sh --uninstaller-stub   the exe and build/bin/uninstaller-stub.exe, which writes Uninstall.exe
#                                   next to itself when run on Windows
#   ./build.sh --signed-installer   the installer from build/signed/ (the signed exe and Uninstall.exe);
#                                   nothing is rebuilt, so the signatures stay
set -euo pipefail
cd "$(dirname "$0")"

version=$(tr -d '[:space:]' < VERSION)
mode=packaged
installer=false
stub=false
signed=false
for arg in "$@"; do
  case "$arg" in
    --source) mode=source ;;
    --installer) installer=true ;;
    --uninstaller-stub) stub=true ;;
    --signed-installer) installer=true; signed=true ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

find_makensis() {
  makensis=$(command -v makensis || true)
  for candidate in "/c/Program Files (x86)/NSIS/makensis.exe" "/c/Program Files/NSIS/makensis.exe"; do
    [ -z "$makensis" ] && [ -x "$candidate" ] && makensis=$candidate
  done
  if [ -z "$makensis" ]; then
    echo "makensis not found: install NSIS 3" >&2
    exit 1
  fi
}

nsis_flags=()
if [ "$signed" = true ]; then
  for file in "build/signed/WoW Tools Forever.exe" build/signed/Uninstall.exe; do
    [ -f "$file" ] || { echo "$file is missing" >&2; exit 1; }
  done
  [ -f build/icon.ico ] || go run ./build/winres -version "$version"
  nsis_flags=(-DSIGNED)
else
  go run ./build/winres -version "$version"
  ldflags="-H windowsgui -s -w"
  [ "$mode" = packaged ] && ldflags="$ldflags -X main.packaged=1"
  mkdir -p build/bin
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags desktop,production -trimpath -ldflags "$ldflags" \
    -o "build/bin/WoW Tools Forever.exe" .
  echo "built build/bin/WoW Tools Forever.exe ($version, $mode)"
fi

if [ "$stub" = true ]; then
  find_makensis
  "$makensis" -V2 -DVERSION="$version" -DUNINSTALLER_STUB installer/installer.nsi
  echo "built build/bin/uninstaller-stub.exe"
fi

if [ "$installer" = true ]; then
  find_makensis
  mkdir -p build/bin
  "$makensis" -V2 -DVERSION="$version" ${nsis_flags[@]+"${nsis_flags[@]}"} installer/installer.nsi
  echo "built build/bin/WoW-Tools-Forever-Setup-$version.exe"
fi
