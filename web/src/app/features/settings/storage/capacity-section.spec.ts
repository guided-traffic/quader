import { describe, expect, it } from 'vitest';
import { StorageSettings, StorageSettingsApi } from '../../../api/storage-settings-api';
import { FakeStorageSettingsApi } from '../../../api/testing/fakes-storage';
import { SessionStore } from '../../../core/session-store';
import { answerOf, browserStorage, button, renderScreen, text, unavailableReason } from '../../../testing/screen';
import { CapacityNotice } from '../../../shared/capacity-notice';
import { CapacitySection } from './capacity-section';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakeStorageSettingsApi => get(StorageSettingsApi) as FakeStorageSettingsApi;
const TIB = 2 ** 40;

function guard(over: Partial<StorageSettings['capacity']>): StorageSettings {
  return {
    capacity: {
      warnPercent: 80,
      limitPercent: 95,
      declared: { warnPercent: false, limitPercent: false },
      capacityBytes: 5 * TIB,
      usedBytes: 2 * TIB,
      state: 'ok',
      ...over,
    },
    trash: { enabled: true, retentionDays: 14 },
  };
}

describe('The storage settings\' capacity (R-STOR-029)', () => {
  it('R-STOR-029 shows the stored bytes against the capacity and the two levels as values in their fields, and saves a change under the loaded ETag with the trash can as read (R-API-012)', async () => {
    const { root, fixture, get } = await renderScreen(CapacitySection, { inputs: { settings: guard({}), etag: '"4"' } });
    expect(text(root.querySelector('[data-testid="capacity-use"]')!)).toContain('2.0 TiB of 5.0 TiB');
    const warn = root.querySelector<HTMLInputElement>('input[name="capacity-warn"]')!;
    expect(warn.value).toBe('80');
    expect(root.querySelector<HTMLInputElement>('input[name="capacity-limit"]')!.value).toBe('95');
    warn.value = '70';
    await answerOf(fixture, () => warn.dispatchEvent(new Event('input')));
    await answerOf(fixture, () => button(root, /Save changes/).click());
    expect(fake(get).puts).toEqual([
      { settings: { capacity: { warnPercent: 70, limitPercent: 95 }, trash: { enabled: true, retentionDays: 14 } }, etag: '"4"' },
    ]);
  });

  it('R-UI-213 R-STOR-029 keeps a typed level when the page reads the same levels again, and takes stored levels that changed', async () => {
    const { root, fixture } = await renderScreen(CapacitySection, { inputs: { settings: guard({}), etag: '"4"' } });
    const warn = root.querySelector<HTMLInputElement>('input[name="capacity-warn"]')!;
    warn.value = '70';
    await answerOf(fixture, () => warn.dispatchEvent(new Event('input')));
    // A live read and the trash section's save hand the page a new document with the same levels: the typed value stays.
    await answerOf(fixture, () => fixture.componentRef.setInput('settings', { ...guard({ usedBytes: 3 * TIB }), trash: { enabled: false, retentionDays: 7 } }));
    expect(warn.value).toBe('70');
    // Another administrator's save changed the stored levels: the fields show them.
    await answerOf(fixture, () => fixture.componentRef.setInput('settings', guard({ warnPercent: 75, limitPercent: 92 })));
    expect(warn.value).toBe('75');
    expect(root.querySelector<HTMLInputElement>('input[name="capacity-limit"]')!.value).toBe('92');
  });

  it('R-STOR-029 says that nothing is guarded without a stated capacity, and refuses a warning level at the refusal level', async () => {
    const { root, fixture, get } = await renderScreen(CapacitySection, { inputs: { settings: guard({ capacityBytes: null, state: 'none' }) } });
    expect(text(root.querySelector('[data-testid="capacity-none"]')!)).toContain('nothing is guarded');
    const warn = root.querySelector<HTMLInputElement>('input[name="capacity-warn"]')!;
    warn.value = '95';
    await answerOf(fixture, () => warn.dispatchEvent(new Event('input')));
    await answerOf(fixture, () => button(root, /Save changes/).click());
    expect(fake(get).puts).toEqual([]);
    expect(text(root)).toContain('Warn below the share at which uploads are refused.');
  });

  it('R-STOR-029 shows a level the Helm configuration declares read only, with where it is set', async () => {
    const { root } = await renderScreen(CapacitySection, {
      inputs: { settings: guard({ declared: { warnPercent: true, limitPercent: true }, limitPercent: 90 }) },
    });
    const limit = root.querySelector<HTMLInputElement>('input[name="capacity-limit"]')!;
    expect(limit.value).toBe('90');
    expect(unavailableReason(limit)).toContain('config.storage.capacity.limit_percent');
    expect(root.querySelector('button[type="submit"]')).toBeNull();
  });

  it('R-STOR-029 words the warning and the refusal level beside the meter', async () => {
    const warning = await renderScreen(CapacitySection, { inputs: { settings: guard({ usedBytes: 4.3 * TIB, state: 'warning' }) } });
    expect(text(warning.root.querySelector('[data-testid="capacity-use"]')!)).toContain('Nearly full');
    const full = await renderScreen(CapacitySection, { inputs: { settings: guard({ usedBytes: 4.9 * TIB, state: 'limit' }) } });
    expect(text(full.root.querySelector('[data-testid="capacity-use"]')!)).toContain('Uploads refused');
  });
});

describe('The administrators\' notice of the capacity (R-STOR-029)', () => {
  it('R-STOR-029 shows nothing below the warning level and the figures with a link from it', async () => {
    const quiet = await renderScreen(CapacityNotice);
    expect(quiet.root.querySelector('.banner')).toBeNull();
    const near = await renderScreen(CapacityNotice, { setup: (get) => (fake(get).current = guard({ usedBytes: 4.3 * TIB, state: 'warning' })) });
    const banner = near.root.querySelector<HTMLElement>('.banner')!;
    expect(banner.getAttribute('data-severity')).toBe('warning');
    expect(text(banner)).toContain('Storage nearly full.');
    expect(text(banner)).toContain('(86');
    expect(banner.querySelector('a')!.getAttribute('href')).toBe('/admin/settings/storage#capacity');
    const full = await renderScreen(CapacityNotice, { setup: (get) => (fake(get).current = guard({ usedBytes: 4.9 * TIB, state: 'limit' })) });
    expect(full.root.querySelector('.banner')!.getAttribute('data-severity')).toBe('critical');
  });

  it('R-STOR-029 is not read without the permission to read the settings', async () => {
    const r = await renderScreen(CapacityNotice, {
      capabilities: [],
      setup: (get) => (fake(get).current = guard({ usedBytes: 4.9 * TIB, state: 'limit' })),
    });
    expect(r.root.querySelector('.banner')).toBeNull();
  });
});

describe('The capacity section after a recent sign-in (R-API-007, R-UI-042)', () => {
  it('R-UI-042 keeps the level that changed under its own key and fills it in again, once', async () => {
    browserStorage.clear('session');
    const keys = (): string[] => browserStorage.entries('session').map(([k]) => k).filter((k) => k.startsWith('quader.draft:'));
    const first = await renderScreen(CapacitySection, { inputs: { settings: guard({}), etag: '"4"' } });
    const warn = first.root.querySelector<HTMLInputElement>('input[name="capacity-warn"]')!;
    warn.value = '70';
    await answerOf(first.fixture, () => warn.dispatchEvent(new Event('input')));
    await answerOf(first.fixture, () => first.get(SessionStore).markReauthRequired());
    expect(keys()).toEqual(['quader.draft:/#capacity']);

    const again = await renderScreen(CapacitySection, { inputs: { settings: guard({ limitPercent: 92 }), etag: '"5"' } });
    expect(again.root.querySelector<HTMLInputElement>('input[name="capacity-warn"]')!.value).toBe('70');
    expect(again.root.querySelector<HTMLInputElement>('input[name="capacity-limit"]')!.value).toBe('92');
    expect(keys()).toEqual([]);
  });
});
