const assert = require('node:assert/strict');
const fs = require('node:fs');
const { test } = require('node:test');

const tag = /<\/?[a-z][\w:-]*(?=[\s/>])[^<>`]*>/g;
const uiAttribute = /\s(aria-label|aria-description|alt|placeholder|title)\s*=\s*(?:"([^"$]*)"|'([^'$]*)')/g;
const afterTag = /^\s*([^\s'"<>`{}$][^<>`{}$]*?)(?=<|\$\{)/;
const beforeTag = /\}\s*([^\s'"<>`{}$][^<>`{}$]*?)(?=<\/?[a-z][\w:-]*(?=[\s/>]))/g;
const allowedText = new Set(['admin', 'Tailscale', 'macOS:', 'Windows:', 'HTTPS', 'tailscale serve status']);
const examplePlaceholders = new Set(['owner/syncem-theme', '/Photos', 'em.yeu', 'pc.example.com', 'sr1.…', 'http://192.168.1.10:7460']);

function literals(source) {
  const found = [];
  for (const match of source.matchAll(tag)) {
    const end = match.index + match[0].length;
    const text = source.slice(end).match(afterTag)?.[1].trim() ?? '';
    if (/\p{L}/u.test(text) && !allowedText.has(text)) found.push([end, text]);
    for (const attr of match[0].matchAll(uiAttribute)) {
      const [, name, doubleQuoted, singleQuoted] = attr;
      const value = (doubleQuoted ?? singleQuoted).trim();
      if (/\p{L}/u.test(value) && !(name === 'placeholder' && examplePlaceholders.has(value))) {
        found.push([match.index + attr.index, value]);
      }
    }
  }
  for (const match of source.matchAll(beforeTag)) {
    const text = match[1].trim();
    if (/\p{L}/u.test(text) && !allowedText.has(text)) found.push([match.index + 1, text]);
  }
  return found;
}

test('UI markup text uses the translation catalog', () => {
  const failures = [];
  for (const file of fs.readdirSync(`${__dirname}/ui`).filter((name) => name.endsWith('.js'))) {
    const source = fs.readFileSync(`${__dirname}/ui/${file}`, 'utf8');
    for (const [index, text] of literals(source)) {
      const line = source.slice(0, index).split('\n').length;
      failures.push(`web/ui/${file}:${line}: ${JSON.stringify(text)}`);
    }
  }
  assert.equal(failures.length, 0, `Use i18n() for visible markup text:\n${failures.join('\n')}`);
});
