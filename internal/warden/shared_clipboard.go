package warden

import _ "embed"

//go:embed shared-clipboard.py
var SharedClipboardHelper string

func sharedClipboardScript() string {
	return "sudo tee /usr/local/libexec/shared-clipboard >/dev/null <<'WARDEN_SHARED_CLIPBOARD'\n" + SharedClipboardHelper + "\nWARDEN_SHARED_CLIPBOARD\nsudo chmod 0755 /usr/local/libexec/shared-clipboard\n"
}
