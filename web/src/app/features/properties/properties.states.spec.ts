import { describe, it } from 'vitest';
import { ApiError } from '../../api/problem';
import { PropertiesApi } from '../../api/properties-api';
import { FAKE_RESERVED, FakePropertiesApi, propertySet } from '../../api/testing/fakes-properties';
import { Get, REQUEST_ID, click, expectState, failNext, openDialog, quiet } from '../../testing/states';
import { PropertiesDialog, PropertiesDialogData } from './properties-dialog';

/**
 * **Edit properties** (storage.md R-STOR-020, R-STOR-021, Q-UI-1841), as the block opens it (item-properties.ts `edit`, width 44 rem): a
 * file of a repository with two sets, its own keys in the sets' forms (one of a list, several of a list, free with a long value), the
 * sets' keys not set yet offered; a folder with the box for everything below; the editor's refusal of a reserved key; the server's
 * refusal, whole.
 */
const file: PropertiesDialogData = {
  repository: 'customer-portal-release-delivery/signed-release-artifacts',
  path: 'releases/2026.12/customer-portal-installer-2026.12.0-windows-x86_64.msi',
  folder: false,
  own: [
    { key: 'qa.status', values: ['passed'] },
    { key: 'targets', values: ['linux', 'darwin'] },
    { key: 'release.notes-url', values: ['https://git.example.invalid/platform/customer-portal/-/releases/2026.12.0#installer-changes'] },
  ],
  reservedPrefixes: FAKE_RESERVED,
};

const sets = (get: Get): void => {
  (get(PropertiesApi) as FakePropertiesApi).sets_ = [
    propertySet({ repositories: [file.repository] }),
    propertySet({
      name: 'compliance',
      description: 'What the release review records.',
      properties: [
        { property: 'compliance.reviewed-by', valueType: 'any', defaultValue: null, allowedValues: [] },
        { property: 'compliance.export-control', valueType: 'single', defaultValue: 'not-restricted', allowedValues: ['not-restricted', 'restricted'] },
      ],
      repositories: [file.repository],
    }),
  ];
};

const refusal = new ApiError(
  422,
  { code: 'property_values_exceeded', status: 422, detail: 'The item holds more than 1,000 values: releases/2026.12/customer-portal-installer-2026.12.0-windows-x86_64.msi.', requestId: REQUEST_ID },
  REQUEST_ID,
);

describe('the editor of properties in a browser (R-STOR-020, R-STOR-021, R-UI-042, R-UI-173, R-UI-175)', () => {
  it("a file's keys in the sets' forms, a long value, and the sets' keys offered", async () => {
    await expectState('properties-dialog-file', () => openDialog(PropertiesDialog, { width: '44rem', maxWidth: '95vw', data: file, setup: sets }));
  });

  it('a folder without properties, with the box for everything below', async () => {
    await expectState('properties-dialog-folder', () =>
      openDialog(PropertiesDialog, { width: '44rem', maxWidth: '95vw', data: { ...file, path: 'releases/2026.12', folder: true, own: [] }, setup: sets }),
    );
  });

  it('a folder with more below it than one change reaches', async () => {
    const folder = { ...file, path: 'releases', folder: true };
    await expectState('properties-dialog-folder-too-many', async () => {
      const { panel } = await openDialog(PropertiesDialog, {
        width: '44rem',
        maxWidth: '95vw',
        data: folder,
        setup: (get) => {
          sets(get);
          (get(PropertiesApi) as FakePropertiesApi).below.set(`${folder.repository}\n${folder.path}`, 250_000);
        },
      });
      panel.querySelector<HTMLInputElement>('.props-recursive input[type="checkbox"]')!.click();
      await quiet();
    });
  });

  it('a key below a reserved namespace, refused under its field', async () => {
    await expectState('properties-dialog-reserved', async () => {
      const { panel } = await openDialog(PropertiesDialog, { width: '44rem', maxWidth: '95vw', data: { ...file, own: [] }, setup: sets });
      await click(panel, /Add property/);
      const key = panel.querySelector<HTMLInputElement>('.props-key-input')!;
      key.value = 'npm.deprecated';
      key.dispatchEvent(new Event('input'));
      const value = panel.querySelector<HTMLInputElement>('.props-value-input')!;
      value.value = 'Use 2.0';
      value.dispatchEvent(new Event('input'));
      await quiet();
    });
  });

  it('values with direction marks and their notes, a stored value the set does not allow, and a key with an invisible character refused', async () => {
    const own = [
      { key: 'build.date', values: ['\u0663\u0661\u200f/\u0661\u0662\u200f/\u0662\u0660\u0662\u0666'] },
      { key: 'release.title', values: ['Release 2026.12 \u202e(beta)\u202c', 'Dezember'] },
      { key: 'qa.status', values: ['pas\u200esed'] },
      { key: 'targets', values: ['linux', 'dar\u200ewin'] },
    ];
    await expectState('properties-dialog-direction', async () => {
      const { panel } = await openDialog(PropertiesDialog, { width: '44rem', maxWidth: '95vw', data: { ...file, own }, setup: sets });
      await click(panel, /Add property/);
      const key = panel.querySelector<HTMLInputElement>('.props-key-input')!;
      key.value = 'qa\u2800note';
      key.dispatchEvent(new Event('input'));
      const value = panel.querySelector<HTMLInputElement>('.props-item:last-child .props-value-input')!;
      value.value = 'checked';
      value.dispatchEvent(new Event('input'));
      await quiet();
    });
  });

  it('its refusal by the server, whole, under the rows', async () => {
    await expectState('properties-dialog-refused', async () => {
      const { panel, get } = await openDialog(PropertiesDialog, { width: '44rem', maxWidth: '95vw', data: file, setup: sets });
      failNext(get(PropertiesApi), 'change', refusal);
      await click(panel, /compliance\.export-control/);
      await click(panel, 'Save properties');
    });
  });
});
