#!/usr/bin/env bash
set -euo pipefail
warden_apt_get update
warden_apt_get install -y --no-install-recommends locales tzdata iproute2 iptables tigervnc-standalone-server openbox xdg-utils x11-xserver-utils tigervnc-tools novnc websockify fonts-noto-cjk fonts-noto-color-emoji python3-xlib xsettingsd
if ! id warden-browser >/dev/null 2>&1; then
  sudo useradd --create-home --shell /bin/bash warden-browser
fi
python3 - <<'WARDEN_BROWSER_ACCOUNT'
import os, pwd
account = pwd.getpwnam('warden-browser')
if account.pw_uid < 1000 or account.pw_uid == os.getuid() or account.pw_dir != '/home/warden-browser':
    raise SystemExit('The browser requires its own ordinary account and home directory.')
WARDEN_BROWSER_ACCOUNT
