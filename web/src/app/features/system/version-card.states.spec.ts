import { describe, it } from 'vitest';
import { sampleInfo, sampleReleaseCheck } from '../../api/testing/fakes';
import { ReleaseCheck } from '../../api/system-api';
import { expectState, openInPage } from '../../testing/states';
import { VersionCard } from './version-card';

const RUNNING = { version: 'v0.399.10', builtAt: '2026-12-24T18:02:11Z', revision: '4f1c2a9e0d7b4f1c2a9e0d7b4f1c2a9e0d7b4f1c' };
const NEWEST = { version: 'v0.400.0', releasedAt: '2026-12-25T07:42:26Z', notesUrl: 'https://github.com/guided-traffic/quader/releases/tag/v0.400.0' };

/** The card's longest sentences with and without its second column: a newer version beside mixed replicas, a failed check, and off. */
describe('the card Version of the dashboard in a browser (R-OPS-1080, R-UI-173, R-UI-175)', () => {
  const states: readonly [string, Partial<ReleaseCheck>, Record<string, number>][] = [
    ['version-card-update', { state: 'update_available' }, { 'v0.399.10': 5, 'v0.399.9': 1 }],
    ['version-card-failed', { state: 'failed', reason: 'certificate_unknown_authority' }, { 'v0.399.10': 6 }],
    ['version-card-off', { state: 'off', enabled: false, newest: null, checkedAt: null }, { 'v0.399.10': 6 }],
  ];
  it.each(states)('%s', async (name, check, versions) => {
    await expectState(name, async () => {
      await openInPage(VersionCard, {
        info: sampleInfo({ replicas: { ...sampleInfo().replicas, versions } }),
        check: sampleReleaseCheck({ running: RUNNING, newest: NEWEST, ...check }),
      });
    });
  });
});
