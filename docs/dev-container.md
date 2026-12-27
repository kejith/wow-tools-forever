# Development container

A reproducible environment for this repository and the addons
[WoWToolsForever](https://github.com/kejith/WoWToolsForever) and [GoldPerHour](https://github.com/kejith/GoldPerHour):
Go, Node, NSIS, Python with uv, Lua 5.1 with luacheck, `just`, `git`, `gh`, `age`, and the agent CLIs Claude Code
(`claude`), Antigravity (`agy`), Codex (`codex`) and OpenCode (`opencode`).

It needs Docker with Compose on Linux or WSL.

```bash
git clone https://github.com/kejith/wow-tools-forever
cd wow-tools-forever
docker compose build dev        # once, and to get newer versions of the CLIs (add --no-cache)
docker compose run --rm dev     # asks for the master password if there is an auth bundle
```

The checkout is mounted at `/workspace/wow-tools-forever`. Missing addon checkouts are cloned next to it on start
(`/workspace/WoWToolsForever`, `/workspace/GoldPerHour`) and stay in the Docker volume `wow-dev_workspace`;
`WOWTOOLSFOREVER_ADDON_DIR` and `GOLDPERHOUR_ADDON_DIR` point at them. Build caches are kept in the volume
`wow-dev_cache`.

If your user id is not 1000, set `DEV_UID` and `DEV_GID` (`id -u`, `id -g`), for example in a `.env` file.

## Logins: the auth bundle

All logins and CLI settings travel as one file, `auth-bundle.tar.age`, encrypted with one master password
([age](https://age-encryption.org), passphrase mode).

**Keep the bundle private. Never commit it.** This repository is public: anyone could copy an encrypted bundle and
try passwords against it offline, for as long as they like, and it holds every token. The file is ignored by git
and left out of the image. Keep it in a private folder outside the checkout and point `DEV_AUTH_DIR` at it:

```bash
export DEV_AUTH_DIR="$HOME/private/wow-dev-auth"     # create it first; a .env file works as well
docker compose run --rm dev
```

Without `DEV_AUTH_DIR` the folder is `docker/dev/`. Move the bundle to a new machine by a private channel
(a password manager attachment, an encrypted drive, a private repository).

### First setup

1. `docker compose run --rm dev` with no bundle yet. `BROWSER=echo` is set, so logins print their address.
2. Log in: `gh auth login`, `claude`, `agy`, `codex login`, `opencode auth login`. Put API keys and, if you want,
   `GH_TOKEN=...` into `~/secrets.env`.
3. Run `pack-auth`. It asks for the master password twice. Use a long, random one.

After a later login or a change of settings, run `pack-auth` again with the same password. Some logins rotate
their refresh token while you work; pack before you leave the container, or the bundle keeps the old one.

The bundle holds, as far as they exist: `secrets.env`, `.gitconfig`, `.config/gh/hosts.yml` and `config.yml`,
`.claude/.credentials.json` and `settings.json`, `.claude.json`, `.codex/auth.json` and `config.toml`, OpenCode's
`auth.json` and `opencode.json`, `.gemini/` without history and caches, and `.local/share/keyrings/`. The archive
inside is built the same way every time (fixed order, owner and file times); the encrypted file differs on every run.

### What happens at start

The home folder `/home/dev` and `/tmp` are RAM disks (`tmpfs`). The entrypoint refuses to decrypt if the home
folder is not one, pipes `age` straight into `tar`, exports `secrets.env` and runs `gh auth setup-git`. Nothing
decrypted is written to a disk of the host (the host may still swap memory out). Stopping the container discards
everything. Without a terminal (`run -T`) the container starts without logins.

Whether a CLI accepts a login copied from another machine is up to that CLI and its provider. Antigravity may keep
its login in a system keyring, which this container does not run; then log in once per container, or use an API key.

## Checks

```bash
just check                          # everything CI runs on Linux
cd app && ./build.sh --installer    # the Windows installer (cross-compiled; running it needs Windows)
python3 docker/dev/test_env.py      # on the host: the auth bundle round trip with made-up logins
```
