# Portable development environment for WoW Tools Forever and its two addons. See docs/dev-container.md.
# No login and no secret is part of this image: the encrypted bundle is read at container start from /auth.
FROM golang:1.27-trixie AS go
FROM ghcr.io/astral-sh/uv:latest AS uv

FROM node:22-trixie-slim

ARG DEV_UID=1000
ARG DEV_GID=1000

RUN apt-get update && apt-get install -y --no-install-recommends \
      age bash build-essential ca-certificates curl git gh jq just less lua5.1 lua-check nsis openssh-client \
      python3 ripgrep unzip zip \
  && rm -rf /var/lib/apt/lists/*

COPY --from=go /usr/local/go /usr/local/go
COPY --from=uv /uv /uvx /usr/local/bin/

# The agent CLIs, system wide: the home folder is a RAM disk at run time and would hide anything installed there.
RUN npm install -g @anthropic-ai/claude-code @openai/codex opencode-ai && npm cache clean --force
# Antigravity has no package; its installer verifies the SHA-512 of the binary it downloads.
RUN curl -fsSL https://antigravity.google/cli/install.sh -o /tmp/agy-install.sh \
  && HOME=/tmp/agy-home bash /tmp/agy-install.sh --dir /usr/local/bin \
  && rm -rf /tmp/agy-install.sh /tmp/agy-home

# The base image's user "node" becomes "dev".
RUN groupmod -o -g "$DEV_GID" -n dev node \
  && usermod -o -u "$DEV_UID" -l dev -d /home/dev -m node \
  && mkdir -p /workspace /var/cache/dev /auth \
  && chown "$DEV_UID:$DEV_GID" /workspace /var/cache/dev /auth

COPY entrypoint.sh /usr/local/bin/dev-entrypoint
COPY pack-auth.sh /usr/local/bin/pack-auth
RUN chmod 0755 /usr/local/bin/dev-entrypoint /usr/local/bin/pack-auth

ENV PATH=/usr/local/go/bin:/var/cache/dev/go/bin:$PATH \
    GOPATH=/var/cache/dev/go \
    GOCACHE=/var/cache/dev/go-build \
    npm_config_cache=/var/cache/dev/npm \
    UV_CACHE_DIR=/var/cache/dev/uv \
    UV_PYTHON_INSTALL_DIR=/var/cache/dev/uv-python \
    DISABLE_AUTOUPDATER=1 \
    WOWTOOLSFOREVER_ADDON_DIR=/workspace/WoWToolsForever \
    GOLDPERHOUR_ADDON_DIR=/workspace/GoldPerHour

USER dev
WORKDIR /workspace/wow-tools-forever
ENTRYPOINT ["dev-entrypoint"]
CMD ["bash"]
