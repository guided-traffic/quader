import { describe, expect, it } from 'vitest';
import { RepositoryDestinations } from './destinations';
import { BadgeHost, BadgeTarget, badgeAddress, badgeHosts, badgeSnippet, pageAddress, previewAddress } from './status-badges';

// The snippet of the panel Badge (api-and-ui.md R-API-087): the addresses at both doors, the Markdown and the HTML, and which hosts a
// snippet names. Pure functions, microseconds.

const UI: BadgeTarget = { repository: 'web/npm-local', format: 'npm', name: '@team-a/ui', version: null };
const IMAGE: BadgeTarget = { repository: 'web/docker', format: 'oci', name: 'portal/web', version: '1.4.0' };
const MAIN: BadgeHost = { base: 'https://quader.example.com', door: 'main' };
const BASTION: BadgeHost = { base: 'https://packages.example.com', door: 'bastion' };

function destinations(over: Partial<RepositoryDestinations>): RepositoryDestinations {
  return { main: 'https://quader.internal.example', bastions: [], ...over };
}

describe('the status badges of a public package (R-API-087)', () => {
  it('names the picture at the main installation and at a Bastion, the newest version or a pinned one', () => {
    expect(badgeAddress(MAIN, UI, 'vulnerabilities')).toBe(
      'https://quader.example.com/api/v1/projects/web/repositories/npm-local/badges/vulnerabilities.svg?package=@team-a/ui',
    );
    expect(badgeAddress(BASTION, IMAGE, 'malware')).toBe(
      'https://packages.example.com/ui/data/v1/projects/web/repositories/docker/badges/malware.svg?package=portal/web&version=1.4.0',
    );
    expect(previewAddress('main', UI, 'signature')).toBe('/api/v1/projects/web/repositories/npm-local/badges/signature.svg?package=@team-a/ui');
    expect(previewAddress('bastion', UI, 'signature')).toBe('/ui/data/v1/projects/web/repositories/npm-local/badges/signature.svg?package=@team-a/ui');
    expect(badgeAddress(MAIN, { ...IMAGE, version: '1.0.0+build.1' }, 'malware')).toContain('&version=1.0.0%2Bbuild.1');
  });

  it("links to the package's page, or the version's", () => {
    expect(pageAddress(MAIN, UI)).toBe('https://quader.example.com/ui/projects/web/packages/npm/@team-a/ui');
    expect(pageAddress(BASTION, IMAGE)).toBe('https://packages.example.com/ui/projects/web/packages/oci/portal/web@1.4.0');
  });

  it('writes the Markdown and the HTML of each check, the picture wrapped in the link', () => {
    expect(badgeSnippet(BASTION, { ...IMAGE, version: null }, 'vulnerabilities', 'markdown')).toBe(
      '[![Vulnerabilities of portal/web](https://packages.example.com/ui/data/v1/projects/web/repositories/docker/badges/vulnerabilities.svg' +
        '?package=portal/web)](https://packages.example.com/ui/projects/web/packages/oci/portal/web)',
    );
    expect(badgeSnippet(MAIN, IMAGE, 'malware', 'html')).toBe(
      '<a href="https://quader.example.com/ui/projects/web/packages/oci/portal/web@1.4.0"><img src="https://quader.example.com/api/v1/projects/web' +
        '/repositories/docker/badges/malware.svg?package=portal/web&amp;version=1.4.0" alt="Malware scan of portal/web"></a>',
    );
    expect(badgeSnippet(MAIN, { ...UI, name: 'a]b' }, 'signature', 'markdown')).toMatch(/^\[!\[Signature of a\\]b\]/);
  });

  it("names the hosts of a distributing Bastion whose web interface is on, else this installation's", () => {
    const partners = [
      { bastion: 'partners', address: 'https://packages.example.com/', webInterface: true },
      { bastion: 'partners', address: 'https://PACKAGES.example.com', webInterface: true },
      { bastion: 'partners', address: 'https://pkgs-eu.example.com', webInterface: true },
    ];
    expect(badgeHosts(destinations({ bastions: partners }), 'https://ignored.example')).toEqual([
      { base: 'https://packages.example.com', door: 'bastion' },
      { base: 'https://pkgs-eu.example.com', door: 'bastion' },
    ]);
    // A Bastion for clients only answers every badge "not found": another Bastion is named, or this installation.
    const quiet = { bastion: 'quiet', address: 'https://quiet.example.com', webInterface: false };
    expect(badgeHosts(destinations({ bastions: [quiet, partners[2]!] }), 'https://ignored.example')).toEqual([
      { base: 'https://pkgs-eu.example.com', door: 'bastion' },
    ]);
    expect(badgeHosts(destinations({ bastions: [quiet] }), 'https://ignored.example')).toEqual([
      { base: 'https://quader.internal.example', door: 'main' },
    ]);
    expect(badgeHosts(destinations({}), 'https://ignored.example')).toEqual([{ base: 'https://quader.internal.example', door: 'main' }]);
    expect(badgeHosts(destinations({ main: null }), 'https://ui.example.com/')).toEqual([{ base: 'https://ui.example.com', door: 'main' }]);
    // The Bastion's application binds no destinations: the Bastion is the door, on the origin it is served from.
    expect(badgeHosts(null, 'https://packages.example.com')).toEqual([{ base: 'https://packages.example.com', door: 'bastion' }]);
  });
});
