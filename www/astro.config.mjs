import { defineConfig } from 'astro/config';
export default defineConfig({
  // The site has its own host, so it lives at the root rather than under a
  // project path. That also takes the repository's name out of every URL:
  // renaming the repository moved the Pages path once already and broke every
  // asset and link on the published site. Both stay overridable so a fork or
  // a preview can set its own.
  site: process.env.SITE_URL || 'https://marchwarden.arthurpanhku.me',
  base: process.env.SITE_BASE || '/',
  trailingSlash: 'always',
  server: { port: 4822 },
  build: { inlineStylesheets: 'auto' },
});
