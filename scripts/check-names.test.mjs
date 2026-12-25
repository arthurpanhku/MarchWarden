import { test } from "node:test";
import assert from "node:assert/strict";
import { check, builtNames, teamProblems, buildCommandProblems } from "./check-names.mjs";

// Each case below is a rename mistake that actually reached this repository
// and cost a round of CI, or in one case would have shipped an App that does
// not open. The check exists for these; if it stops catching one, it has been
// weakened rather than tidied.

const buildApp = ({ app = "Warden", display = "MarchWarden", executable = "Warden", icon = "Warden" } = {}) => `
app_name=${app}
display_name=${display}
build_output="\${WARDEN_BUILD_OUTPUT:-$PWD/_output/$app_name.app}"
xcrun swiftc desktop/Warden.swift -o "$bundle/Contents/MacOS/${executable}"
iconutil -c icns _output/Warden.iconset -o "$bundle/Contents/Resources/${icon}.icns"
<key>CFBundleName</key><string>$display_name</string>
<key>CFBundleExecutable</key><string>${executable === "Warden" ? "Warden" : executable}</string>
<key>CFBundleIconFile</key><string>${icon}</string>
`;

// A tree that is internally consistent: the bundle is Warden.app everywhere,
// the product is displayed as MarchWarden, the repository is MarchWarden.
const consistent = {
  "scripts/build-app.sh": buildApp(),
  "a.yml": 'tar -C _output Warden.app\ncodesign --verify _output/Warden.app\n',
  "b.mjs": 'const bundle = "Warden.app";\n',
  "guard.yml": "if: github.repository == 'arthurpanhku/MarchWarden'\n",
};
const run = (files, { origin = "arthurpanhku/MarchWarden" } = {}) => check({
  origin,
  files: { bundle: Object.keys(files).filter(f => f !== "guard.yml"), repository: ["guard.yml"] },
  readFile: name => {
    if (!(name in files)) throw new Error(`no ${name}`);
    return files[name];
  },
  listFiles: () => Object.keys(files),
});

test("a consistent tree reports nothing", () => {
  assert.deepEqual(run(consistent), []);
});

test("CFBundleExecutable that does not name the built file is caught", () => {
  // The rename moved this value and left the file; macOS then refuses to open
  // the App with "its executable is missing", and no signature check notices.
  const files = { ...consistent };
  files["scripts/build-app.sh"] = buildApp().replace(
    "<key>CFBundleExecutable</key><string>Warden</string>",
    "<key>CFBundleExecutable</key><string>MarchWarden</string>");
  const problems = run(files);
  assert.equal(problems.length, 1);
  assert.match(problems[0], /CFBundleExecutable is "MarchWarden" but the executable is built as "Warden"/);
});

test("CFBundleIconFile that does not name the generated icon is caught", () => {
  const files = { ...consistent };
  files["scripts/build-app.sh"] = buildApp().replace(
    "<key>CFBundleIconFile</key><string>Warden</string>",
    "<key>CFBundleIconFile</key><string>MarchWarden</string>");
  assert.match(run(files).join("\n"), /CFBundleIconFile is "MarchWarden"/);
});

test("renaming app_name alone is caught, though it redefines what is expected", () => {
  // The trap: ask only whether the other files match app_name and this passes,
  // because app_name is the thing that moved.
  const files = { ...consistent, "scripts/build-app.sh": buildApp({ app: "MarchWarden" }) };
  assert.match(run(files).join("\n"), /but 2 of 3 files that handle the bundle name it "Warden\.app"/);
});

test("one file naming the bundle differently is caught", () => {
  const files = { ...consistent, "a.yml": 'tar -C _output MarchWarden.app\n' };
  assert.match(run(files).join("\n"), /names the bundle "MarchWarden\.app"/);
});

test("a guard naming the wrong repository is caught, because it would only skip", () => {
  const files = { ...consistent, "guard.yml": "if: github.repository == 'arthurpanhku/Warden'\n" };
  assert.match(run(files).join("\n"), /guards on "arthurpanhku\/Warden".*skips its job instead of failing/s);
});

test("a stale repository link anywhere is caught", () => {
  const files = { ...consistent, "cmd/warden/update_test.go": 'want := "https://github.com/arthurpanhku/Warden/releases"\n' };
  assert.match(run(files).join("\n"), /cmd\/warden\/update_test\.go still names the repository/);
});

test("import and package paths are exempt per occurrence, not per file", () => {
  // The same .go file may hold a module path that must not move and a link
  // that must. Exempting the file would have hidden the link above.
  const files = {
    ...consistent,
    "internal/cli/setup.go": 'import agentvm "github.com/arthurpanhku/Warden"\n',
    "internal/warden/x.go": 'import "github.com/arthurpanhku/Warden/internal/netguard"\n',
    "mobile/android/package.sh": 'javac "$work/generated/io/github/arthurpanhku/warden/mobile/R.java"\n',
  };
  assert.deepEqual(run(files), []);
});

test("the module path and release notes keep the old spelling", () => {
  const files = {
    ...consistent,
    "go.mod": "module github.com/arthurpanhku/Warden\n",
    "docs/releases/v0.1.8.md": "see https://github.com/arthurpanhku/Warden/releases/tag/v0.1.8\n",
  };
  assert.deepEqual(run(files), []);
});

test("build-app.sh is read for what it writes, not what it says", () => {
  const names = builtNames(buildApp({ display: "MarchWarden" }));
  assert.equal(names.bundle, "Warden");
  assert.equal(names.display, "MarchWarden");
  assert.equal(names.executable, "Warden");
  assert.equal(names.icon, "Warden");
});

// The Apple Team ID decides who may publish a macOS update, and the npm
// installer refuses a download signed by any other team. Changing it in one
// place and missing another makes the project reject its own release.
const teamTree = (updates, npm, tests) => ({
  'desktop/Updates.swift': `let wardenOfficialAppleTeamID = "${updates}"\n`,
  'packaging/npm/macos.mjs': `const publisher = 'leaf[subject.OU] = "${npm}"';\n`,
  'desktop/UpdatesTests.swift': tests.map(id => `team: "${id}"`).join('\n'),
});
const teamRun = tree => teamProblems(name => tree[name], {
  sources: ['desktop/Updates.swift', 'packaging/npm/macos.mjs'],
  fixtures: ['desktop/UpdatesTests.swift'],
});

test('a team declared the same way everywhere reports nothing', () => {
  assert.deepEqual(teamRun(teamTree('WBR2J2NFHN', 'WBR2J2NFHN', ['WBR2J2NFHN'])), []);
});

test('a team changed in one source and missed in the other is caught', () => {
  assert.match(teamRun(teamTree('AB12CD34EF', 'WBR2J2NFHN', ['AB12CD34EF'])).join('\n'),
    /declare more than one Apple Team ID/);
});

test('a fixture left on the old team is caught', () => {
  assert.match(teamRun(teamTree('AB12CD34EF', 'AB12CD34EF', ['WBR2J2NFHN'])).join('\n'),
    /neither the declared "AB12CD34EF" nor a placeholder/);
});

test('a repeated-character stand-in is left alone', () => {
  // UpdatesTests.swift names a wrong team on purpose, to exercise refusal.
  assert.deepEqual(teamRun(teamTree('AB12CD34EF', 'AB12CD34EF', ['AB12CD34EF', 'AAAAAAAAAA'])), []);
});

// The published self-build command names the repository twice. The rename
// updated the clone URL and left the cd, so the command failed at its second
// step on both READMEs and the homepage.
const commandRun = tree => buildCommandProblems(name => tree[name], () => Object.keys(tree));

test('a clone command that enters the directory it created reports nothing', () => {
  assert.deepEqual(commandRun({
    'README.md': 'git clone https://github.com/owner/Repo.git && cd Repo && bash build.sh\n',
  }), []);
});

test('a clone command left on the old directory name is caught', () => {
  assert.match(commandRun({
    'README.md': 'git clone https://github.com/owner/NewName.git && cd OldName && bash build.sh\n',
  }).join('\n'), /clones NewName but then enters "OldName"/);
});

test('a URL without the .git suffix is read the same way', () => {
  assert.deepEqual(commandRun({
    'docs/x.md': 'git clone https://github.com/owner/Repo && cd Repo && make\n',
  }), []);
  assert.match(commandRun({
    'docs/x.md': 'git clone https://github.com/owner/Repo && cd repo && make\n',
  }).join('\n'), /enters "repo"/);
});
