// SPDX-License-Identifier: AGPL-3.0-or-later
// Checks the web app's translations: every language has every key with the
// same placeholders, and every literal t('key') used in the code exists.
// Run: node scripts/check-web.mjs
import { readFileSync, readdirSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..', 'web', 'static', 'js');
const { dictionaries } = await import(join(root, 'i18n.js'));
const en = dictionaries.en;
const problems = [];
const ph = (s) => (s.match(/\{\w+\}/g) || []).sort().join();

for (const [lang, dict] of Object.entries(dictionaries)) {
  if (lang === 'en') continue;
  for (const k of Object.keys(en)) {
    if (!(k in dict)) problems.push(`${lang}: missing "${k}"`);
    else if (ph(dict[k]) !== ph(en[k])) problems.push(`${lang}: placeholders of "${k}" differ from English`);
  }
  for (const k of Object.keys(dict)) if (!(k in en)) problems.push(`${lang}: "${k}" is not in English`);
}

for (const f of readdirSync(root).filter((f) => f.endsWith('.js'))) {
  const src = readFileSync(join(root, f), 'utf8');
  for (const m of src.matchAll(/\bt\('([a-zA-Z0-9_.]+)'/g)) {
    if (!m[1].endsWith('.') && !(m[1] in en)) problems.push(`${f}: t('${m[1]}') has no translation`);
  }
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log(`web i18n ok: ${Object.keys(en).length} keys in ${Object.keys(dictionaries).length} languages`);
