// The guard of a render pass against the internet (scripts/render-egress.mjs, Q-UI-2149), on a log of a few lines in the shape quader
// writes: the requests to this machine pass, one to a public registry fails with the call of the screen that asked it.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { line, ownHost, publicRequests } from './render-egress.mjs';

const upstream = (url, over = {}) =>
  JSON.stringify({ time: '2026-12-15T01:01:20.000Z', level: 'INFO', msg: 'upstream request completed', log: 'upstream', purpose: 'remote', method: 'GET', url, status: 200, error: null, repo: null, ...over });
const call = (trace, path, status) => JSON.stringify({ time: '2026-12-15T01:01:30.000Z', level: 'INFO', msg: 'request completed', log: 'request', method: 'GET', path, status, trace_id: trace });

test('a render pass whose server asked only this machine passes', () => {
  const log = [
    'migrations: up to date',
    upstream('https://127.0.0.1:28533/quader-blobs/quader/_probe/x', { purpose: 'objectstore' }),
    upstream('https://localhost:19290/.well-known/openid-configuration', { purpose: 'oidc_discovery' }),
    upstream('https://localhost:4400/api/npm/platform/npm-docs-source/left-pad', { repo: 'web-frontend/npm-docs-cache' }),
    upstream('https://[::1]:19280/v2/', { purpose: 'remote' }),
  ].join('\n');
  assert.deepEqual(publicRequests(log), []);
});

test('a render pass whose server asked a public registry fails, with the call of the screen that asked it', () => {
  const log = [
    call('t1', '/api/v1/projects/platform/repositories/galaxy/upstream/levels', 504),
    upstream('https://galaxy.ansible.com/api/v3/plugin/ansible/search/collection-versions/?limit=200', {
      repo: 'platform/galaxy',
      status: 0,
      error: 'context deadline exceeded',
      trace_id: 't1',
    }),
    upstream('https://registry.npmjs.org/lodash', { repo: 'web-frontend/npmjs', trace_id: 'none-logged' }),
  ].join('\n');
  const found = publicRequests(log);
  assert.equal(found.length, 2);
  assert.equal(found[0].call, 'GET /api/v1/projects/platform/repositories/galaxy/upstream/levels answered 504');
  assert.equal(found[0].outcome, 'context deadline exceeded');
  assert.equal(found[1].call, null);
  assert.match(line(found[0]), /remote of platform\/galaxy: GET https:\/\/galaxy\.ansible\.com\/.* \(context deadline exceeded\), asked by GET \/api\/v1\/.*\/upstream\/levels answered 504$/);
});

test("this machine's hosts are loopback and localhost, and a name that only starts like one is not", () => {
  for (const h of ['localhost', 'LOCALHOST', 'app.localhost', '127.0.0.1', '127.3.2.1', '[::1]', '::1']) assert.ok(ownHost(h), h);
  for (const h of ['localhost.example.com', '127.0.0.1.nip.io', 'galaxy.ansible.com', '10.0.0.1', '::2']) assert.ok(!ownHost(h), h);
});
