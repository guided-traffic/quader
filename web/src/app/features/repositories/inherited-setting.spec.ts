import { describe, expect, it, vi } from 'vitest';
import { EMPTY_UPSTREAM, upstreamOf } from './upstream-model';
import { InheritedSetting } from './inherited-setting';
import { answerOf, renderScreen, text } from '../../testing/screen';

describe('A setting that follows the installation, and the cache\'s expiry of a remote (R-UI-084)', () => {
  it('R-UI-084 names the installation\'s figure as the value of the choice, and starts a value of its own at it', async () => {
    const { root, fixture } = await renderScreen(InheritedSetting, {
      inputs: { pointer: '/oci/untaggedManifestRetentionDays', controlId: 'f-oci-untagged', label: 'Keep untagged images (days)', value: undefined },
    });
    expect(text(root.querySelector('option[value="installation"]')!)).toBe('The installation\'s value (90 days)');
    expect(root.querySelector('input')).toBeNull();
    const emit = vi.spyOn(fixture.componentInstance.valueChange, 'emit');
    const select = root.querySelector('select')!;
    select.value = 'own';
    await answerOf(fixture, () => select.dispatchEvent(new Event('change')));
    expect(emit).toHaveBeenCalledWith(90);
  });

  it('R-UI-084 keeps every cached file unless a period is chosen, and sends a period in hours', () => {
    const defaults = { url: null, metadataTtlSeconds: null, notFoundTtlSeconds: null, maxArtifactBytes: null, presets: [], own: [] };
    expect((upstreamOf(EMPTY_UPSTREAM, defaults, 'sparse')['cache'] as object | undefined) ?? {}).toEqual({});
    expect(upstreamOf({ ...EMPTY_UPSTREAM, unusedRetentionDays: 90 }, defaults, 'sparse')['cache']).toEqual({ unusedRetentionHours: 2160 });
  });
});
