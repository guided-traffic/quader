import { existsSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

/**
 * A render instance keeps its data between passes, and a version is published once: a seed whose bytes for it differ from an older
 * seed's is refused (docs/developer/web-ui.md#renders-of-every-screen). Two files of the instance's state folder say so, and both end
 * with its data (`make ui-dev-down PURGE=1`).
 */

/** Written when a seed ends well: the instance holds a seed's data. */
export const SEEDED = 'renders-seeded';
/** Written when a seed fails on an instance that holds one; hack/lander/gate.sh reads it. */
export const OLDER_SEED = 'renders-older-seed';

export const olderSeedSentence = 'This instance holds what an older seed wrote. End it with `make ui-dev-down PURGE=1` and run again.';

/** Runs the seed of a pass on the instance whose state folder is `state`; its first error stands above the sentence. */
export async function seedInstance(state: string, seed: () => Promise<void>): Promise<void> {
  rmSync(join(state, OLDER_SEED), { force: true });
  try {
    await seed();
  } catch (err) {
    if (!existsSync(join(state, SEEDED))) throw err;
    writeFileSync(join(state, OLDER_SEED), '');
    const first = err instanceof Error ? (err.stack ?? err.message) : String(err);
    throw new Error(`${first}\n\n${olderSeedSentence}`);
  }
  writeFileSync(join(state, SEEDED), '');
}
