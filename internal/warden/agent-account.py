#!/usr/bin/python3
"""Keep several saved sign-ins for an agent CLI and swap which one is live.

The CLIs sign in themselves and each writes one credential file set. This
helper copies that set aside under a name, and copies a saved set back, so one
environment can hold more than one sign-in per agent and switch between them.
It never reads the credentials: it moves whole files and compares digests.
"""
import errno
import fcntl
import hashlib
import json
import os
from pathlib import Path
import secrets
import shutil
import sys
import tempfile
import time

PRIVATE_DIR = 0o700
PRIVATE_FILE = 0o600
NAME_LIMIT = 40
ID_LENGTH = 8

# Where each agent's own CLI keeps the files it signs in to. "files" is every
# file the sign-in writes; the first one must exist for a sign-in to count.
# Paths are relative to the home directory and belong to the agent, not here,
# so a CLI that moves its credentials is corrected in this table alone.
PROVIDERS = {
    "codex": {"label": "Codex", "files": [".codex/auth.json"]},
    "gemini": {"label": "Gemini", "files": [".gemini/oauth_creds.json", ".gemini/google_accounts.json"]},
}

# A neutral directory: the environment does not learn the host product's name.
STORE = ".local/share/workbench/agent-accounts"


class HelperError(Exception):
    def __init__(self, code, detail=""):
        super().__init__(code)
        self.code, self.detail = code, detail


def home():
    return Path(os.environ.get("HOME") or Path.home())


def provider_spec(name):
    spec = PROVIDERS.get(name)
    if not spec:
        raise HelperError("unknown_provider", name)
    return spec


def store_dir(provider):
    return home() / STORE / provider


def live_paths(provider):
    return [home() / relative for relative in provider_spec(provider)["files"]]


def private_dir(path):
    path.mkdir(parents=True, exist_ok=True)
    try:
        path.chmod(PRIVATE_DIR)
    except OSError:
        pass
    return path


def digest(paths):
    """A stable digest of a file set, used only to tell two sets apart."""
    if not paths or not paths[0].is_file():
        return ""
    sha = hashlib.sha256()
    for path in paths:
        sha.update(path.name.encode())
        if path.is_file():
            sha.update(b"\x01")
            sha.update(path.read_bytes())
        else:
            sha.update(b"\x00")
    return sha.hexdigest()


def copy_private(source, target):
    private_dir(target.parent)
    handle, temporary = tempfile.mkstemp(dir=str(target.parent), prefix=".tmp-")
    try:
        with os.fdopen(handle, "wb") as out, source.open("rb") as src:
            shutil.copyfileobj(src, out)
            out.flush()
            os.fsync(out.fileno())
        os.chmod(temporary, PRIVATE_FILE)
        os.replace(temporary, target)
    except BaseException:
        with suppress_missing():
            os.unlink(temporary)
        raise


class suppress_missing:
    def __enter__(self):
        return self

    def __exit__(self, kind, value, traceback):
        return isinstance(value, OSError) and value.errno == errno.ENOENT


def read_index(provider):
    path = store_dir(provider) / "index.json"
    try:
        index = json.loads(path.read_text("utf-8"))
    except (OSError, ValueError):
        return {"version": 1, "accounts": []}
    if not isinstance(index, dict) or not isinstance(index.get("accounts"), list):
        return {"version": 1, "accounts": []}
    accounts = []
    for entry in index["accounts"]:
        if isinstance(entry, dict) and isinstance(entry.get("id"), str) and entry["id"]:
            accounts.append(entry)
    index["accounts"] = accounts
    index["version"] = 1
    return index


def write_index(provider, index):
    directory = private_dir(store_dir(provider))
    path = directory / "index.json"
    handle, temporary = tempfile.mkstemp(dir=str(directory), prefix=".tmp-")
    try:
        with os.fdopen(handle, "w", encoding="utf-8") as out:
            json.dump(index, out, ensure_ascii=False, sort_keys=True)
            out.write("\n")
            out.flush()
            os.fsync(out.fileno())
        os.chmod(temporary, PRIVATE_FILE)
        os.replace(temporary, path)
    except BaseException:
        with suppress_missing():
            os.unlink(temporary)
        raise


class Lock:
    """One writer per provider, so two workbench windows cannot interleave."""

    def __init__(self, provider):
        self.path = private_dir(store_dir(provider)) / ".lock"
        self.handle = None

    def __enter__(self):
        self.handle = os.open(str(self.path), os.O_RDWR | os.O_CREAT, PRIVATE_FILE)
        fcntl.flock(self.handle, fcntl.LOCK_EX)
        return self

    def __exit__(self, kind, value, traceback):
        if self.handle is not None:
            fcntl.flock(self.handle, fcntl.LOCK_UN)
            os.close(self.handle)
            self.handle = None
        return False


def clean_name(name):
    name = " ".join(str(name or "").split())
    if not name:
        raise HelperError("empty_name")
    if any(ord(character) < 0x20 or ord(character) == 0x7F for character in name):
        raise HelperError("invalid_name")
    if len(name) > NAME_LIMIT:
        raise HelperError("long_name", str(NAME_LIMIT))
    return name


def new_id(index):
    taken = {entry["id"] for entry in index["accounts"]}
    while True:
        candidate = secrets.token_hex(ID_LENGTH // 2)
        if candidate not in taken:
            return candidate


def find(index, account_id):
    for entry in index["accounts"]:
        if entry["id"] == account_id:
            return entry
    raise HelperError("unknown_account", account_id)


def saved_paths(provider, account_id):
    directory = store_dir(provider) / account_id
    return [directory / Path(relative).name for relative in provider_spec(provider)["files"]]


def describe(provider, index):
    live = digest(live_paths(provider))
    accounts = []
    for entry in index["accounts"]:
        stored = digest(saved_paths(provider, entry["id"]))
        accounts.append({
            "id": entry["id"],
            "name": entry.get("name", ""),
            "saved_at": int(entry.get("saved_at") or 0),
            # Active means the live files are byte for byte this saved set, so
            # the panel never claims a sign-in the CLI is not actually using.
            "active": bool(live) and stored == live,
        })
    accounts.sort(key=lambda entry: (entry["saved_at"], entry["id"]))
    return {
        "provider": provider,
        "label": provider_spec(provider)["label"],
        "live": bool(live),
        "live_saved": any(entry["active"] for entry in accounts),
        "accounts": accounts,
    }


def command_list(provider):
    return describe(provider, read_index(provider))


def command_all():
    """Every provider in one call, so the panel makes a single round trip."""
    return {"providers": [describe(name, read_index(name)) for name in sorted(PROVIDERS)]}


def command_save(provider, name, account_id=""):
    name = clean_name(name)
    sources = live_paths(provider)
    if not digest(sources):
        raise HelperError("no_live_sign_in", provider)
    with Lock(provider):
        index = read_index(provider)
        if account_id:
            entry = find(index, account_id)
            entry["name"] = name
        else:
            account_id = new_id(index)
            entry = {"id": account_id, "name": name}
            index["accounts"].append(entry)
        entry["saved_at"] = int(time.time())
        directory = private_dir(store_dir(provider) / account_id)
        for relative, source in zip(provider_spec(provider)["files"], sources):
            target = directory / Path(relative).name
            if source.is_file():
                copy_private(source, target)
            else:
                with suppress_missing():
                    target.unlink()
        write_index(provider, index)
        return {"saved": account_id, **describe(provider, index)}


def command_use(provider, account_id):
    with Lock(provider):
        index = read_index(provider)
        find(index, account_id)
        sources = saved_paths(provider, account_id)
        if not digest(sources):
            raise HelperError("empty_account", account_id)
        for relative, source in zip(provider_spec(provider)["files"], live_paths(provider)):
            stored = store_dir(provider) / account_id / Path(relative).name
            if stored.is_file():
                copy_private(stored, source)
            else:
                with suppress_missing():
                    source.unlink()
        write_index(provider, index)
        return {"used": account_id, **describe(provider, index)}


def command_rename(provider, account_id, name):
    name = clean_name(name)
    with Lock(provider):
        index = read_index(provider)
        find(index, account_id)["name"] = name
        write_index(provider, index)
        return {"renamed": account_id, **describe(provider, index)}


def command_delete(provider, account_id):
    """Drop the saved copy. The CLI's live sign-in is left exactly as it is."""
    with Lock(provider):
        index = read_index(provider)
        find(index, account_id)
        index["accounts"] = [entry for entry in index["accounts"] if entry["id"] != account_id]
        shutil.rmtree(store_dir(provider) / account_id, ignore_errors=True)
        write_index(provider, index)
        return {"deleted": account_id, **describe(provider, index)}


def run(argv):
    if not argv:
        raise HelperError("missing_command")
    command, rest = argv[0], argv[1:]
    table = {
        "list": (command_list, 1, 1),
        "save": (command_save, 2, 3),
        "use": (command_use, 2, 2),
        "rename": (command_rename, 3, 3),
        "delete": (command_delete, 2, 2),
        "all": (command_all, 0, 0),
    }
    if command not in table:
        raise HelperError("unknown_command", command)
    handler, least, most = table[command]
    if not least <= len(rest) <= most:
        raise HelperError("bad_arguments", command)
    if least >= 1:
        provider_spec(rest[0])
    return handler(*rest)


def main(argv):
    try:
        result = run(argv)
    except HelperError as failure:
        json.dump({"error": {"code": failure.code, "detail": failure.detail}}, sys.stdout, ensure_ascii=False)
        sys.stdout.write("\n")
        return 2
    except OSError as failure:
        # Never print the message of a failure that may carry a credential path
        # beyond the file name itself.
        json.dump({"error": {"code": "io_error", "detail": errno.errorcode.get(failure.errno, "")}}, sys.stdout, ensure_ascii=False)
        sys.stdout.write("\n")
        return 2
    json.dump(result, sys.stdout, ensure_ascii=False, sort_keys=True)
    sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
