import { defineConfig } from 'astro/config';
export default defineConfig({
  // The published site lives under the project path on GitHub Pages. Both are
  // overridable so a fork, a preview or a custom domain can set its own.
  site: process.env.SITE_URL || 'https://arthurpanhku.me',
  base: process.env.SITE_BASE || '/MarchWarden/',
  trailingSlash: 'always',
  server: { port: 4822 },
  build: { inlineStylesheets: 'auto' },
});
