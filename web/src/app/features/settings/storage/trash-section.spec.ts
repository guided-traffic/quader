import { describe, expect, it } from 'vitest';
import { StorageSettings, StorageSettingsApi } from '../../../api/storage-settings-api';
import { FakeStorageSettingsApi } from '../../../api/testing/fakes-storage';
import { SessionStore } from '../../../core/session-store';
import { answerOf, browserStorage, button, expectAccessible, renderScreen, text } from '../../../testing/screen';
import { TrashSection } from './trash-section';

// The section Trash of Settings › Storage (storage.md R-STOR-022, Q-STOR-749; api-and-ui.md R-UI-014): on and 14 days as values in their
// fields, saved as the whole document with the capacity's levels as read under the loaded ETag. The component in jsdom, milliseconds.

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakeStorageSettingsApi => get(StorageSettingsApi) as FakeStorageSettingsApi;

const SETTINGS: StorageSettings = {
  capacity: { warnPercent: 70, limitPercent: 90, declared: { warnPercent: false, limitPercent: false }, capacityBytes: null, usedBytes: 0, state: 'none' },
  trash: { enabled: true, retentionDays: 14 },
};

describe('The storage settings\' trash (R-STOR-022)', () => {
  it('R-UI-014 R-STOR-022 shows the trash on for 14 days as values in its fields, and saves a change with the capacity as read under the loaded ETag', async () => {
    const { root, fixture, get } = await renderScreen(TrashSection, { inputs: { settings: SETTINGS, etag: '"7"' } });
    const days = root.querySelector<HTMLInputElement>('input[name="trash-days"]')!;
    expect(days.value).toBe('14');
    const enabled = root.querySelector<HTMLInputElement>('[data-testid="trash-enabled"] input')!;
    expect(enabled.checked).toBe(true);
    expect((root.querySelector('button[type="submit"]') as HTMLButtonElement).disabled).toBe(true);
    await expectAccessible(root);
    days.value = '30';
    await answerOf(fixture, () => days.dispatchEvent(new Event('input')));
    await answerOf(fixture, () => enabled.click());
    await answerOf(fixture, () => button(root, /Save changes/).click());
    expect(fake(get).puts).toEqual([
      { settings: { capacity: { warnPercent: 70, limitPercent: 90 }, trash: { enabled: false, retentionDays: 30 } }, etag: '"7"' },
    ]);
  });

  it('R-STOR-022 refuses a retention outside 0 to 365 days before it asks the server', async () => {
    const { root, fixture, get } = await renderScreen(TrashSection, { inputs: { settings: SETTINGS, etag: '"7"' } });
    const days = root.querySelector<HTMLInputElement>('input[name="trash-days"]')!;
    days.value = '366';
    await answerOf(fixture, () => days.dispatchEvent(new Event('input')));
    await answerOf(fixture, () => button(root, /Save changes/).click());
    expect(fake(get).puts).toEqual([]);
    expect(text(root)).toContain('Enter a whole number of days from 0 to 365.');
  });
});

describe('The trash section after a recent sign-in (R-API-007, R-UI-042)', () => {
  it('R-UI-042 keeps the value that changed under its own key and fills it in again, once, beside what another administrator saved', async () => {
    browserStorage.clear('session');
    const keys = (): string[] => browserStorage.entries('session').map(([k]) => k).filter((k) => k.startsWith('quader.draft:'));
    const first = await renderScreen(TrashSection, { inputs: { settings: SETTINGS, etag: '"7"' } });
    const days = first.root.querySelector<HTMLInputElement>('input[name="trash-days"]')!;
    days.value = '30';
    await answerOf(first.fixture, () => days.dispatchEvent(new Event('input')));
    await answerOf(first.fixture, () => first.get(SessionStore).markReauthRequired());
    expect(keys()).toEqual(['quader.draft:/#trash']);

    const again = await renderScreen(TrashSection, { inputs: { settings: { ...SETTINGS, trash: { enabled: false, retentionDays: 14 } }, etag: '"8"' } });
    expect(again.root.querySelector<HTMLInputElement>('input[name="trash-days"]')!.value).toBe('30');
    expect(again.root.querySelector<HTMLInputElement>('[data-testid="trash-enabled"] input')!.checked).toBe(false);
    expect(keys()).toEqual([]);

    // A section without an edit keeps nothing: another section's save asked for the sign-in.
    const untouched = await renderScreen(TrashSection, { inputs: { settings: SETTINGS, etag: '"7"' } });
    await answerOf(untouched.fixture, () => untouched.get(SessionStore).markReauthRequired());
    expect(keys()).toEqual([]);
  });
});
