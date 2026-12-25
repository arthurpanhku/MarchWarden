import { readFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { isMainModule } from "./is-main-module.mjs";

// The product's name is written as a literal in many places, across YAML,
// shell, PowerShell, JavaScript and Swift. No single definition can feed all
// of them: a GitHub Actions `if:` expression cannot read a file, and Swift
// would need generated constants. So this does the next best thing and
// asserts that the places agree with each other.
//
// Nothing here is hard-coded to a particular name. Every expected value is
// read out of the tree, so the check keeps working after a rename and fails
// only when two places disagree — which is the failure this exists for.
//
// Three names must each be spelled the same way everywhere:
//
//   the bundle on disk       Warden.app
//   its executable           Contents/MacOS/Warden, named by CFBundleExecutable
//   the repository           arthurpanhku/MarchWarden
//
// The product's *displayed* name is deliberately not one of them. It is
// MarchWarden, it lives in CFBundleName and CFBundleDisplayName, and it is
// free to differ from the file names above.

const root = new URL("../", import.meta.url);
const read = path => readFileSync(new URL(path, root), "utf8");

// Where each name may appear. A file not listed here is not inspected, so a
// new script that spells a name is invisible to this check until it is added.
export const bundleFiles = [
  ".github/workflows/macos-build.yml", ".github/workflows/macos-intel-build.yml",
  "scripts/build-app.sh", "scripts/package-macos.sh", "scripts/resign-macos-app.sh",
  "scripts/create-macos-dmg.sh", "scripts/verify-macos-release.sh",
  "scripts/build-intel-macos-runtime.sh", "scripts/test-account-device.sh",
  "scripts/test-macos-install.mjs", "scripts/cleanup-apps.mjs", "scripts/cleanup-apps.test.mjs",
  "packaging/npm/macos.mjs", "packaging/npm/macos.test.mjs",
  "desktop/Updates.swift", "desktop/UpdateInstaller.swift", "desktop/UpdatesTests.swift",
];
// The Apple Developer Team ID decides who may publish a macOS update. It is
// written out in the sources below, and the npm installer refuses any
// download signed by a different team, so a team that is changed in one
// place and missed in another rejects the project's own release.
export const teamFiles = {
  // Where the product's own team is declared.
  sources: ['desktop/Updates.swift', 'packaging/npm/macos.mjs'],
  // Tests may also name other teams on purpose, to exercise refusal.
  fixtures: ['desktop/UpdatesTests.swift'],
};
const teamId = /"([A-Z0-9]{10})"/g;
// A stand-in like AAAAAAAAAA is not a team anybody publishes under.
const placeholder = id => /^(.)\1{9}$/.test(id);

export function teamProblems(readFile = read, files = teamFiles) {
  const problems = [];
  const declared = new Set();
  for (const file of files.sources) {
    let text;
    try { text = readFile(file); } catch { continue; }   // not every tree has them
    for (const [, id] of text.matchAll(teamId)) declared.add(id);
  }
  if (declared.size === 0) return problems;   // nothing declares a team yet
  if (declared.size > 1) {
    problems.push(`The sources declare more than one Apple Team ID: ${[...declared].join(', ')}. ` +
      `The npm installer verifies downloads against the team it names, so it would refuse a build signed by the other.`);
    return problems;
  }
  const [team] = declared;
  for (const file of files.fixtures) {
    let text;
    try { text = readFile(file); } catch { continue; }
    for (const [, id] of text.matchAll(teamId)) {
      if (id === team || placeholder(id)) continue;
      problems.push(`${file} uses the Apple Team ID "${id}", which is neither the declared "${team}" nor a placeholder. ` +
        `A fixture left on an old team keeps passing while testing the wrong publisher.`);
    }
  }
  return problems;
}

export const repositoryFiles = [
  ".github/workflows/release.yml", ".github/workflows/release-platforms.yml",
  ".github/workflows/platform-preview.yml", ".github/workflows/windows-signing-check.yml",
  "scripts/check-windows-signing.ps1", "scripts/publish-platform-preview.mjs",
  "scripts/publish-platform-preview.test.mjs", "scripts/release-control.mjs",
  "scripts/release-control.test.mjs",
];

const one = (text, pattern, what) => {
  const found = [...text.matchAll(pattern)].map(match => match[1]);
  const distinct = [...new Set(found)];
  if (distinct.length !== 1) throw new Error(`${what}: expected one spelling, found ${JSON.stringify(distinct)}`);
  return distinct[0];
};

// What scripts/build-app.sh actually writes, as opposed to what it says.
export function builtNames(buildApp = read("scripts/build-app.sh")) {
  return {
    // app_name names the bundle directory; display_name, where it exists, is
    // the product people read and is checked separately.
    bundle: one(buildApp, /^app_name=['"]?([A-Za-z]+)['"]?$/gm, "app_name in build-app.sh"),
    // Optional: the product's displayed name, where it has been separated
    // from the file name. Used only to recognise other spellings of the
    // product, never to expect one.
    display: [...buildApp.matchAll(/^display_name=['"]?([A-Za-z]+)['"]?$/gm)].map(m => m[1])[0],
    executable: one(buildApp, /-o "\$bundle\/Contents\/MacOS\/([A-Za-z]+)"/g, "the built executable"),
    icon: one(buildApp, /-o "\$bundle\/Contents\/Resources\/([A-Za-z]+)\.icns"/g, "the generated .icns"),
    declaredExecutable: one(buildApp, /<key>CFBundleExecutable<\/key><string>([^<]+)<\/string>/g, "CFBundleExecutable"),
    declaredIcon: one(buildApp, /<key>CFBundleIconFile<\/key><string>([^<]+)<\/string>/g, "CFBundleIconFile"),
  };
}

// The repository this checkout belongs to, so a stale guard cannot pass by
// agreeing with itself.
export function originRepository(run = execFileSync) {
  const url = run("git", ["remote", "get-url", "origin"], { cwd: new URL(".", root).pathname, encoding: "utf8" }).trim();
  const match = url.match(/[:/]([^/]+\/[^/]+?)(?:\.git)?$/);
  if (!match) throw new Error(`could not read the repository from the origin remote: ${url}`);
  return match[1];
}

const repositoryName = origin => (origin ?? originRepository()).split("/")[1];

// Where the repository's former spelling is deliberate and must stay. The Go
// module path is the main one: changing it breaks every importer, and GitHub
// redirects the old path, so it keeps working. Release notes are a record of
// what was published and are not rewritten.
export const keepsTheOldSpelling = [
  /^go\.mod$/, /\/go\.mod$/,                    // module path
  /^docs\/releases\//,                         // history
  /^NEUTRALIZATION-PLAN\.md$/,                  // states the module path
  /^THIRD_PARTY_LICENSES$/,                     // module path, generated
  /^packaging\/windows\/dependencies\.json$/,   // pinned asset, with a checksum
  /^scripts\/check-names\.test\.mjs$/,          // its fixtures are the old spelling, on purpose
];

// A Go import path, as opposed to a link someone follows or an identity
// something resolves by. Only the latter has to follow a rename.
const goPackagePath = /github\.com\/[\w-]+\/[\w-]+\/(internal|cmd|shared|packaging|mobile|third_party|deploy)\b/;
// The Android sources live in the Java package io.github.<owner>.<name>, laid
// out as directories. That is an identifier too, and renaming it would move
// every source file and the manifest with them.
const javaPackagePath = /(^|[^.\w])github\/[\w-]+\/[\w-]+\//;

export function staleSpellings(repository, listFiles = defaultListFiles, readFile = read) {
  const [owner, current] = repository.split("/");
  const problems = [];
  for (const file of listFiles()) {
    if (keepsTheOldSpelling.some(allowed => allowed.test(file))) continue;
    let text;
    try { text = readFile(file); } catch { continue; }
    for (const match of text.matchAll(new RegExp(`${owner}/([A-Za-z][\\w-]*)`, "g"))) {
      if (match[1] === current) continue;
      // Wide enough for the opening quote of "github.com/<owner>/<name>" on
      // the left and a package segment on the right.
      const around = text.slice(Math.max(0, match.index - 32), match.index + match[0].length + 32);
      // An import or package path, not a link someone follows. In Go the
      // module root appears bare inside quotes, as an import or a constant;
      // a link has a scheme and a path after it.
      const bareModulePath = new RegExp(`"github\\.com/${owner}/${match[1]}"`);
      if (goPackagePath.test(around) || javaPackagePath.test(around) || bareModulePath.test(around)) continue;
      problems.push(`${file} still names the repository "${owner}/${match[1]}", but it is "${repository}". ` +
        `If this spelling is deliberate, add the file to keepsTheOldSpelling.`);
      break;   // one report per file is enough to act on
    }
  }
  return problems;
}

const defaultListFiles = () => execFileSync("git", ["ls-files"], { cwd: new URL(".", root).pathname, encoding: "utf8" })
  .split("\n").filter(Boolean);

// The self-build command is the most copied line the project publishes, and
// it names the repository twice: once in the clone URL and once in the
// directory the clone creates. Renaming the repository changed the URL and
// left the cd behind, so the published command failed on the second step.
export function buildCommandProblems(readFile = read, listFiles = defaultListFiles) {
  const problems = [];
  for (const file of listFiles()) {
    // This check's own fixtures are mismatched on purpose.
    if (file === 'scripts/check-names.test.mjs') continue;
    let text;
    try { text = readFile(file); } catch { continue; }
    for (const [, url, directory] of text.matchAll(/git clone (?:[^\s]+\s+)?(https:\/\/[^\s]+?)(?:\.git)?\s*&&\s*cd\s+([^\s&]+)/g)) {
      const repository = url.split("/").pop();
      if (directory !== repository) {
        problems.push(`${file} clones ${repository} but then enters "${directory}". ` +
          `git clone creates a directory named after the repository, so this command stops at the cd.`);
      }
    }
  }
  return problems;
}

export function check({ files = { bundle: bundleFiles, repository: repositoryFiles }, origin, readFile = read, listFiles = defaultListFiles } = {}) {
  const problems = [];
  const names = builtNames(readFile("scripts/build-app.sh"));
  const repository = origin ?? originRepository();

  // An Info.plist names files, not the product. CFBundleExecutable must name
  // the file in Contents/MacOS, or macOS refuses to open the App with "its
  // executable is missing"; CFBundleIconFile must name the .icns, or the App
  // shows a blank icon. Neither failure is visible to a build that only
  // verifies signatures.
  if (names.declaredExecutable !== names.executable) {
    problems.push(`CFBundleExecutable is "${names.declaredExecutable}" but the executable is built as "${names.executable}". ` +
      `The App would not open. These name a file, not the product; the product's name belongs in CFBundleName.`);
  }
  if (names.declaredIcon !== names.icon) {
    problems.push(`CFBundleIconFile is "${names.declaredIcon}" but the icon is generated as "${names.icon}.icns". The App would show no icon.`);
  }

  // Everything that opens, copies, archives, signs or inspects the bundle has
  // to spell its directory the same way build-app.sh writes it. Only names
  // that are a spelling of the product are judged: a fixture called
  // previous.app or test.app is not this check's business.
  const expected = `${names.bundle}.app`;
  const productSpellings = new Set([names.bundle, names.display, repositoryName(origin)]
    .filter(Boolean).map(name => name.toLowerCase()));
  const counts = new Map();
  for (const file of files.bundle) {
    const spellings = [...new Set([...readFile(file).matchAll(/([A-Za-z][A-Za-z0-9]*)\.app\b/g)].map(m => m[1]))];
    for (const spelling of spellings) counts.set(spelling, (counts.get(spelling) ?? 0) + 1);
    for (const spelling of spellings.filter(s => s !== names.bundle && productSpellings.has(s.toLowerCase()))) {
      problems.push(`${file} names the bundle "${spelling}.app", but build-app.sh writes "${expected}". ` +
        `Renaming the bundle moves a file that ${files.bundle.length} places name by hand.`);
    }
  }
  // Asking only whether the others match app_name lets a change to app_name
  // itself pass, since it redefines what is expected. The bundle these files
  // name in common is the product's, whatever build-app.sh currently says.
  const [common] = [...counts].sort((a, b) => b[1] - a[1])[0] ?? [];
  if (common && common !== names.bundle) {
    problems.push(`build-app.sh writes "${expected}", but ${counts.get(common)} of ${files.bundle.length} files that handle ` +
      `the bundle name it "${common}.app". Renaming app_name moves the file out from under all of them.`);
  }

  // A repository guard that names the wrong repository does not fail: its job
  // is skipped, and the run stays green while releases quietly stop happening.
  for (const file of files.repository) {
    const spellings = [...new Set([...readFile(file).matchAll(/(?<![\w/.-])([A-Za-z][\w-]*\/[A-Za-z][\w-]*)(?=['"\s])/g)]
      .map(m => m[1]).filter(name => name.toLowerCase().startsWith(`${repository.split("/")[0].toLowerCase()}/`)))];
    for (const spelling of spellings.filter(s => s !== repository)) {
      problems.push(`${file} guards on "${spelling}", but this repository is "${repository}". ` +
        `A guard that names the wrong repository skips its job instead of failing.`);
    }
  }
  problems.push(...staleSpellings(repository, listFiles, readFile));
  problems.push(...teamProblems(readFile));
  problems.push(...buildCommandProblems(readFile, listFiles));
  return problems;
}

if (isMainModule(import.meta.url)) {
  const problems = check();
  if (problems.length) {
    console.error(`Names disagree:\n${problems.map(p => `  - ${p}`).join("\n")}`);
    process.exitCode = 1;
  } else {
    const names = builtNames();
    console.log(`Names agree: bundle ${names.bundle}.app, executable ${names.executable}, repository ${originRepository()}.`);
  }
}
