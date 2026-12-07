const assert = require('node:assert/strict');
const fs = require('node:fs');
const { test } = require('node:test');
const vm = require('node:vm');

const window = {};
vm.runInNewContext(fs.readFileSync(`${__dirname}/ui/paths.js`, 'utf8'), {
  window, URL, document: { documentElement: { lang: 'en' } }, i18n: (key) => key,
});

const tailnet = { kind: 'tailscale', url: 'https://pc.example.ts.net' };
const direct = { kind: 'extra', url: 'http://192.168.1.42:7460' };
const origin = 'http://127.0.0.1:7460';
const source = addrs => ({ id: 'pc', self: true, addrs });
const paths = window.SyncemPaths;

test('token and drive connection prefer public routes to Tailscale', () => {
  for (const kind of ['relay', 'domain', 'funnel']) {
    const publicRoute = { kind, url: `https://${kind}.example.com` };
    const pc = source([tailnet, direct, publicRoute]);
    assert.equal(paths.connectionAddrs(pc, origin)[0].url, publicRoute.url);
    assert.equal(paths.connectionNode([source([tailnet]), { id: 'public', addrs: [publicRoute] }], origin).id, 'public');
  }
  assert.equal(paths.connectionAddrs(source([direct, tailnet]), origin)[0].url, tailnet.url);
  assert.equal(paths.connectionAddrs(source([]), origin)[0].url, origin);
  assert.equal(paths.connectionAddrs({ id: 'remote', addrs: [] }, origin).length, 0);
});
