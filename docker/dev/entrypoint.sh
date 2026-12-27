#!/usr/bin/env bash
# Start of the development container: unlock the auth bundle into the RAM disk at $HOME, set up git and the
# addon checkouts, then run the given command. See docs/dev-container.md.
set -euo pipefail

bundle=${DEV_AUTH_BUNDLE:-/auth/auth-bundle.tar.age}
workspace=${DEV_WORKSPACE:-/workspace}

say() { printf 'dev: %s\n' "$*" >&2; }

# Nothing is decrypted onto a disk.
if [ "$(stat -f -c %T "$HOME")" != tmpfs ]; then
  say "$HOME is not a RAM disk (tmpfs): start the container with docker compose."
  exit 1
fi
umask 077

unlock() {
  local attempt
  for attempt in 1 2 3; do
    # age asks for the passphrase on the terminal; the plain archive only ever exists in the pipe.
    if age -d "$bundle" | tar -xf - -C "$HOME" --no-same-owner; then
      say "logins unlocked"
      return 0
    fi
    say "could not unlock the bundle (attempt $attempt of 3)"
  done
  return 1
}

if [ -f "$bundle" ]; then
  if [ -t 0 ]; then
    unlock || exit 1
  else
    say "no terminal to ask for the password: starting without logins"
  fi
else
  # Logins done in this container print their address instead of looking for a browser.
  export BROWSER=echo
  say "no auth bundle at $bundle: log in by hand, then run pack-auth (docs/dev-container.md)"
fi

# Codex keeps its login in a file, so that pack-auth can pick it up.
if [ ! -e "$HOME/.codex/config.toml" ]; then
  mkdir -p "$HOME/.codex"
  echo 'cli_auth_credentials_store = "file"' > "$HOME/.codex/config.toml"
fi

if [ -f "$HOME/secrets.env" ]; then
  set -a
  # shellcheck source=/dev/null
  . "$HOME/secrets.env"
  set +a
fi
# Further shells in the same container (docker compose exec) get the same variables.
cat > "$HOME/.bashrc" <<'RC'
if [ -f "$HOME/secrets.env" ]; then set -a; . "$HOME/secrets.env"; set +a; fi
RC

logged_in=false
if gh auth status >/dev/null 2>&1; then
  logged_in=true
  gh auth setup-git || say "gh auth setup-git failed"
fi

# The addons are public, so they can be cloned without a login too.
if [ -z "${DEV_SKIP_CLONE:-}" ]; then
  for repo in WoWToolsForever GoldPerHour; do
    [ -e "$workspace/$repo/.git" ] && continue
    if [ "$logged_in" = true ]; then
      gh repo clone "kejith/$repo" "$workspace/$repo" || say "could not clone $repo"
    else
      git clone -q "https://github.com/kejith/$repo.git" "$workspace/$repo" || say "could not clone $repo"
    fi
  done
fi

umask 022
exec "$@"
