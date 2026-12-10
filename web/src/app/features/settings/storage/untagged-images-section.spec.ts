import { describe, expect, it } from 'vitest';
import { OciSettingsApi } from '../../../api/oci-settings-api';
import { FakeOciSettingsApi } from '../../../api/testing/fakes-storage';
import { answerOf, button, renderScreen, unavailableReason } from '../../../testing/screen';
import { UntaggedImagesSection } from './untagged-images-section';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakeOciSettingsApi => get(OciSettingsApi) as FakeOciSettingsApi;

describe('The storage settings\' untagged images (R-OCI-018)', () => {
  it('R-OCI-018 shows the installation\'s retention as a value in its field and saves a change', async () => {
    const { root, fixture, get } = await renderScreen(UntaggedImagesSection);
    const field = root.querySelector<HTMLInputElement>('input[name="untagged-days"]')!;
    expect(field.value).toBe('90');
    field.value = '30';
    await answerOf(fixture, () => field.dispatchEvent(new Event('input')));
    await answerOf(fixture, () => button(root, /Save changes/).click());
    expect(fake(get).puts).toEqual([30]);
  });

  it('R-OCI-018 shows a retention the Helm configuration declares read only, with where it is set, and offers no save', async () => {
    const { root } = await renderScreen(UntaggedImagesSection, {
      setup: (get) => (fake(get).current = { untaggedManifestRetentionDays: 14, declared: true }),
    });
    const field = root.querySelector<HTMLInputElement>('input[name="untagged-days"]')!;
    expect(field.value).toBe('14');
    expect(unavailableReason(field)).toContain('Set in the Helm configuration (config.oci.untagged_manifest_retention).');
    expect(root.querySelector('button[type="submit"]')).toBeNull();
  });
});
