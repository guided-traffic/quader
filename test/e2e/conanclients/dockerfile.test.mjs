// The check of the Conan client image's Dockerfile (dockerfile.mjs), run by `make pins-test`: no network, milliseconds.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { dockerfileProblems } from './dockerfile.mjs';

const text = readFileSync(new URL('Dockerfile', import.meta.url), 'utf8');
const option = ' --require-hashes --constraint';
const missing = ['Dockerfile: the pip install does not check every download (--require-hashes)'];

test('the Dockerfile has no problem', () => {
  assert.deepEqual(dockerfileProblems(text), []);
});

test('the option counts on the pip install alone, not in a comment', () => {
  const without = text.replace(option, ' --constraint');
  assert.notEqual(without, text);
  assert.match(without, /^# .*--require-hashes/m);
  assert.deepEqual(dockerfileProblems(without), missing);
});

test('the option may stand on a line the pip install continues on, not in the next command', () => {
  assert.deepEqual(dockerfileProblems(text.replace(option, ` \\\n       ${option}`)), []);
  assert.deepEqual(dockerfileProblems(text.replace(option, ' --constraint').replace('pip check;', 'pip check --require-hashes ;')), missing);
});
