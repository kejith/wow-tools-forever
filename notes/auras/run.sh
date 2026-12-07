#!/bin/bash
# Builds the import string; run in WSL (uv is on the login shell's PATH).
set -e
S="$(cd "$(dirname "$0")" && pwd)"
A="/mnt/c/Program Files (x86)/World of Warcraft/_forever_/Interface/AddOns/ForeverAuras"
cd "$S"
uv run -q build.py "$A" "${1:-hud.lua}" "$S/${2:-hud-import.txt}"
