import { describe, expect, it } from 'vitest';
import type { FileLink } from '../../api/file-links-api';
import { RepositoryDestinations } from '../../views/packages/destinations';
import { linkAddresses, linkShowable, linkStateReason, linkStateWord } from './file-link-model';

// The model of Share by link (api-and-ui.md R-UI-278): the addresses a link works at and the words of its states. Pure functions,
// microseconds.

const URL_MAIN = 'https://quader.internal.example/files/-/qdr_lnk_7Hq2000000000000000000000000000000000000002Xb9Qa/installer-2.4.1.msi';
/** The link's path below a base URL, as the API's `address` carries it. */
const ADDRESS = new URL(URL_MAIN).pathname;
const LIVE = { url: URL_MAIN, address: ADDRESS };

function destinations(over: Partial<RepositoryDestinations>): RepositoryDestinations {
  return { main: 'https://quader.internal.example', bastions: [], ...over };
}

function link(id: string, state: FileLink['state'], createdByCaller = true): FileLink {
  return {
    id, path: 'tools/x.msi', name: 'x.msi', hint: 'qdr_lnk_7Hq2', state, createdAt: '2026-12-01T10:00:00Z', createdBy: 'user:alice',
    createdByCaller, revokedAt: null, revokedBy: null, downloads: 0, lastUsedAt: null,
  };
}

describe('Share by link (R-UI-278)', () => {
  it("lists each distributing Bastion's deployment first, then this installation, once per host", () => {
    const got = linkAddresses(
      LIVE,
      destinations({
        bastions: [
          { bastion: 'partners', address: 'https://packages.example.com/', webInterface: true },
          { bastion: 'partners', address: 'https://PACKAGES.example.com', webInterface: true },
          { bastion: 'mirror', address: 'https://mirror.example.org', webInterface: false },
        ],
      }),
    );
    expect(got.map((a) => [a.url, a.bastion])).toEqual([
      [`https://packages.example.com${ADDRESS}`, true],
      [`https://mirror.example.org${ADDRESS}`, true],
      [LIVE.url, false],
    ]);
    expect(got[0]?.label).toContain('partners');
    expect(got[2]?.label).toContain('quader.internal.example');
  });

  it("offers this installation's address alone without destinations", () => {
    expect(linkAddresses(LIVE, null).map((a) => a.url)).toEqual([LIVE.url]);
  });

  it('R-EP-005 lists the Bastions alone where no host of the installation can be named', () => {
    const bastions = [{ bastion: 'partners', address: 'https://packages.example.com', webInterface: true }];
    const nowhere = { url: null, address: ADDRESS };
    expect(linkAddresses(nowhere, destinations({ bastions })).map((a) => a.url)).toEqual([`https://packages.example.com${ADDRESS}`]);
    expect(linkAddresses(nowhere, null)).toEqual([]);
  });

  it('words the four states', () => {
    expect(['active', 'creatorWithoutAccess', 'revoked', 'fileDeleted'].map((s) => linkStateWord(s as FileLink['state']))).toEqual([
      'Active',
      'Paused',
      'Revoked',
      'File deleted',
    ]);
  });

  it('R-UI-278 says why a link whose creator can no longer download or publish is paused, and nothing for another state', () => {
    expect(linkStateReason('creatorWithoutAccess')).toBe('The person who created it can no longer download or publish this file. It opens again when they can.');
    expect(['active', 'revoked', 'fileDeleted'].map((s) => linkStateReason(s as FileLink['state']))).toEqual([null, null, null]);
  });

  it("R-UI-278 shows again only the caller's own live link", () => {
    expect(linkShowable(link('a', 'active'))).toBe(true);
    expect(linkShowable(link('b', 'active', false))).toBe(false);
    expect(linkShowable(link('c', 'creatorWithoutAccess'))).toBe(false);
    expect(linkShowable(link('d', 'revoked'))).toBe(false);
  });
});
