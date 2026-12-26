# Multi-repo task runner for the WoW Tools Forever ecosystem.
# Run `just --list` to see all available recipes.

set shell := ["bash", "-euo", "pipefail", "-c"]

wow_dir := env_var_or_default("WOW_FOREVER_DIR", "/mnt/c/Program Files (x86)/World of Warcraft/_forever_")

# List all available recipes
default:
    @just --list

# Fast iteration check (<5s): skips slow TestGolden and -race
check-fast:
    @echo "==> sim (vet + short tests)"
    cd sim && go vet ./... && python3 ../scripts/go_test_compact.py -short ./...
    @echo "==> app (vet + fast tests)"
    cd app && go vet ./... && python3 ../scripts/go_test_compact.py ./...
    @echo "==> renderer (syntax + tests)"
    cd app && find renderer -name '*.js' -print0 | xargs -0 -n1 node --check && node --test renderer.test.js
    @echo "==> mcp server & addon kit"
    uv run server/test_wow_mcp.py
    uv run scripts/addon_kit/test_addon_kit.py
    @echo "==> privacy"
    python3 scripts/privacy_check.py --all

# Full repository verification (matches CI: sim with -race -short and once in full, app with -race, renderer, MCP, privacy)
check:
    @echo "==> sim (vet + short tests with race + all tests)"
    cd sim && go vet ./... && go test -race -short -count=1 ./... && go test -count=1 ./...
    @echo "==> app (vet + race)"
    cd app && go vet ./... && go test -race -count=1 ./...
    @echo "==> renderer (syntax + tests)"
    cd app && find renderer -name '*.js' -print0 | xargs -0 -n1 node --check && node --test renderer.test.js
    @echo "==> mcp server & addon kit"
    uv run server/test_wow_mcp.py
    uv run scripts/addon_kit/test_addon_kit.py
    @echo "==> privacy"
    python3 scripts/privacy_check.py --all

# Run only the full bridge golden tests (skipped by check-fast)
check-golden:
    cd sim && go test -v -count=1 -run TestGolden ./bridge

# Run Lua addon test suites and privacy checks across companion addon repos
check-addons:
    @for repo in WoWToolsForever GoldPerHour Scoopify; do \
      dir="../$repo"; \
      if [ -f "$dir/tests/test_addon.py" ]; then \
        echo "==> addon: $repo"; \
        (cd "$dir" && uv run tests/test_addon.py); \
        python3 scripts/privacy_check.py --repo "$dir" --all; \
      fi; \
    done

# Full verification across wow + all companion addons + wow-ah-sync (if checked out)
check-all: check check-addons
    @if [ -d "../wow-ah-sync" ]; then \
      echo "==> wow-ah-sync"; \
      (cd ../wow-ah-sync && go vet ./... && go test -race -count=1 ./...); \
    fi

# Cross-compile Windows desktop app from source (dev mode)
build-win:
    cd app && bash ./build.sh --source

# Cross-compile Windows desktop app + NSIS installer
build-installer:
    cd app && bash ./build.sh --installer

# Build from source and launch Windows desktop app via PowerShell (WSL)
launch-win: build-win
    @exe_win="$(wslpath -w "$PWD/app/build/bin/WoW Tools Forever.exe")"; \
    echo "Launching: $exe_win"; \
    powershell.exe -NoProfile -Command "Start-Process -FilePath '$exe_win'"

# Run the wowdev diagnostic CLI (builds cached binary sim/wowdev automatically)
dev *ARGS:
    @if [ ! -x sim/wowdev ] || [ -n "$(find sim/cmd/wowdev sim/db2 sim/internal/sv sim/internal/i18n sim/engine sim/run sim/tools/upgrades -name '*.go' -newer sim/wowdev 2>/dev/null | head -n1)" ]; then \
      (cd sim && go build -o wowdev ./cmd/wowdev); \
    fi
    ./sim/wowdev {{ARGS}}

# Print compact symbol outline for Go/Lua/JS/Python files or directories
symbols *ARGS:
    python3 scripts/symbols.py {{ARGS}}

# Scan tracked files for private paths, account IDs, or secrets
privacy-check *ARGS:
    python3 scripts/privacy_check.py {{ARGS}}

# Check Lua formatting across companion addon repos (requires stylua)
lint-lua:
    @for repo in WoWToolsForever GoldPerHour Scoopify; do \
      if [ -d "../$repo" ]; then \
        echo "==> stylua check: $repo"; \
        stylua --check "../$repo" || true; \
      fi; \
    done

# Install shared pre-commit hook into wow and sibling public addon repos
install-hooks:
    @chmod +x scripts/hooks/pre-commit scripts/privacy_check.py scripts/symbols.py scripts/go_test_compact.py
    @for dir in . ../WoWToolsForever ../GoldPerHour ../Scoopify; do \
      if [ -d "$dir/.git/hooks" ]; then \
        ln -sf "$PWD/scripts/hooks/pre-commit" "$dir/.git/hooks/pre-commit"; \
        echo "Installed pre-commit hook in $dir"; \
      fi; \
    done
