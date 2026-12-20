import { renderScreen } from '../testing/screen';
import { PackageName } from '../views/packages/package-name';
import { ADDRESS_MARKS, IDENTITY_MARKS, KEY_MARKS, PartsText, VersionText, breakParts, versionParts } from './break-parts';

describe('breakParts', () => {
  it('R-UI-145 an address breaks after its dots, slashes and colons, a run of them staying with the piece before', () => {
    expect(breakParts('https://packages.frankfurt.example.com:8443/bastion/', ADDRESS_MARKS)).toEqual([
      'https://',
      'packages.',
      'frankfurt.',
      'example.',
      'com:',
      '8443/',
      'bastion/',
    ]);
  });

  it('R-UI-145 an audit action\'s key breaks after a dot or an underscore, never inside a word', () => {
    expect(breakParts('bastion.data_key.handed', KEY_MARKS)).toEqual(['bastion.', 'data_', 'key.', 'handed']);
    expect(breakParts('user.groups.claim_missing', KEY_MARKS)).toEqual(['user.', 'groups.', 'claim_', 'missing']);
  });

  it('R-UI-145 a signer\'s identity breaks after a slash, a dot, an at sign or a comma; a word stays whole', () => {
    const url = 'https://gitlab.example.com/web/chart-render-kit//.gitlab-ci.yml@refs/heads/legacy-build';
    const parts = breakParts(url, IDENTITY_MARKS);
    expect(parts.join('')).toBe(url);
    expect(parts).toContain('legacy-build');
    expect(parts).toContain('chart-render-kit//.');
    expect(parts).toContain('yml@');
    expect(breakParts('CN=Example Code Signing CA, O=Example GmbH, C=DE', IDENTITY_MARKS)).toEqual([
      'CN=Example Code Signing CA,',
      ' O=Example GmbH,',
      ' C=DE',
    ]);
  });

  it('R-UI-145 a version kept whole stays one piece in a path wherever it stands as a whole, with the marks after it', () => {
    const path = 'acme.logging.abstractions/2.0.0-preview.1/acme.logging.abstractions.2.0.0-preview.1.nupkg';
    expect(breakParts(path, IDENTITY_MARKS, '2.0.0-preview.1')).toEqual([
      'acme.',
      'logging.',
      'abstractions/',
      '2.0.0-preview.1/',
      'acme.',
      'logging.',
      'abstractions.',
      '2.0.0-preview.1.',
      'nupkg',
    ]);
    expect(breakParts('chart-render-kit/-/chart-render-kit-3.8.0.tgz', IDENTITY_MARKS, '3.8.0')).toEqual([
      'chart-render-kit/',
      '-/',
      'chart-render-kit-',
      '3.8.0.',
      'tgz',
    ]);
    // Inside a word it is no version: "1" in "node-v18" or "v1.2" is cut as usual.
    expect(breakParts('node-v18/v1.2/1.tgz', IDENTITY_MARKS, '1')).toEqual(['node-v18/', 'v1.', '2/', '1.', 'tgz']);
  });

  it('R-UI-145 a short version is one piece; a long one breaks after its dots and hyphens, its numbers together and no short tail', () => {
    expect(versionParts('19.1.0')).toEqual(['19.1.0']);
    expect(versionParts('2026.11.26')).toEqual(['2026.11.26']);
    expect(versionParts('1.0.0-rc.10')).toEqual(['1.0.0-rc.10']);
    expect(versionParts('')).toEqual([]);
    expect(versionParts('1.0.0-beta.20261205.1')).toEqual(['1.0.0-beta.', '20261205.1']);
    expect(versionParts('2.0.0-alpha.1+build.5')).toEqual(['2.0.0-alpha.', '1+build.5']);
    expect(versionParts('sha256:3fa851f63fa8')).toEqual(['sha256:', '3fa851f63fa8']);
    expect(versionParts('3.1.0-preview-candidate.x')).toEqual(['3.1.0-preview-', 'candidate.x']);
  });

  it('R-UI-145 a package\'s name breaks after its underscores and reads as one text', async () => {
    const { root } = await renderScreen(PackageName, { inputs: { format: 'pub', name: 'acme_http_client' } });
    expect(root.querySelector('span')!.innerHTML.replace(/<!--.*?-->/g, '').replace(/<wbr[^>]*>/g, '|')).toBe('acme_|http_|client|');
    expect(root.textContent).toBe('acme_http_client');
  });

  it('R-UI-145 a short version stands whole and never breaks; a long one is text with a place to break after each piece', async () => {
    const short = await renderScreen(VersionText, { inputs: { value: '19.1.0' } });
    expect(short.root.querySelector('.whole')?.textContent).toBe('19.1.0');
    expect(short.root.querySelectorAll('wbr')).toHaveLength(0);
    const long = await renderScreen(VersionText, { inputs: { value: '1.0.0-beta.20261205.1' } });
    expect(long.root.querySelector('.whole')).toBeNull();
    // One text, so a row's accessible name reads the version as written; the places to break are `<wbr>`s, no boxes.
    expect(long.root.querySelectorAll('wbr')).toHaveLength(2);
    expect(long.root.querySelectorAll('span')).toHaveLength(0);
    expect(long.root.textContent).toBe('1.0.0-beta.20261205.1');
  });

  it('a value without a mark is one piece, an empty one none; the marks of a character class are taken as text', () => {
    expect(breakParts('legacy-build', IDENTITY_MARKS)).toEqual(['legacy-build']);
    expect(breakParts('', IDENTITY_MARKS)).toEqual([]);
    expect(breakParts('a-b]c^d', '-]^')).toEqual(['a-', 'b]', 'c^', 'd']);
  });

  it('R-UI-145 a value is shown in whole pieces: a hyphen inside a piece is no place to break, the space before a piece stands between them', async () => {
    const url = await renderScreen(PartsText, {
      inputs: { value: 'https://gitlab.example.com/web/chart-render-kit//.gitlab-ci.yml@refs/heads/legacy-build', marks: IDENTITY_MARKS },
    });
    const pieces = [...url.root.querySelectorAll('.piece')].map((p) => p.textContent);
    expect(pieces).toContain('legacy-build');
    expect(pieces).toContain('chart-render-kit//.');
    expect(url.root.querySelectorAll('wbr')).toHaveLength(pieces.length);
    expect(url.root.textContent).toBe('https://gitlab.example.com/web/chart-render-kit//.gitlab-ci.yml@refs/heads/legacy-build');

    const dn = await renderScreen(PartsText, { inputs: { value: 'CN=Example Code Signing CA, O=Example GmbH, C=DE', marks: IDENTITY_MARKS } });
    expect([...dn.root.querySelectorAll('.piece')].map((p) => p.textContent)).toEqual(['CN=Example Code Signing CA,', 'O=Example GmbH,', 'C=DE']);
    expect(dn.root.textContent).toBe('CN=Example Code Signing CA, O=Example GmbH, C=DE');
  });
});
