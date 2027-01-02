#!/bin/bash -l
# Starts Claude Remote Control for this repo in a tmux session (if it is not running yet) and
# keeps this process alive as long as that session exists, so WSL does not shut the distro down.
#
# From Windows (PowerShell), visible:  wsl.exe -d <distro> -- bash -l <repo>/scripts/wsl-remote-control.sh
# Look at it / answer prompts:          wsl.exe -d <distro> -- tmux attach -t wow-rc   (detach: Ctrl+B, D)
# Stop:                                 wsl.exe -d <distro> -- tmux kill-session -t wow-rc
set -u
REPO="$(cd "$(dirname "$0")/.." && pwd)"
SESSION="${WOW_RC_SESSION:-wow-rc}"
NAME="${WOW_RC_NAME:-WoW Forever ($(hostname -s))}"
MODE="${WOW_RC_PERMISSION_MODE:-auto}"

if ! tmux has-session -t "$SESSION" 2>/dev/null; then
  tmux new-session -d -s "$SESSION" -x 200 -y 50 -c "$REPO" \
    "claude remote-control --name '$NAME' --permission-mode $MODE --no-create-session-in-dir; echo 'remote-control ended'; sleep 600"
  echo "Remote Control started in tmux session $SESSION ($REPO)."
fi
while tmux has-session -t "$SESSION" 2>/dev/null; do sleep 60; done
