const assert = require('node:assert/strict');
const fs = require('node:fs');
const { test } = require('node:test');
const vm = require('node:vm');

const authScript = fs.readFileSync(`${__dirname}/ui/auth.js`, 'utf8');

async function loginPage({ next, hash, remote = false }) {
  const location = { hash, origin: 'https://member.example' };
  const field = remote ? null : { value: next };
  const status = remote ? { dataset: { next, controls: '["https://control.example"]' } } : null;
  vm.runInNewContext(authScript, {
    location,
    document: {
      querySelectorAll: () => [],
      querySelector: () => field,
      getElementById: (id) => id === 'remote-status' ? status : null,
    },
    SyncemPaths: { reach: async () => ({ url: 'https://control.example' }) },
  });
  if (!remote) return field.value;
  await new Promise(setImmediate);
  return new URL(location.href).searchParams.get('next');
}

test('login form retains the fragment inherited from the protected page', async () => {
  assert.equal(await loginPage({ next: '/__syncem/manage?x=1', hash: '#access' }), '/__syncem/manage?x=1#access');
  assert.equal(await loginPage({ next: '/__syncem/manage#users', hash: '#access' }), '/__syncem/manage#users');
  assert.equal(await loginPage({ next: '/__syncem/manage', hash: '' }), '/__syncem/manage');
});

test('member login passes the original fragment to the control', async () => {
  assert.equal(await loginPage({ next: '/__syncem/manage', hash: '#access', remote: true }), '/__syncem/manage#access');
});
