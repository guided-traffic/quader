import { certificateChoices, hostMatches, upstreamHost } from './certificate-choice';

const words = { none: 'None', notFor: (host: string) => `not for ${host}` };
const certificates = [
  { name: 'partner-mtls', hosts: ['registry.partner.example', '*.cdn.partner.example'] },
  { name: 'build-cache', hosts: ['build-cache.corp.example'] },
  { name: 'mirror-any', hosts: ['mirror-?.corp.example'] },
];

describe('the choice of a remote client certificate', () => {
  it('R-REPO-034 a host matches a pattern by the server rule: * any run, ? one character, in lower case', () => {
    expect(hostMatches('registry.partner.example', 'Registry.Partner.Example')).toBe(true);
    expect(hostMatches('*.cdn.partner.example', 'eu.cdn.partner.example')).toBe(true);
    expect(hostMatches('*.cdn.partner.example', 'cdn.partner.example')).toBe(false);
    expect(hostMatches('mirror-?.corp.example', 'mirror-2.corp.example')).toBe(true);
    expect(hostMatches('mirror-?.corp.example', 'mirror-22.corp.example')).toBe(false);
    expect(hostMatches('registry.partner.example', 'registryXpartner.example')).toBe(false);
    expect(upstreamHost(' https://[::1]:8443/npm/ ')).toBe('::1');
    expect(upstreamHost('not a url')).toBe('');
  });

  it('R-REPO-034 offers the certificates that fit the upstream host with their hosts, and keeps a stored one that fits none, marked', () => {
    const labels = (stored: string, url: string) => certificateChoices(certificates, stored, url, words).map((o) => `${o.label}${o.unmatched ? ' !' : ''}`);
    expect(labels('', 'https://eu.cdn.partner.example/npm/')).toEqual(['None', 'partner-mtls (registry.partner.example, *.cdn.partner.example)']);
    expect(labels('build-cache', 'https://registry.partner.example/')).toEqual([
      'None',
      'build-cache (build-cache.corp.example) – not for registry.partner.example !',
      'partner-mtls (registry.partner.example, *.cdn.partner.example)',
    ]);
    // While the URL names no host every certificate is offered; a stored name the list does not hold stays by its name.
    expect(labels('', '')).toHaveLength(4);
    expect(labels('removed-one', 'https://x.example/')).toEqual(['None', 'removed-one']);
    expect(labels('partner-mtls', 'https://x.example/')[1]).toContain('not for x.example');
  });
});
