import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { ApiError } from '../api/problem';
import { SessionApi } from '../api/session-api';
import { FakeSessionApi, provideFakeApis } from '../api/testing/fakes';
import { PageVisibility } from './page-visibility';
import { EXPIRY_WARNING_MS, SessionExpiry } from './session-expiry';
import { SessionStore } from './session-store';

const MINUTE = 60_000;

async function setup(endsInMs: number) {
  const visible = signal(true);
  TestBed.configureTestingModule({
    providers: [provideRouter([]), ...provideFakeApis(), { provide: PageVisibility, useValue: { visible } }],
  });
  const api = TestBed.inject(SessionApi) as FakeSessionApi;
  const ends = (ms: number): void => {
    api.whoamiResult = {
      principal: { kind: 'user', name: 'alice', id: '00000000-0000-0000-0000-000000000001' },
      credential: { type: 'session', tokenId: null, scope: null, expiresAt: new Date(Date.now() + ms).toISOString() },
    };
  };
  ends(endsInMs);
  const store = TestBed.inject(SessionStore);
  const expiry = TestBed.inject(SessionExpiry);
  await store.load();
  TestBed.tick();
  // Every answer is a new object, as an HTTP answer is.
  const read = api.whoami.bind(api);
  const whoami = vi.spyOn(api, 'whoami').mockImplementation(async () => ({ ...(await read()) }));
  /** Moves the clock, then lets the effects and the read run. */
  const pass = async (ms: number): Promise<void> => {
    await vi.advanceTimersByTimeAsync(ms);
    TestBed.tick();
    await vi.advanceTimersByTimeAsync(0);
    TestBed.tick();
  };
  return { api, store, expiry, whoami, visible, ends, pass };
}

describe('SessionExpiry (R-UI-002, WCAG 2.2.1)', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('R-UI-002 warns five minutes before the end only after whoami confirms it, and Not now puts the warning away', async () => {
    const { expiry, whoami, pass } = await setup(20 * MINUTE);
    expect(expiry.warning()).toBeNull();
    await pass(15 * MINUTE - 1000);
    expect(whoami).not.toHaveBeenCalled();
    await pass(1000);
    expect(whoami).toHaveBeenCalledTimes(1);
    expect(expiry.warning()?.getTime()).toBeGreaterThan(Date.now() + EXPIRY_WARNING_MS - 2000);
    expiry.dismiss();
    expect(expiry.warning()).toBeNull();
  });

  it('R-UI-002 an end moved by later requests plans the next read and shows nothing', async () => {
    const { expiry, whoami, ends, pass } = await setup(20 * MINUTE);
    ends(60 * MINUTE);
    await pass(15 * MINUTE);
    expect(whoami).toHaveBeenCalledTimes(1);
    expect(expiry.warning()).toBeNull();
    // The next read at five minutes before the moved end, which no request moved again: now the warning stands.
    await pass(40 * MINUTE);
    expect(whoami).toHaveBeenCalledTimes(2);
    expect(expiry.warning()).not.toBeNull();
  });

  it('R-UI-002 a read that comes due in a hidden tab waits until the tab is seen', async () => {
    const { expiry, whoami, visible, pass } = await setup(20 * MINUTE);
    visible.set(false);
    await pass(16 * MINUTE);
    expect(whoami).not.toHaveBeenCalled();
    visible.set(true);
    await pass(0);
    expect(whoami).toHaveBeenCalledTimes(1);
    expect(expiry.warning()).not.toBeNull();
  });

  it('R-AUTH-010 the first act of a person who comes back while the warning stands goes on with the session', async () => {
    const { expiry, whoami, ends, pass } = await setup(20 * MINUTE);
    await pass(15 * MINUTE);
    expect(expiry.warning()).not.toBeNull();
    ends(20 * MINUTE);
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'a' }));
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'b' }));
    await pass(0);
    expect(whoami).toHaveBeenCalledTimes(2);
    expect(expiry.warning()).toBeNull();
  });

  it('R-UI-004 at the end the session is read again: an ended one ends the tab\'s session and the warning goes', async () => {
    const { api, store, expiry, pass } = await setup(4 * MINUTE);
    expect(expiry.warning()).not.toBeNull();
    api.whoamiResult = new ApiError(401, { code: 'session_expired' }, null);
    await pass(4 * MINUTE);
    expect(store.ended()).toBe(true);
    expect(expiry.warning()).toBeNull();
  });

  it('R-UI-002 a token or a session without an end shows nothing', async () => {
    const { api, store, expiry, pass } = await setup(MINUTE);
    api.whoamiResult = {
      principal: { kind: 'user', name: 'alice', id: '00000000-0000-0000-0000-000000000001' },
      credential: { type: 'session', tokenId: null, scope: null, expiresAt: null },
    };
    await store.reload();
    await pass(0);
    expect(expiry.warning()).toBeNull();
  });
});
