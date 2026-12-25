// Check the emitted pages, not just the configuration: catch missing routes,
// a wrong public base, broken local links, leaked developer paths and download
// buttons that promise something the release does not carry.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../../', import.meta.url));
const { languages } = await import(new URL('../src/i18n/languages.ts', import.meta.url).href)
  .catch(() => ({ languages: null }))
  .then(module => module.languages ? module : { languages: [{ code: 'en' }, { code: 'zh' }] });
const codes = languages.map(language => language.code);
const [defaultCode] = codes;

// The site's languages are the ones with copy written for them, so they must
// also be the ones the README offers. A language that drifts out of one list
// and not the other leaves a dead link in the other direction.
const readme = fs.readFileSync(path.join(root, 'README.md'), 'utf8');
const menu = readme.split('\n').find(line => line.includes('README.zh-CN.md'));
assert.ok(menu, 'README language navigation is missing');
assert.ok(/(^|[\s·|>])English([\s·|<]|$)/.test(menu), 'README navigation does not name English as its own language');

const site = (process.env.SITE_URL || 'https://arthurpanhku.me').replace(/\/$/, '');
const base = process.env.SITE_BASE || '/MarchWarden/';
const dist = path.join(root, 'www/dist');
const measurementId = process.env.PUBLIC_GA_MEASUREMENT_ID?.trim();
const routeFor = code => `${base}${code === defaultCode ? '' : `${code}/`}`;

const htmlFiles = fs.readdirSync(dist, { recursive: true }).filter(file => file.endsWith('.html'));
assert.ok(htmlFiles.length > 0, 'the build produced no pages');
for (const file of htmlFiles) {
  const html = fs.readFileSync(path.join(dist, file), 'utf8');
  assert.ok(!html.includes('claude-cage.com'), `${file}: upstream website URL remains`);
  assert.ok(!html.includes('/Users/'), `${file}: local developer path leaked`);
  if (file !== '404.html') {
    const route = file.replaceAll(path.sep, '/').replace(/index\.html$/, '');
    assert.ok(html.includes(`rel="canonical" href="${site}${base}${route}"`), `${file}: incorrect canonical URL`);
  }
  if (file !== path.join('privacy', 'index.html')) {
    assert.ok(html.includes(`href="${base}privacy/"`), `${file}: analytics disclosure link is missing`);
  }
  const tags = [...html.matchAll(/<script\b[^>]*src="https:\/\/www\.googletagmanager\.com\/gtag\/js\?id=([^"]+)"[^>]*>/g)];
  assert.equal(tags.length, measurementId ? 1 : 0, `${file}: expected one analytics tag only when configured`);
  if (measurementId) {
    assert.equal(tags[0][1], measurementId, `${file}: incorrect analytics destination`);
    assert.ok(/\sasync(?:\s|>)/.test(tags[0][0]), `${file}: analytics must not block page rendering`);
  }
}

const published = JSON.parse(fs.readFileSync(path.join(root, 'www/src/data/release.json'), 'utf8'));
const downloads = published.platforms;
assert.ok(downloads, 'per-platform release metadata is missing');
for (const code of codes) {
  const file = path.join(dist, code === defaultCode ? '' : code, 'index.html');
  assert.ok(fs.existsSync(file), `${code}: the locale route was not emitted`);
  const html = fs.readFileSync(file, 'utf8');
  // The header offers every maintained language as a plain link, so the switch
  // works with no JavaScript and needs no popup.
  const picker = html.match(/<div\b[^>]*class="lang-toggle"[^>]*>([\s\S]*?)<\/div>/)?.[1];
  assert.ok(picker, `${code}: missing language toggle`);
  const options = [...picker.matchAll(/<a\b[^>]*href="([^"]+)"/g)].map(match => match[1]);
  assert.deepEqual(options, codes.map(routeFor), `${code}: incorrect language destinations`);
  assert.equal([...picker.matchAll(/aria-current="page"/g)].length, 1, `${code}: current language must be marked once`);
  assert.ok(!html.includes('<select'), `${code}: system popup selector remains`);
  assert.ok(html.includes('dir="ltr"'), `${code}: incorrect reading direction`);
  for (const match of html.matchAll(/(?:src|href)="(\/[^"#]+)"/g)) {
    assert.ok(match[1].startsWith(base), `${code}: link outside the public base ${match[1]}`);
    const relative = decodeURIComponent(match[1].slice(base.length));
    const target = path.join(dist, relative.endsWith('/') || relative === '' ? `${relative}index.html` : relative);
    assert.ok(fs.existsSync(target), `${code}: broken local asset or link ${match[1]}`);
  }
  // A download button must point at something the release actually carries.
  // With no published package the page offers the build guide instead, and it
  // must not print a version it does not have.
  const section = html.match(/<section\b[^>]*id="download"[^>]*>([\s\S]*?)<\/section>/)?.[1];
  assert.ok(section, `${code}: missing download section`);
  if (downloads.macos) {
    assert.ok(html.includes(`href="${downloads.macos.downloadURL}"`), `${code}: macOS download is missing`);
    assert.ok(section.includes(`CLAUDE WARDEN · v${published.version}`), `${code}: download label must follow published metadata`);
  } else {
    assert.ok(!/CLAUDE WARDEN · v(?!\s|<)/.test(section), `${code}: a version is shown with no published release`);
    assert.ok(html.includes('docs/getting-started.md'), `${code}: no build guide offered while downloads are unavailable`);
  }
  assert.ok(!section.includes('CLAUDE WARDEN · ALPHA'), `${code}: stale release channel label`);
}
console.log(`Checked ${htmlFiles.length} pages for ${codes.join(', ')} at ${site}${base}`);
