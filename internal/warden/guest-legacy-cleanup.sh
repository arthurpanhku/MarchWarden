# Remove what earlier versions installed under their former names. It runs
# from the session that applies the components, after the current services
# started, and is never installed. Processes started before the update (an
# open Claude Desktop, workbench terminals, Claude sessions) may still run the
# former programs; until none of them is left, each former program forwards to
# its current replacement and the former files stay. Only exact, known paths
# are touched; user data is never removed here.
legacy_programs='
/usr/local/bin/warden-claude-account /usr/local/libexec/claude-account
/usr/local/lib/warden-claude-bin/claude /usr/local/libexec/claude-wrapper/claude
/usr/local/bin/warden-claude-session /usr/local/libexec/claude-desktop-session
/usr/local/bin/warden-claude-open /usr/local/libexec/claude-desktop-open
/usr/local/bin/warden-claude-start /usr/local/libexec/claude-desktop-start
/usr/local/bin/warden-desktop-files /usr/local/libexec/desktop-files
/usr/local/bin/warden-display-governor /usr/local/libexec/display-governor
/usr/local/bin/warden-editor-migrate /usr/local/libexec/editor-migrate
/usr/local/bin/warden-editor-start /usr/local/libexec/editor-start
/usr/local/bin/warden-image-input /usr/local/libexec/image-input
/usr/local/bin/warden-input-session /usr/local/libexec/input-session
/usr/local/bin/warden-log-run /usr/local/libexec/service-log
/usr/local/bin/warden-memory-start /usr/local/libexec/memory-reserve
/usr/local/bin/warden-native-input /usr/local/libexec/native-input
/usr/local/bin/warden-save-download /usr/local/libexec/save-download
/usr/local/bin/warden-shared-clipboard /usr/local/libexec/shared-clipboard
/usr/local/bin/warden-apply-theme /usr/local/libexec/apply-theme
/usr/local/bin/warden-audio-input /usr/local/libexec/audio-input
/usr/local/bin/warden-audio-start /usr/local/libexec/audio-start
/usr/local/bin/warden-open /usr/local/bin/xdg-open
'
legacy_files='
/usr/local/lib/warden-browser-agent.mjs
/usr/local/lib/warden-wait-services.py
/usr/local/lib/warden-desktop-downloads.py
/usr/local/share/warden-webvnc
'
legacy_directories='
/usr/local/lib/warden-claude-bin
/usr/local/lib/warden-phone-desktop
'
# Login shells load the current profile script, installed above, which zsh
# now also names; drop only the exact line earlier versions appended.
if [ -f /etc/zsh/zshenv ] && grep -qx '\. /etc/profile\.d/warden\.sh' /etc/zsh/zshenv; then
  sudo sed -i '/^\. \/etc\/profile\.d\/warden\.sh$/d' /etc/zsh/zshenv
fi
sudo rm -f /etc/profile.d/warden.sh /etc/chromium/policies/managed/warden-password-vault.json
# The browser account's services were restarted with the current programs and
# rules; the work account keeps its own administrator rights.
for former in /etc/sudoers.d/warden-claude-desktop /etc/sudoers.d/warden-download /etc/sudoers.d/warden-editor /etc/sudoers.d/warden-input /etc/sudoers.d/warden-phone-desktop; do
  sudo rm -f -- "$former"
done
# A process started before the update still carries one of the former
# locations in its environment or command line. The session applying the
# components is excluded: it inherits the login environment of the time. A
# process that only waits for it may keep the former files until the next
# start of the environment, which removes them.
legacy_running() {
  sudo python3 -I - <<'LEGACY_RUNNING'
import os, sys
tokens = (b'/usr/local/bin/warden-', b'/usr/local/lib/warden-', b'=/run/warden-', b'unix:/run/warden-', b'LOG_NAMESPACE=warden\0', b'WARDEN_WORKBENCH=')
own = set()
pid = os.getpid()
while pid > 1:
    own.add(pid)
    try:
        with open(f'/proc/{pid}/stat', 'rb') as f:
            pid = int(f.read().rsplit(b')', 1)[1].split()[1])
    except (OSError, ValueError, IndexError):
        break
for entry in os.listdir('/proc'):
    if not entry.isdigit() or int(entry) in own:
        continue
    try:
        with open(f'/proc/{entry}/environ', 'rb') as f:
            data = f.read() + b'\0'
        with open(f'/proc/{entry}/cmdline', 'rb') as f:
            data += f.read()
    except OSError:
        continue
    if any(token in data for token in tokens):
        sys.exit(0)
sys.exit(1)
LEGACY_RUNNING
}
# Claude Desktop opened before the update keeps its former unit until it is
# closed; the migration pointed the current names at it meanwhile.
if ! systemctl is-active --quiet warden-claude-desktop.service; then
  if [ "$(readlink /etc/systemd/system/desktop-session.service 2>/dev/null)" = warden-claude-desktop.service ]; then
    sudo rm -f /etc/systemd/system/desktop-session.service
  fi
  if [ "$(readlink /run/desktop-session 2>/dev/null)" = /run/warden-desktop ]; then
    sudo rm -f /run/desktop-session
  fi
  if [ -e /etc/systemd/system/warden-claude-desktop.service ]; then
    sudo rm -f /etc/systemd/system/warden-claude-desktop.service
  fi
  sudo systemctl daemon-reload
fi
if legacy_running; then
  # Programs started before the update read the former variable names.
  printf '%s\n' "$legacy_programs" | while read -r former current; do
    [ -n "$former" ] || continue
    # Forward only to a real, current program; never to itself or a link.
    if [ -e "$former" ] && [ -f "$current" ] && [ ! -L "$current" ] && [ -x "$current" ]; then
      printf '%s\n' '#!/bin/sh' \
        '[ -z "${WARDEN_CLAUDE_ACCOUNT_ID:-}" ] || export ACCOUNT_PROFILE_ID="$WARDEN_CLAUDE_ACCOUNT_ID"' \
        '[ -z "${WARDEN_CLAUDE_SUBJECT:-}" ] || export ACCOUNT_SUBJECT="$WARDEN_CLAUDE_SUBJECT"' \
        '[ -z "${WARDEN_CLAUDE_LOGIN:-}" ] || export LOGIN_ID="$WARDEN_CLAUDE_LOGIN"' \
        'unset WARDEN_CLAUDE_ACCOUNT_ID WARDEN_CLAUDE_SUBJECT WARDEN_CLAUDE_LOGIN WARDEN_WORKBENCH' \
        "exec $current \"\$@\"" | sudo tee "$former.new" >/dev/null
      sudo chmod 0755 "$former.new"
      sudo mv -f "$former.new" "$former"
    fi
  done
  # Their audio clients still name the former socket directory.
  if [ ! -e /run/warden-audio ] && [ -d /run/audio-output ]; then
    sudo ln -s /run/audio-output /run/warden-audio
  fi
else
  printf '%s\n' "$legacy_programs" | while read -r former _; do
    [ -n "$former" ] || continue
    sudo rm -f -- "$former"
  done
  printf '%s\n' "$legacy_files" | while read -r former; do
    [ -n "$former" ] || continue
    sudo rm -f -- "$former"
  done
  printf '%s\n' "$legacy_directories" | while read -r former; do
    [ -n "$former" ] || continue
    sudo rm -rf --one-file-system -- "$former"
  done
  if [ -L /run/warden-audio ]; then sudo rm -f /run/warden-audio; fi
  # Sockets and display settings of the former input and display helpers.
  sudo rm -rf --one-file-system /home/warden-browser/.cache/warden-display /home/warden-browser/.cache/warden-input /home/warden/.cache/warden-input
  # The former journal namespace's settings; its entries stay until they expire.
  sudo rm -rf --one-file-system /etc/systemd/journald@warden.conf.d
  # The audio group of earlier versions has no members left that need it.
  if getent group warden-audio >/dev/null; then sudo groupdel warden-audio 2>/dev/null || true; fi
fi
