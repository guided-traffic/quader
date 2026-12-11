import { keyOwnerName } from './key-name';

describe("A key is named by its owner's words, never by its fingerprint (R-UI-283)", () => {
  it('R-UI-283 a certificate by its common name, else its organisation; an OpenPGP key by its user ID; a bare key by nothing', () => {
    const cases: readonly [string | null | undefined, string | null][] = [
      ['CN=Acme Release Signing,O=Acme Corp,C=DE', 'Acme Release Signing'],
      ['O=Acme Corp,C=DE', 'Acme Corp'],
      ['CN=Acme\\, Inc. Code Signing,O=Acme', 'Acme, Inc. Code Signing'],
      ['C=DE', null],
      ['Debian Archive Automatic Signing Key (12/bookworm) <ftpmaster@debian.org>', 'Debian Archive Automatic Signing Key (12/bookworm) <ftpmaster@debian.org>'],
      ['Release Team <release@example.org>', 'Release Team <release@example.org>'],
      [`SHA256:${'jl3bwswu80PjjokCgh0o2w5c2U4LhQAE57gj9cz1kzA'}`, null],
      ['B8B80B5B623EAB6AD8775C45B7C5D7D6350947F8', null],
      ['', null],
      [null, null],
      [undefined, null],
    ];
    for (const [subject, name] of cases) expect(keyOwnerName(subject), String(subject)).toBe(name);
  });
});
