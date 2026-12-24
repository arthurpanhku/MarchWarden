// The site's copy, per language. The content itself lives in copy.ts; this
// module only joins it to the shared interface labels in languages.ts.
//
// It used to parse README.md for roughly thirty fields and threw when the
// document's shape changed, which made the project's front page answerable to
// a parser. Nothing here reads a README any more.
export { languages, type WardenLocale } from './languages';

import { languages, type WardenLocale } from './languages';
import { siteCopy } from './copy';

// Language-neutral, so it is not part of siteCopy.
export { buildCommand } from './copy';

export const locales = languages.map(language => language.code);

export const wardenCopy = Object.fromEntries(
  languages.map(language => [language.code, { ...language, ...siteCopy[language.code] }]),
) as Record<WardenLocale, typeof languages[number] & typeof siteCopy['en']>;
