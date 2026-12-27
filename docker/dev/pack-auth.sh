#!/usr/bin/env bash
# Writes the logins and CLI settings of this container into the encrypted auth bundle. Run it inside the
# development container (`pack-auth`) after logging in or changing settings. See docs/dev-container.md.
set -euo pipefail

bundle=${DEV_AUTH_BUNDLE:-/auth/auth-bundle.tar.age}

# Relative to $HOME. What does not exist is left out.
paths=(
  secrets.env
  .gitconfig
  .config/gh/hosts.yml
  .config/gh/config.yml
  .claude/.credentials.json
  .claude/settings.json
  .claude.json
  .codex/auth.json
  .codex/config.toml
  .local/share/opencode/auth.json
  .config/opencode/opencode.json
  .gemini
  .local/share/keyrings
)
present=()
for path in "${paths[@]}"; do
  [ -e "$HOME/$path" ] && present+=("$path")
done
if [ ${#present[@]} -eq 0 ]; then
  echo "pack-auth: no logins or settings found in $HOME" >&2
  exit 1
fi

[ -w "$(dirname "$bundle")" ] || { echo "pack-auth: $(dirname "$bundle") is not writable (see DEV_UID)" >&2; exit 1; }
part="$bundle.part"
trap 'rm -f "$part"' EXIT
umask 077

echo "pack-auth: packing ${present[*]}" >&2
echo "pack-auth: enter the master password twice (the same one as before, unless you want to change it)" >&2
# Fixed order, owner and time: the same files give the same archive. History, logs and caches stay out.
tar -C "$HOME" --sort=name --owner=0 --group=0 --numeric-owner --mtime='UTC 2026-01-01' \
  --exclude=.gemini/tmp --exclude=.gemini/history \
  --exclude=.gemini/antigravity-cli/brain --exclude=.gemini/antigravity-cli/conversations \
  --exclude=.gemini/antigravity-cli/log --exclude=.gemini/antigravity-cli/logs \
  --exclude=.gemini/antigravity-cli/cache --exclude=.gemini/antigravity-cli/scratch \
  --exclude=.gemini/antigravity-cli/worktrees --exclude=.gemini/antigravity-cli/bin \
  -cf - "${present[@]}" | age --passphrase --output "$part"
mv "$part" "$bundle"
echo "pack-auth: wrote $bundle" >&2
