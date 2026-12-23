import test from "node:test";
import assert from "node:assert/strict";
import {
  defaultTerminalAccount,
  reconcileTerminalAccount,
  terminalWorktreeNameValid,
  terminalWorktreeRequest,
} from "./terminal-menu-state.mjs";

test("worktree option sends one typed field and accepts only plain local names", () => {
  assert.equal(terminalWorktreeRequest(false, "feature-a"), undefined);
  assert.equal(terminalWorktreeRequest(true, ""), "");
  assert.equal(terminalWorktreeRequest(true, "  feature-a  "), "feature-a");
  for (const name of ["", "   ", "feature-a", "Fix_42", "x".repeat(64)]) {
    assert.equal(terminalWorktreeNameValid(name), true, name);
  }
  for (const name of ["-x", "--help", "#12", "12", "https://github.com/o/r/pull/1", "a/b", "a\\b", "../x", "..", "a.b",
    "a b", "a;b", "$(id)", "`id`", "a'b", "ünicode", "x".repeat(65)]) {
    assert.equal(terminalWorktreeNameValid(name), false, name);
  }
});

test("defaultTerminalAccount names a ready account or falls back to logging in", () => {
  assert.equal(defaultTerminalAccount(null), "");

  const changedOnly = [{ id: "acc-1", enabled: false, status: "changed" }];
  assert.equal(defaultTerminalAccount(changedOnly), "login");

  // Participation does not gate an explicit choice: a ready account is named
  // whether or not it was enabled for anything else.
  const readyNotEnabled = [{ id: "acc-2", enabled: false, status: "ready" }];
  assert.equal(defaultTerminalAccount(readyNotEnabled), "acc-2");

  const ready = [{ id: "acc-3", enabled: true, status: "ready" }];
  assert.equal(defaultTerminalAccount(ready), "acc-3");
});

test("reconcileTerminalAccount updates an untouched default after async load or stale cache refresh", () => {
  assert.equal(
    reconcileTerminalAccount({
      account: "",
      accounts: [{ id: "acc-1", enabled: false, status: "changed" }],
      manual: false,
    }),
    "login",
  );

  assert.equal(
    reconcileTerminalAccount({
      account: "",
      accounts: [{ id: "acc-2", enabled: false, status: "ready" }],
      manual: false,
    }),
    "acc-2",
  );

  assert.equal(
    reconcileTerminalAccount({
      account: "login",
      accounts: [{ id: "acc-3", enabled: true, status: "ready" }],
      manual: false,
    }),
    "acc-3",
  );
});

test("reconcileTerminalAccount preserves user manual account choice across refreshes", () => {
  const refreshed = [
    { id: "acc-1", enabled: false, status: "changed" },
    { id: "acc-2", enabled: true, status: "ready" },
  ];
  assert.equal(
    reconcileTerminalAccount({ account: "acc-1", accounts: refreshed, manual: true }),
    "acc-1",
  );
  assert.equal(
    reconcileTerminalAccount({ account: "login", accounts: refreshed, manual: true }),
    "login",
  );
  // If a manually selected account no longer exists, fall back cleanly.
  assert.equal(
    reconcileTerminalAccount({ account: "removed", accounts: refreshed, manual: true }),
    "acc-2",
  );
});

test("the saved default survives reorder and expiry", () => {
  const accounts = [{ id: "b", enabled: true, status: "ready" }, { id: "a", status: "expired" }];
  assert.equal(defaultTerminalAccount(accounts, "a"), "a");
  assert.equal(reconcileTerminalAccount({ accounts, account: "b", manual: false, defaultAccount: "a" }), "a");
});
