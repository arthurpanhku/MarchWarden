import assert from "node:assert/strict";
import fs from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { chooseInline, createWorkbench } from "./workbench-fixture.mjs";

// The environment's time zone and language are the operator's configuration.
// MarchWarden does not derive them from wherever the exit happens to be, so this
// checks that hand-set values are editable, saved, reloaded, and that saving
// them leaves the exit rule alone.
const output = new URL("../../docs/test-reports/2026-11-01-manual-region/", import.meta.url);
await fs.mkdir(output, { recursive: true });
const { browser, page, state, errors } = await createWorkbench();
try {
  const policy = structuredClone(state.settings.exit_policy);
  await page.getByRole("button", { name: /^设置/ }).click();
  await page.getByRole("button", { name: "时区与语言", exact: true }).click();
  await page.getByLabel("系统时区", { exact: true }).fill("Asia/Tokyo");
  await chooseInline(page.getByRole("combobox", { name: "系统语言", exact: true }), "ja_JP.UTF-8");
  await chooseInline(page.getByRole("combobox", { name: "网页首选语言", exact: true }), "ja-JP");
  await page.screenshot({ path: fileURLToPath(new URL("manual-settings.png", output)) });
  await page.getByRole("button", { name: "保存设置", exact: true }).click();
  await page.getByRole("heading", { name: "时区与语言", exact: true }).waitFor({ state: "hidden" });
  assert.equal(state.settings.timezone, "Asia/Tokyo");
  assert.equal(state.settings.locale, "ja_JP.UTF-8");
  assert.equal(state.settings.browser_language, "ja-JP");
  assert.deepEqual(state.settings.exit_policy, policy);
  assert.equal("auto_timezone" in state.settings, false, "the environment must not track the exit's time zone");
  assert.equal("auto_language" in state.settings, false, "the environment must not track the exit's language");
  await page.reload();
  await page.getByRole("button", { name: /^设置/ }).click();
  await page.getByRole("button", { name: "时区与语言", exact: true }).click();
  assert.equal(await page.getByLabel("系统时区", { exact: true }).inputValue(), "Asia/Tokyo");
  assert.equal(await page.getByRole("combobox", { name: "系统语言", exact: true }).getAttribute("value"), "ja_JP.UTF-8");
  assert.equal(await page.getByRole("combobox", { name: "网页首选语言", exact: true }).getAttribute("value"), "ja-JP");
  assert.deepEqual(errors, []);
  console.log(JSON.stringify({ passed: true, checks: ["fields editable", "values saved and reloaded", "exit policy preserved", "no exit-derived locale"] }));
} finally {
  await browser.close();
}
