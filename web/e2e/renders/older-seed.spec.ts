import { existsSync, mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { expect, test } from './fixture-page';
import { OLDER_SEED, SEEDED, olderSeedSentence, seedInstance } from './older-seed';

/**
 * What a pass says when its seed is refused (older-seed.ts, SRF-SHOTKEYAGE-1), on a state folder of its own: no stack, no browser page,
 * milliseconds. Run once, in Chromium: the set-up is no engine's.
 */

test.beforeEach(({ browserName }) => {
  test.skip(browserName !== 'chromium', 'the set-up is the same in every engine');
});

const refused = async (): Promise<void> => {
  throw new Error('publish inventory 0.1.0: 409 the version exists');
};

const failure = (state: string): Promise<string> =>
  seedInstance(state, refused).then(
    () => 'the seed ended well',
    (err: unknown) => (err instanceof Error ? err.message : String(err)),
  );

test('a refused seed names an older one only on an instance that holds a seed, below its own error', async () => {
  const state = test.info().outputPath('state');
  mkdirSync(state, { recursive: true });

  expect(await failure(state)).toBe('publish inventory 0.1.0: 409 the version exists');
  expect(existsSync(join(state, SEEDED))).toBe(false);
  expect(existsSync(join(state, OLDER_SEED))).toBe(false);

  await seedInstance(state, async () => {});
  expect(existsSync(join(state, SEEDED))).toBe(true);

  const said = await failure(state);
  expect(said).toContain('publish inventory 0.1.0: 409 the version exists');
  expect(said.endsWith(`\n\n${olderSeedSentence}`)).toBe(true);
  expect(existsSync(join(state, OLDER_SEED))).toBe(true);

  await seedInstance(state, async () => {});
  expect(existsSync(join(state, OLDER_SEED))).toBe(false);
});
