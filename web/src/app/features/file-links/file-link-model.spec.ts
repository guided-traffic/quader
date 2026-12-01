import { describe, expect, it } from 'vitest';
import type { FileLink } from '../../api/file-links-api';
import { RepositoryDestinations } from '../../views/packages/destinations';
import { linkAddresses, linkStateWord, linksInOrder } from './file-link-model';

// The model of Share by link (api-and-ui.md R-UI-278): the addresses a link works at, the words of its states, and the order of a
// file's links. Pure functions, microseconds.

const URL_MAIN = 'https://quader.internal.example/files/-/qdr_lnk_7Hq2000000000000000000000000000000000000002Xb9Qa/installer-2.4.1.msi';
/** The link's path below a base URL, as the API's `address` carries it. */
const ADDRESS = new URL(URL_MAIN).pathname;
const LIVE = { url: URL_MAIN, address: ADDRESS };

function destinations(over: Partial<RepositoryDestinations>): RepositoryDestinations {
  return { main: 'https://quader.internal.example', bastions: [], public: false, ...over };
}

function link(id: string, state: FileLink['state']): FileLink {
  return {
    id, path: 'tools/x.msi', name: 'x.msi', hint: 'qdr_lnk_7Hq2', state, createdAt: '2026-12-01T10:00:00Z', createdBy: 'user:alice',
    revokedAt: null, revokedBy: null, downloads: 0, lastUsedAt: null, url: null, address: null,
  };
}

describe('Share by link (R-UI-278)', () => {
  it("lists each distributing Bastion's deployment first, then this installation, once per host", () => {
    const got = linkAddresses(
      LIVE,
      destinations({
        bastions: [
          { bastion: 'partners', address: 'https://packages.example.com/' },
          { bastion: 'partners', address: 'https://PACKAGES.example.com' },
          { bastion: 'mirror', address: 'https://mirror.example.org' },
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

  it("offers this installation's address alone without destinations, and none for a link that is not shown", () => {
    expect(linkAddresses(LIVE, null).map((a) => a.url)).toEqual([LIVE.url]);
    expect(linkAddresses({ url: null, address: null }, destinations({}))).toEqual([]);
  });

  it('words the three states and lists the live links first', () => {
    expect(['active', 'revoked', 'fileDeleted'].map((s) => linkStateWord(s as FileLink['state']))).toEqual(['Active', 'Revoked', 'File deleted']);
    const ordered = linksInOrder([link('a', 'revoked'), link('b', 'active'), link('c', 'fileDeleted'), link('d', 'active')]);
    expect(ordered.map((l) => l.id)).toEqual(['b', 'd', 'a', 'c']);
  });
});
