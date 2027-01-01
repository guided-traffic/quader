import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { CiAccountsApi } from '../api/ci-accounts-api';
import { FakeCiAccountsApi, renewOffer } from '../api/testing/fakes-ci-accounts';
import { BrowserNavigation } from '../core/browser-navigation';
import { CiConnect, connectHref } from './ci-connect';

describe('The address of a connect (R-AUTH-047)', () => {
  it('R-AUTH-047 the way back is added to the address the server gave, whose key stays', () => {
    const back = '/ui/en/admin/ci/gh/mappings/new?pick=1&issuer=gh';
    expect(connectHref('/auth/connect/gh/start?key=a-_1', back)).toBe(`/auth/connect/gh/start?key=a-_1&return_to=${encodeURIComponent(back)}`);
    expect(connectHref('/auth/connect/gh/start', '/ui/')).toBe('/auth/connect/gh/start?return_to=%2Fui%2F');
    expect(new URLSearchParams(connectHref('/auth/connect/gh/start?key=k&return_to=%2Fui%2Fold', back).split('?', 2)[1]).getAll('return_to')).toEqual([back]);
  });

  it('R-AUTH-047 a connect starts at the address read at the press, and at the one of the page where that read fails', async () => {
    const assign = vi.fn();
    const api = new FakeCiAccountsApi();
    TestBed.configureTestingModule({ providers: [{ provide: CiAccountsApi, useValue: api }, { provide: BrowserNavigation, useValue: { assign } }] });
    const ofThePage = api.offerResult.items[0]!;
    renewOffer(api);
    await TestBed.inject(CiConnect).start(ofThePage, '/ui/');
    expect(assign).toHaveBeenLastCalledWith('/auth/connect/github/start?key=of-the-new-session&return_to=%2Fui%2F');
    vi.spyOn(api, 'offer').mockRejectedValue(new Error('offline'));
    await TestBed.inject(CiConnect).start(ofThePage, '/ui/');
    expect(assign).toHaveBeenLastCalledWith('/auth/connect/github/start?key=of-this-session&return_to=%2Fui%2F');
  });
});
