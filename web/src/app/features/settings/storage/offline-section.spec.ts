import { describe, expect, it } from 'vitest';
import { ApiError } from '../../../api/problem';
import { ProxyOfflineApi } from '../../../api/proxy-offline-api';
import { FakeProxyOfflineApi } from '../../../api/testing/fakes-storage';
import { Confirm, ConfirmData } from '../../../shared/confirm-dialog';
import { button, renderScreen, settle, text } from '../../../testing/screen';
import { OfflineSection } from './offline-section';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakeProxyOfflineApi => get(ProxyOfflineApi) as FakeProxyOfflineApi;
const writer = ['settings:read', 'settings:write'];

/** A confirmation that records what it was asked and answers as told. */
function confirming(answer: boolean): { asked: ConfirmData[]; provider: { provide: typeof Confirm; useValue: unknown } } {
  const asked: ConfirmData[] = [];
  return { asked, provider: { provide: Confirm, useValue: { ask: async (d: ConfirmData) => (asked.push(d), answer ? { checked: false } : null) } } };
}

describe('The storage settings\' offline mode (R-REPO-031, R-UI-034)', () => {
  it('R-UI-034 switching remotes off asks first and saves under the ETag it read; cancelled, nothing is sent', async () => {
    const no = confirming(false);
    const cancelled = await renderScreen(OfflineSection, { capabilities: writer, providers: [no.provider] });
    expect(text(cancelled.root.querySelector('[data-testid="offline-status"]')!)).toContain('Remote repositories fetch from their upstreams.');
    cancelled.root.querySelector<HTMLInputElement>('[data-testid="offline-enabled"] input')!.click();
    await settle(cancelled.fixture);
    button(cancelled.root, /Save changes/).click();
    await settle(cancelled.fixture);
    expect(no.asked.map((d) => d.title)).toEqual(['Stop every remote repository?']);
    expect(fake(cancelled.get).puts).toEqual([]);

    const yes = confirming(true);
    const { root, fixture, get } = await renderScreen(OfflineSection, { capabilities: writer, providers: [yes.provider] });
    root.querySelector<HTMLInputElement>('[data-testid="offline-enabled"] input')!.click();
    const reason = root.querySelector<HTMLInputElement>('input[name="offline-reason"]')!;
    reason.value = 'upstream incident';
    reason.dispatchEvent(new Event('input'));
    await settle(fixture);
    button(root, /Save changes/).click();
    await settle(fixture);
    expect(fake(get).puts).toEqual([{ input: { enabled: true, reason: 'upstream incident' }, etag: '"1"' }]);
    expect(text(root.querySelector('[data-testid="offline-status"]')!)).toContain('No remote repository contacts its upstream');
    expect(text(root.querySelector('[data-testid="offline-changed"]')!)).toContain('by ada');
  });

  it('R-UI-034 switching back on sends at once, and a change made meanwhile is shown, not overwritten', async () => {
    const yes = confirming(true);
    const { root, fixture, get } = await renderScreen(OfflineSection, {
      capabilities: writer,
      providers: [yes.provider],
      setup: (get) => {
        fake(get).current = { ...fake(get).current, enabled: true, reason: 'incident', changedBy: 'user:ada' };
        fake(get).failure = new ApiError(412, { code: 'precondition_failed', detail: 'The global offline switch changed since you loaded it; reload it and try again.' }, null);
      },
    });
    root.querySelector<HTMLInputElement>('[data-testid="offline-enabled"] input')!.click();
    await settle(fixture);
    button(root, /Save changes/).click();
    await settle(fixture);
    expect(yes.asked).toEqual([]);
    expect(fake(get).puts.map((p) => p.input.enabled)).toEqual([false]);
    expect(text(root)).toContain('changed since you loaded it');
  });

  it('R-REPO-031 the configuration\'s offline mode is stated and offers no switch; a reader sees the state and the reason', async () => {
    const config = await renderScreen(OfflineSection, {
      capabilities: writer,
      setup: (get) => (fake(get).current = { ...fake(get).current, fromConfiguration: true }),
    });
    expect(text(config.root.querySelector('[data-testid="offline-status"]')!)).toContain('cannot be switched off here');
    expect(config.root.querySelector('form')).toBeNull();

    const reader = await renderScreen(OfflineSection, {
      capabilities: ['settings:read'],
      setup: (get) => (fake(get).current = { ...fake(get).current, enabled: true, reason: 'upstream incident', changedBy: 'user:ada' }),
    });
    expect(reader.root.querySelector('form')).toBeNull();
    expect(text(reader.root.querySelector('[data-testid="offline-reason"]')!)).toContain('upstream incident');
  });
});
