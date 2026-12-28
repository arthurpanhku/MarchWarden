// Asset downloads stay anonymous, including the manifest fallback: fetching
// them the way the public does is how this script proves the site advertises
// something that is actually downloadable. Only this repository's own metadata
// on api.github.com may carry a token, and only when one is configured. The
// anonymous API allowance is shared per IP, so hosted runners exhaust it and
// the release listing has no fallback of its own — it failed the whole website
// build instead of merely slowing it down.
import { createHash } from 'node:crypto';
import { createWriteStream, realpathSync } from 'node:fs';
import { appendFile, mkdir, writeFile, rm } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { Readable, Transform } from 'node:stream';
import { pipeline } from 'node:stream/promises';
import { parseArgs } from 'node:util';

const repository = 'arthurpanhku/MarchWarden';
const repoURL = `https://github.com/${repository}`;
const apiURL = `https://api.github.com/repos/${repository}/releases`;
const sourceArchive = name => /^mihomo-v[\d.]+-source\.tar\.gz$/.test(name) ||
  /^warden-macos-guest-\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?-source\.tar\.gz$/.test(name) ||
  /^qemu-[0-9a-f]{40}-source\.tar\.gz$/.test(name) ||
  /^qemu-keycodemapdb-[0-9a-f]{40}-source\.tar\.gz$/.test(name) ||
  /^qemu-\d+\.\d+\.\d+-warden-changes-source\.tar\.gz$/.test(name) ||
  /^qemu-\d+\.\d+\.\d+-windows-full-source\.(?:tar\.)?(?:gz|xz|bz2|zst|zip|7z|tar)$/.test(name);

export const metadataToken = () => process.env.WARDEN_RELEASE_API_TOKEN || process.env.GITHUB_TOKEN || '';

export async function request(url, timeout = 180_000, { fetchImpl = fetch, token = metadataToken() } = {}) {
  const target = new URL(url);
  const metadata = target.origin === 'https://api.github.com' &&
    (target.pathname === `/repos/${repository}/releases` || target.pathname.startsWith(`/repos/${repository}/releases/`));
  const headers = { 'User-Agent': 'Warden-Release-Verification', Accept: metadata ? 'application/vnd.github+json' : 'application/octet-stream' };
  // Never on a download: a token must not leave api.github.com, and an
  // anonymous fetch is the evidence this script exists to collect.
  if (metadata && token) headers.Authorization = `Bearer ${token}`;
  const options = { headers, signal: AbortSignal.timeout(timeout) };
  let response = await fetchImpl(url, options);
  if (metadata && response.status === 403 && response.headers.get('x-ratelimit-remaining') === '0') {
    const tag = target.pathname.match(new RegExp(`^/repos/${repository}/releases/tags/(v\\d+\\.\\d+\\.\\d+(?:-[0-9A-Za-z.-]+)?)$`))?.[1];
    if (tag) {
      await response.body?.cancel();
      console.warn('The GitHub release API is rate limited; reading the requested version from its public checksum manifest.');
      return new Response(JSON.stringify(await publicManifestRelease(tag, fetchImpl)));
    }
  }
  if (!response.ok) throw new Error(`Public download failed: HTTP ${response.status} (${new URL(url).pathname})`);
  return response;
}

export async function publicManifestRelease(tag, fetchImpl = fetch) {
  if (!/^v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(tag)) throw new Error('Invalid public release tag');
  const base = `${repoURL}/releases/download/${tag}/`;
  const manifest = await request(`${base}SHA256SUMS`, 180_000, { fetchImpl });
  const text = await manifest.text();
  if (!text.length || Buffer.byteLength(text) > 65536) throw new Error('Invalid public checksum manifest size');
  const names = new Map();
  for (const line of text.split(/\r?\n/).filter(Boolean)) {
    const match = /^([a-f0-9]{64}) [ *]([A-Za-z0-9][A-Za-z0-9._-]*)$/i.exec(line);
    if (!match || names.has(match[2])) throw new Error('Invalid or duplicate public checksum entry');
    names.set(match[2], match[1].toLowerCase());
  }
  const version = tag.slice(1);
  const allowed = name => [
    `Warden-${version}-macos-arm64.dmg`, `Warden-${version}-macos-amd64.dmg`, `Warden-${version}-windows-amd64-setup.exe`,
    `Warden-${version}-windows-amd64-setup-unsigned.exe`, `Warden-${version}-linux-amd64.deb`,
    `Warden-${version}-android-arm64.apk`,
  ].includes(name) || sourceArchive(name);
  if ([...names.keys()].some(name => !allowed(name))) throw new Error('Unexpected public release asset');
  const assets = [{ name: 'SHA256SUMS', state: 'uploaded', size: Buffer.byteLength(text), browser_download_url: `${base}SHA256SUMS` }];
  for (const [name, digest] of names) {
    const response = await fetchImpl(`${base}${name}`, { method: 'HEAD', headers: { 'User-Agent': 'Warden-Release-Verification' }, signal: AbortSignal.timeout(180_000) });
    const size = Number(response.headers.get('content-length'));
    const maximum = (sourceArchive(name) ? 2048 : 512) * 1024 * 1024;
    if (!response.ok || !Number.isSafeInteger(size) || size <= 0 || size > maximum) throw new Error(`Missing or incomplete public asset: ${name}`);
    assets.push({ name, state: 'uploaded', size, digest: `sha256:${digest}`, browser_download_url: `${base}${name}` });
  }
  const release = { tag_name: tag, draft: false, prerelease: version.includes('-'), assets };
  releaseAssets(release);
  return release;
}

// The distributable names a release carries. None of them means the release
// publishes source only; it does not mean a check was skipped.
function sourceOnly(release) {
  return (release.assets || []).filter(asset => /^Warden-.+\.(?:dmg|exe|deb|apk)$/.test(asset.name));
}

export function releaseAssets(release) {
  if (release.draft || !/^v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(release.tag_name)) {
    throw new Error('Expected a published Warden version tag');
  }
  const version = release.tag_name.slice(1);
  // The checksum manifest and the Mihomo source belong to every release; the
  // platform packages do not. macOS and Windows need code-signing
  // certificates that Linux does not, so a release can legitimately carry
  // only some of them. Requiring the macOS DMG here made a Linux-only
  // release look like no release at all, and the site kept saying there was
  // nothing to download.
  const checksums = release.assets.find(asset => asset.name === 'SHA256SUMS');
  const source = release.assets.find(asset => /^mihomo-v[\d.]+-source\.tar\.gz$/.test(asset.name));
  for (const asset of [checksums, source]) {
    if (!asset || asset.state !== 'uploaded' || !Number.isSafeInteger(asset.size) || asset.size <= 0 || asset.size > 512 * 1024 * 1024) {
      throw new Error(`Release ${release.tag_name} is missing a complete checksum file or Mihomo source`);
    }
    if (asset.browser_download_url !== `${repoURL}/releases/download/${release.tag_name}/${asset.name}`) {
      throw new Error('Release asset is outside the expected repository and tag');
    }
  }
  if (checksums.size > 64 * 1024) throw new Error('Checksum file is too large');
  // Every package stays optional and keeps the same checks it always had:
  // optionalAsset refuses a duplicate, unfinished or oversized upload, and
  // the caller still verifies each one against the manifest.
  const archive = optionalAsset(release, `Warden-${version}-macos-arm64.dmg`);
  const windows = optionalAsset(release, `Warden-${version}-windows-amd64-setup.exe`);
  const linux = optionalAsset(release, `Warden-${version}-linux-amd64.deb`);
  const android = optionalAsset(release, `Warden-${version}-android-arm64.apk`);
  const guestSource = optionalAsset(release, `warden-macos-guest-${version}-source.tar.gz`);
  const unsignedWindows = release.prerelease && optionalAsset(release, `Warden-${version}-windows-amd64-setup-unsigned.exe`);
  if (!archive && !windows && !linux && !android && !unsignedWindows) {
    throw new Error(`Release ${release.tag_name} carries no platform package`);
  }
  return { version, archive, checksums, source, windows, linux, android, guestSource };
}

function optionalAsset(release, name) {
  const matches = release.assets.filter(asset => asset.name === name);
  const asset = matches.length === 1 ? matches[0] : undefined;
  return asset && asset.state === 'uploaded' && Number.isSafeInteger(asset.size) &&
    asset.size > 0 && asset.size <= 512 * 1024 * 1024 &&
    asset.browser_download_url === `${repoURL}/releases/download/${release.tag_name}/${name}`
    ? asset : undefined;
}

export function checksumFor(text, asset) {
  const entries = text.split(/\r?\n/).map(line => line.trim().split(/\s+/))
    .filter(fields => fields.length === 2 && fields[1].replace(/^\*/, '') === asset.name);
  if (entries.length !== 1 || !/^[a-f0-9]{64}$/i.test(entries[0][0])) throw new Error(`Missing or duplicate SHA-256 for ${asset.name}`);
  const digest = entries[0][0].toLowerCase();
  if (asset.digest && asset.digest.toLowerCase() !== `sha256:${digest}`) throw new Error(`GitHub digest disagrees with SHA256SUMS for ${asset.name}`);
  return digest;
}

export function releaseMetadata(release, text) {
  const { version, archive, source, windows, linux, android } = releaseAssets(release);
  checksumFor(text, source);
  const metadata = { version, releaseURL: `${repoURL}/releases/tag/v${version}` };
  // The macOS download is a platform package like any other now, so it is
  // verified and added on the same terms. A release without it leaves the
  // field out; resolvePlatforms then keeps the macOS entry of the newest
  // release that does have one, which is what stopped a partial release from
  // replacing the homepage's macOS selection.
  if (archive) {
    checksumFor(text, archive);
    metadata.downloadURL = archive.browser_download_url;
  }
  for (const [key, asset] of [['windowsDownloadURL', windows], ['linuxDownloadURL', linux], ['androidDownloadURL', android]]) {
    if (!asset) continue;
    try {
      checksumFor(text, asset);
      metadata[key] = asset.browser_download_url;
    } catch {
      // A partial platform upload must not hide other verified downloads.
    }
  }
  if (!metadata.windowsDownloadURL && release.prerelease) {
    const unsigned = optionalAsset(release, `Warden-${version}-windows-amd64-setup-unsigned.exe`);
    const qemu = release.assets.find(asset => /^qemu-[0-9a-f]{40}-source\.tar\.gz$/.test(asset.name));
    if (unsigned && qemu && optionalAsset(release, qemu.name)) {
      try {
        checksumFor(text, unsigned);
        checksumFor(text, qemu);
        metadata.windowsPreview = { version, releaseURL: metadata.releaseURL, downloadURL: unsigned.browser_download_url };
      } catch {
        // An incomplete unsigned upload must not hide other platform downloads.
      }
    }
  }
  return metadata;
}

const platformSuffixes = {
  macos: 'macos-arm64.dmg', macosIntel: 'macos-amd64.dmg', windows: 'windows-amd64-setup.exe',
  linux: 'linux-amd64.deb', android: 'android-arm64.apk',
};

// Each platform keeps its own version and release notes, including when a
// newer release contains packages for only some platforms.
export function platformMetadata(release, text) {
  if (release.draft || !/^v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(release.tag_name)) return {};
  const version = release.tag_name.slice(1);
  const releaseURL = `${repoURL}/releases/tag/${release.tag_name}`;
  const platforms = {};
  for (const [platform, suffix] of Object.entries(platformSuffixes)) {
    let asset = optionalAsset(release, `Warden-${version}-${suffix}`);
    let unsigned = false;
    if (!asset && platform === 'windows' && release.prerelease) {
      asset = optionalAsset(release, `Warden-${version}-windows-amd64-setup-unsigned.exe`);
      unsigned = !!asset;
    }
    if (!asset) continue;
    try {
      checksumFor(text, asset);
      if (platform === 'macos' || platform === 'macosIntel') {
        const source = release.assets.find(item => /^mihomo-v[\d.]+-source\.tar\.gz$/.test(item.name));
        if (!source || !optionalAsset(release, source.name)) continue;
        checksumFor(text, source);
      }
      if (unsigned) {
        const source = release.assets.find(item => /^qemu-[0-9a-f]{40}-source\.tar\.gz$/.test(item.name));
        if (!source || !optionalAsset(release, source.name)) continue;
        checksumFor(text, source);
      }
      platforms[platform] = { version, releaseURL, downloadURL: asset.browser_download_url, ...(unsigned ? { unsigned: true } : {}) };
    } catch {
      // Incomplete uploads do not displace a previous verified package.
    }
  }
  return platforms;
}

export async function resolvePlatforms(releases, readChecksums = checksumText) {
  const platforms = {};
  for await (const release of releases) {
    if (release.draft || !/^v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(release.tag_name)) continue;
    const version = release.tag_name.slice(1);
    const needed = Object.entries(platformSuffixes).some(([platform, suffix]) => !platforms[platform] && (
      optionalAsset(release, `Warden-${version}-${suffix}`) ||
      (platform === 'windows' && release.prerelease && optionalAsset(release, `Warden-${version}-windows-amd64-setup-unsigned.exe`))
    ));
    if (!needed) continue;
    let available;
    try { available = platformMetadata(release, await readChecksums(release)); }
    catch (error) {
      console.warn(`Skipping unavailable platform packages in ${release.tag_name}: ${error.message}`);
      continue;
    }
    for (const [platform, entry] of Object.entries(available)) platforms[platform] ||= entry;
    if (Object.keys(platforms).length === Object.keys(platformSuffixes).length) break;
  }
  return platforms;
}

async function publishedReleases() {
  const releases = [];
  let url = `${apiURL}?per_page=100`;
  while (url) {
    const response = await request(url);
    releases.push(...await response.json());
    url = response.headers.get('link')?.match(/<([^>]+)>; rel="next"/)?.[1];
  }
  return releases.sort((a, b) => Date.parse(b.published_at || b.created_at) - Date.parse(a.published_at || a.created_at));
}

async function* taggedReleaseAndOlder(release) {
  yield release;
  // Only missing verified platforms require a history lookup.
  const history = await publishedReleases();
  const index = history.findIndex(item => item.tag_name === release.tag_name);
  if (index >= 0) yield* history.slice(index + 1);
}

async function checksumText(release) {
  const asset = optionalAsset(release, 'SHA256SUMS');
  if (!asset || asset.size > 64 * 1024) throw new Error('Missing complete checksum file');
  const text = await (await request(asset.browser_download_url)).text();
  if (Buffer.byteLength(text) !== asset.size) throw new Error('Checksum file size differs from GitHub metadata');
  return text;
}

async function download(asset, digest, directory) {
  await mkdir(directory, { recursive: true });
  const path = join(directory, asset.name);
  const response = await request(asset.browser_download_url, 15 * 60 * 1000);
  const hash = createHash('sha256');
  let size = 0;
  try {
    await pipeline(Readable.fromWeb(response.body), new Transform({
      transform(chunk, encoding, callback) {
        size += chunk.length;
        if (size > asset.size) return callback(new Error('Release asset exceeds its declared size'));
        hash.update(chunk);
        callback(null, chunk);
      },
    }), createWriteStream(`${path}.part`, { flags: 'wx' }));
    if (size !== asset.size || hash.digest('hex') !== digest) throw new Error(`Downloaded bytes do not match SHA256SUMS: ${asset.name}`);
    const { rename } = await import('node:fs/promises');
    await rename(`${path}.part`, path);
  } finally {
    await rm(`${path}.part`, { force: true });
  }
  console.log(`Verified public download: ${asset.name} (${size} bytes)`);
}

async function main() {
  const { values } = parseArgs({ options: {
    tag: { type: 'string' }, output: { type: 'string', default: 'www/src/data/release.json' },
    'archive-directory': { type: 'string' },
  } });
  let release;
  let releases;
  if (values.tag) {
    release = await (await request(`${apiURL}/tags/${encodeURIComponent(values.tag)}`)).json();
    // A source-only release publishes no application at all. Recognise that by
    // the absence of every distributable name, never by a failed check: an
    // asset that exists but is incomplete, oversized or served from another
    // repository still has to fail, because that is the supply-chain check.
    if (!release.draft && !sourceOnly(release).length) {
      const output = resolve(values.output);
      await mkdir(dirname(output), { recursive: true });
      await writeFile(output, `${JSON.stringify({ version: '', releaseURL: release.html_url || `${repoURL}/releases`, platforms: {} }, null, 2)}\n`);
      console.log(`Website download: ${release.tag_name} publishes source only`);
      if (process.env.GITHUB_OUTPUT) await appendFile(process.env.GITHUB_OUTPUT, 'binaries=false\n');
      return;
    }
    if (process.env.GITHUB_OUTPUT) await appendFile(process.env.GITHUB_OUTPUT, 'binaries=true\n');
    releases = values['archive-directory'] ? [release] : taggedReleaseAndOlder(release);
  } else {
    releases = await publishedReleases();
    release = releases.find(item => {
      try { releaseAssets(item); return true; } catch { return false; }
    });
    // A project has a website before it has downloads. Write the state the
    // page already renders — every platform unavailable, each falling back to
    // the build guide — instead of failing the build. An explicit --tag still
    // has to resolve, so verifying a real release stays strict.
    if (!release) {
      const output = resolve(values.output);
      await mkdir(dirname(output), { recursive: true });
      await writeFile(output, `${JSON.stringify({ version: '', releaseURL: `${repoURL}/releases`, platforms: {} }, null, 2)}\n`);
      console.log('Website download: no published release yet');
      return;
    }
  }
  const { version, archive, source, guestSource } = releaseAssets(release);
  const text = await checksumText(release);
  const digest = archive ? checksumFor(text, archive) : undefined;
  const sourceDigest = checksumFor(text, source);
  const metadata = releaseMetadata(release, text);
  metadata.platforms = await resolvePlatforms(releases, item => item.tag_name === release.tag_name ? text : checksumText(item));
  if (values['archive-directory']) {
    if (archive) await download(archive, digest, values['archive-directory']);
    // The Intel Mac DMG shares the Mihomo source and is verified alongside.
    const intel = optionalAsset(release, `Warden-${version}-macos-amd64.dmg`);
    if (intel) await download(intel, checksumFor(text, intel), values['archive-directory']);
    if (process.env.GITHUB_OUTPUT) await appendFile(process.env.GITHUB_OUTPUT, `macos=${Boolean(archive || intel)}\n`);
    await download(source, sourceDigest, values['archive-directory']);
    if (guestSource) await download(guestSource, checksumFor(text, guestSource), values['archive-directory']);
    await writeFile(join(values['archive-directory'], 'SHA256SUMS'), text);
    for (const url of [metadata.windowsDownloadURL || metadata.windowsPreview?.downloadURL, metadata.linuxDownloadURL, metadata.androidDownloadURL].filter(Boolean)) {
      const asset = release.assets.find(asset => asset.browser_download_url === url);
      await download(asset, checksumFor(text, asset), values['archive-directory']);
    }
  }
  const output = resolve(values.output);
  await mkdir(dirname(output), { recursive: true });
  await writeFile(output, `${JSON.stringify(metadata, null, 2)}\n`);
  console.log(`Website download: Warden ${version}`);
}

// Node reports the entry module by its real path; compare real paths so symlinked checkouts still run.
if (process.argv[1] && realpathSync(fileURLToPath(import.meta.url)) === realpathSync(resolve(process.argv[1]))) {
  main().catch(error => { console.error(error.message); process.exitCode = 1; });
}
