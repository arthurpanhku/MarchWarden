import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

// Drives the saved sign-ins of the agents that sign in inside their own app.
// The registry is a stand-in for the guest helper: no credential file, no VM.
const requests = [];
let failNext = "";
const providers = [
  {
    provider: "codex", label: "Codex", live: true, live_saved: true,
    accounts: [
      { id: "aa11", name: "工作", saved_at: 100, active: true },
      { id: "aa22", name: "个人", saved_at: 200, active: false },
    ],
  },
  { provider: "gemini", label: "Gemini", live: true, live_saved: false, accounts: [] },
];
const find = (name) => providers.find((entry) => entry.provider === name);
const markActive = (provider, id) => {
  for (const account of provider.accounts) account.active = account.id === id;
  provider.live_saved = provider.accounts.some((account) => account.active);
};

const { browser, page, state, errors } = await createWorkbench({
  beforeNavigate: async (page, state) => {
    state.status.vm_running = state.status.ready = true;
    // The Claude list shares this page; keep it quiet and empty.
    await page.route("**/api/claude-accounts*", (route) => route.fulfill({
      json: { accounts: [], detection_status: "signed_out", scheduling: { mode: "balanced", switch_policy: "ask" } },
    }));
    await page.route("**/api/agent-accounts*", async (route) => {
      const body = route.request().postDataJSON();
      requests.push({ method: route.request().method(), ...body });
      if (body && failNext) {
        const message = failNext;
        failNext = "";
        return route.fulfill({ status: 409, contentType: "text/plain; charset=utf-8", body: message });
      }
      if (body) {
        const provider = find(body.provider);
        assert.ok(provider, "unknown provider: " + body.provider);
        if (body.action === "save") {
          const saved = { id: "new-" + provider.accounts.length, name: body.name, saved_at: 300, active: false };
          provider.accounts.push(saved);
          markActive(provider, saved.id);
        }
        if (body.action === "use") markActive(provider, body.id);
        if (body.action === "rename") provider.accounts.find((a) => a.id === body.id).name = body.name;
        if (body.action === "delete") {
          provider.accounts = provider.accounts.filter((a) => a.id !== body.id);
          provider.live_saved = provider.accounts.some((a) => a.active);
        }
      }
      return route.fulfill({ json: { providers } });
    });
  },
});

const section = page.getByRole("region", { name: "其他 Agent 的登录", exact: true });
const block = (label) => section.locator(".agent-provider").filter({ has: page.getByText(label, { exact: true }) });
const row = (label, name) => block(label).locator("li").filter({ has: page.getByText(name, { exact: true }) });
const dialog = (title) => page.getByRole("dialog", { name: title, exact: true });
const confirmDialog = async (title) => {
  await dialog(title).getByRole("button", { name: "确认", exact: true }).click();
  await dialog(title).waitFor({ state: "detached" });
};
const lastRequest = () => requests.at(-1);

try {
  await page.getByRole("button", { name: "账号管理", exact: true }).click();
  await page.getByRole("main", { name: "账号管理", exact: true }).waitFor();
  await section.waitFor();
  assert.equal(lastRequest().method, "GET");

  // Each agent reports its own state, and only an agent that is signed in can
  // have that sign-in saved.
  await block("Codex").getByText("已登录", { exact: true }).waitFor();
  await block("Gemini").getByText("已登录，尚未保存", { exact: true }).waitFor();
  await block("Gemini").getByText("当前这份登录还没有保存。保存后才能在多个登录之间切换。").waitFor();
  await block("Gemini").getByText("尚未保存登录", { exact: true }).waitFor();
  await row("Codex", "工作").getByText("使用中", { exact: true }).waitFor();
  assert.equal(await row("Codex", "个人").getByText("使用中", { exact: true }).count(), 0);

  // Saving names the sign-in the agent already made and makes it the saved one.
  await block("Gemini").getByRole("button", { name: "保存当前登录", exact: true }).click();
  await dialog("保存当前登录").getByText("把该 Agent 当前的登录文件复制一份保存下来。原来的登录不受影响。").waitFor();
  await dialog("保存当前登录").getByLabel("登录名称", { exact: true }).fill("工作");
  await confirmDialog("保存当前登录");
  assert.deepEqual(lastRequest(), { method: "POST", action: "save", provider: "gemini", name: "工作" });
  await row("Gemini", "工作").getByText("使用中", { exact: true }).waitFor();
  await block("Gemini").getByText("已登录", { exact: true }).waitFor();
  assert.equal(await block("Gemini").getByText("当前这份登录还没有保存。保存后才能在多个登录之间切换。").count(), 0);

  // Switching warns about the agent's running sessions before it overwrites.
  await row("Codex", "个人").getByRole("button", { name: "切换到这个登录", exact: true }).click();
  await dialog("切换登录").getByText("用这份保存的登录替换该 Agent 当前的登录文件。请先关闭它正在运行的会话。").waitFor();
  await confirmDialog("切换登录");
  assert.deepEqual(lastRequest(), { method: "POST", action: "use", provider: "codex", id: "aa22" });
  await row("Codex", "个人").getByText("使用中", { exact: true }).waitFor();
  assert.equal(await row("Codex", "工作").getByText("使用中", { exact: true }).count(), 0);
  // The one in use offers no switch of its own.
  assert.equal(await row("Codex", "个人").getByRole("button", { name: "切换到这个登录", exact: true }).count(), 0);

  // Renaming starts from the current name and keeps the files.
  await row("Codex", "工作").getByRole("button", { name: "重命名", exact: true }).click();
  const rename = dialog("重命名登录").getByLabel("登录名称", { exact: true });
  assert.equal(await rename.inputValue(), "工作");
  await rename.fill("工作备用");
  await confirmDialog("重命名登录");
  assert.deepEqual(lastRequest(), { method: "POST", action: "rename", provider: "codex", id: "aa11", name: "工作备用" });
  await row("Codex", "工作备用").waitFor();

  // Deleting says plainly that it only drops the saved copy.
  await row("Codex", "工作备用").getByRole("button", { name: "删除", exact: true }).click();
  await dialog("删除保存的登录").getByText("只删除这份保存的副本。该 Agent 当前的登录不受影响。").waitFor();
  await confirmDialog("删除保存的登录");
  assert.deepEqual(lastRequest(), { method: "POST", action: "delete", provider: "codex", id: "aa11" });
  await row("Codex", "工作备用").waitFor({ state: "detached" });
  assert.equal(await block("Codex").locator("li").count(), 1);

  // An agent that is not signed in has nothing to save, and the button says so.
  find("codex").live = false;
  find("codex").live_saved = false;
  await section.getByRole("button", { name: "刷新", exact: true }).click();
  await block("Codex").getByText("未登录", { exact: true }).waitFor();
  const save = block("Codex").getByRole("button", { name: "保存当前登录", exact: true });
  assert.ok(await save.isDisabled());
  assert.equal(await save.getAttribute("title"), "先在该 Agent 里登录，才能保存。");
  assert.equal(lastRequest().method, "GET");

  // A refused action is reported where the panel is, and changes nothing.
  failNext = "这个登录已不在列表中，请刷新后重试。";
  await row("Codex", "个人").getByRole("button", { name: "重命名", exact: true }).click();
  await dialog("重命名登录").getByLabel("登录名称", { exact: true }).fill("改名失败");
  await dialog("重命名登录").getByRole("button", { name: "确认", exact: true }).click();
  await section.getByRole("alert").getByText("这个登录已不在列表中，请刷新后重试。").waitFor();
  // The dialog stays open on failure, so the person can retry or cancel.
  await dialog("重命名登录").getByRole("button", { name: "取消", exact: true }).click();
  await row("Codex", "个人").waitFor();

  assert.deepEqual(errors, []);
  assert.ok(requests.every((request) => request.provider === undefined || ["codex", "gemini"].includes(request.provider)));
  console.log("Agent sign-in UI: per-agent state, save, switch, rename, delete, refresh and a refused action passed.");
} finally {
  await browser.close();
}
