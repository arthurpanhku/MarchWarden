import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

sys.dont_write_bytecode = True
source = Path(__file__).with_name("agent-account.py")
spec = importlib.util.spec_from_file_location("agent_account", source)
helper = importlib.util.module_from_spec(spec)
spec.loader.exec_module(helper)


class AgentAccountTest(unittest.TestCase):
    def setUp(self):
        self.root = tempfile.TemporaryDirectory()
        self.home = Path(self.root.name)
        self.previous = os.environ.get("HOME")
        os.environ["HOME"] = str(self.home)
        self.addCleanup(self.restore)

    def restore(self):
        if self.previous is None:
            os.environ.pop("HOME", None)
        else:
            os.environ["HOME"] = self.previous
        self.root.cleanup()

    def sign_in(self, provider="codex", token="first"):
        """Stand in for the agent's own CLI writing its credential files."""
        for relative in helper.PROVIDERS[provider]["files"]:
            path = self.home / relative
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(json.dumps({"token": token, "file": Path(relative).name}), encoding="utf-8")

    def live(self, provider="codex"):
        return json.loads((self.home / helper.PROVIDERS[provider]["files"][0]).read_text(encoding="utf-8"))

    def names(self, listing):
        return [(entry["name"], entry["active"]) for entry in listing["accounts"]]

    def test_listing_an_untouched_environment_reports_no_sign_in(self):
        listing = helper.run(["list", "codex"])
        self.assertEqual(listing["accounts"], [])
        self.assertFalse(listing["live"])
        self.assertFalse(listing["live_saved"])

    def test_saving_requires_a_sign_in_to_copy(self):
        with self.assertRaises(helper.HelperError) as failure:
            helper.run(["save", "codex", "Work"])
        self.assertEqual(failure.exception.code, "no_live_sign_in")

    def test_a_saved_sign_in_is_the_active_one(self):
        self.sign_in()
        saved = helper.run(["save", "codex", "Work"])
        self.assertEqual(self.names(saved), [("Work", True)])
        self.assertTrue(saved["live_saved"])
        self.assertEqual(helper.run(["list", "codex"])["accounts"][0]["id"], saved["saved"])

    def test_switching_restores_the_files_of_the_chosen_sign_in(self):
        self.sign_in(token="work")
        work = helper.run(["save", "codex", "Work"])["saved"]
        self.sign_in(token="personal")
        personal = helper.run(["save", "codex", "Personal"])["saved"]
        self.assertEqual(self.live()["token"], "personal")

        listing = helper.run(["use", "codex", work])
        self.assertEqual(self.live()["token"], "work")
        self.assertEqual(sorted(self.names(listing)), [("Personal", False), ("Work", True)])

        helper.run(["use", "codex", personal])
        self.assertEqual(self.live()["token"], "personal")

    def test_every_file_of_a_set_travels_together(self):
        self.sign_in("gemini", token="work")
        work = helper.run(["save", "gemini", "Work"])["saved"]
        self.sign_in("gemini", token="personal")
        helper.run(["save", "gemini", "Personal"])
        helper.run(["use", "gemini", work])
        for relative in helper.PROVIDERS["gemini"]["files"]:
            self.assertEqual(json.loads((self.home / relative).read_text(encoding="utf-8"))["token"], "work")

    def test_a_set_saved_without_an_optional_file_removes_it_on_use(self):
        self.sign_in("gemini")
        (self.home / helper.PROVIDERS["gemini"]["files"][1]).unlink()
        partial = helper.run(["save", "gemini", "Partial"])["saved"]
        self.sign_in("gemini", token="later")
        helper.run(["use", "gemini", partial])
        self.assertFalse((self.home / helper.PROVIDERS["gemini"]["files"][1]).exists())

    def test_a_sign_in_that_matches_nothing_saved_is_reported_unsaved(self):
        self.sign_in(token="work")
        helper.run(["save", "codex", "Work"])
        self.sign_in(token="signed-in-again")
        listing = helper.run(["list", "codex"])
        self.assertTrue(listing["live"])
        self.assertFalse(listing["live_saved"])
        self.assertEqual(self.names(listing), [("Work", False)])

    def test_saving_onto_an_existing_entry_refreshes_it(self):
        self.sign_in(token="work")
        work = helper.run(["save", "codex", "Work"])["saved"]
        self.sign_in(token="work-again")
        listing = helper.run(["save", "codex", "Work", work])
        self.assertEqual(listing["saved"], work)
        self.assertEqual(self.names(listing), [("Work", True)])
        helper.run(["use", "codex", work])
        self.assertEqual(self.live()["token"], "work-again")

    def test_renaming_keeps_the_files(self):
        self.sign_in(token="work")
        work = helper.run(["save", "codex", "Work"])["saved"]
        listing = helper.run(["rename", "codex", work, "  Day   job  "])
        self.assertEqual(self.names(listing), [("Day job", True)])
        helper.run(["use", "codex", work])
        self.assertEqual(self.live()["token"], "work")

    def test_deleting_drops_the_copy_and_leaves_the_live_sign_in(self):
        self.sign_in(token="work")
        work = helper.run(["save", "codex", "Work"])["saved"]
        listing = helper.run(["delete", "codex", work])
        self.assertEqual(listing["accounts"], [])
        self.assertTrue(listing["live"])
        self.assertFalse(listing["live_saved"])
        self.assertEqual(self.live()["token"], "work")
        self.assertFalse((self.home / helper.STORE / "codex" / work).exists())

    def test_names_are_checked(self):
        self.sign_in()
        for name, code in [("", "empty_name"), ("   ", "empty_name"), ("a\u0007b", "invalid_name"), ("x" * 41, "long_name")]:
            with self.assertRaises(helper.HelperError) as failure:
                helper.run(["save", "codex", name])
            self.assertEqual(failure.exception.code, code)

    def test_unknown_provider_account_and_command_are_refused(self):
        for argv, code in [
            (["list", "openai"], "unknown_provider"),
            (["use", "codex", "nope"], "unknown_account"),
            (["rename", "codex", "nope", "Name"], "unknown_account"),
            (["delete", "codex", "nope"], "unknown_account"),
            (["dance", "codex"], "unknown_command"),
            (["list"], "bad_arguments"),
            ([], "missing_command"),
        ]:
            with self.assertRaises(helper.HelperError) as failure:
                helper.run(argv)
            self.assertEqual(failure.exception.code, code, argv)

    def test_one_call_describes_every_provider(self):
        self.sign_in("codex", token="work")
        helper.run(["save", "codex", "Work"])
        everything = helper.run(["all"])
        self.assertEqual([entry["provider"] for entry in everything["providers"]], ["codex", "gemini"])
        codex, gemini = everything["providers"]
        self.assertEqual(codex["label"], "Codex")
        self.assertEqual(self.names(codex), [("Work", True)])
        self.assertEqual(gemini["accounts"], [])
        self.assertFalse(gemini["live"])

    def test_saved_credentials_stay_private(self):
        self.sign_in()
        saved = helper.run(["save", "codex", "Work"])["saved"]
        directory = self.home / helper.STORE / "codex"
        self.assertEqual((directory / saved).stat().st_mode & 0o777, 0o700)
        self.assertEqual((directory / saved / "auth.json").stat().st_mode & 0o777, 0o600)
        self.assertEqual((directory / "index.json").stat().st_mode & 0o777, 0o600)

    def test_a_damaged_index_does_not_lose_the_environment(self):
        self.sign_in()
        helper.run(["save", "codex", "Work"])
        (self.home / helper.STORE / "codex" / "index.json").write_text("{not json", encoding="utf-8")
        self.assertEqual(helper.run(["list", "codex"])["accounts"], [])

    def test_the_command_line_prints_json_and_reports_failure(self):
        self.sign_in()
        environment = {**os.environ, "HOME": str(self.home)}
        ok = subprocess.run([sys.executable, str(source), "save", "codex", "Work"],
                            capture_output=True, text=True, env=environment, check=False)
        self.assertEqual(ok.returncode, 0, ok.stderr)
        self.assertEqual(self.names(json.loads(ok.stdout)), [("Work", True)])

        failed = subprocess.run([sys.executable, str(source), "use", "codex", "nope"],
                                capture_output=True, text=True, env=environment, check=False)
        self.assertEqual(failed.returncode, 2)
        self.assertEqual(json.loads(failed.stdout)["error"]["code"], "unknown_account")

    def test_no_credential_content_reaches_the_output(self):
        self.sign_in(token="secret-token-value")
        printed = json.dumps(helper.run(["save", "codex", "Work"]))
        self.assertNotIn("secret-token-value", printed)
        self.assertNotIn("secret-token-value", json.dumps(helper.run(["list", "codex"])))


if __name__ == "__main__":
    unittest.main()
