import { checksumStateHint, checksumStateText, goModule, goRequires, majorRoot, otherMajors } from './go-facts';
import { dependencyNames } from './version-metadata';

/** A remote's version as the format's view sends it (formats/go.md R-GO-019, internal/formats/go/view.go). */
const metadata = {
  kind: 'go-module',
  module: { path: 'git.example.com/acme/lib', version: 'v1.4.0', go: '1.22', toolchain: 'go1.23.4' },
  requires: [
    { path: 'golang.org/x/text', version: 'v0.21.0' },
    { path: 'github.com/google/uuid', version: 'v1.6.0', indirect: true },
  ],
  hashes: { zip: 'h1:zipZIPzip=', mod: 'h1:modMODmod=' },
  checksumDatabase: { state: 'verified', name: 'sum.golang.org' },
  retractedBy: 'v1.5.0',
};

describe('A Go module version shows its module, its requirements and the checksum database (R-GO-019)', () => {
  it('R-GO-019 reads the block Module, with the two go.sum lines as a detail', () => {
    expect(goModule(metadata)).toEqual({
      path: 'git.example.com/acme/lib',
      version: 'v1.4.0',
      go: '1.22',
      toolchain: 'go1.23.4',
      retractedBy: 'v1.5.0',
      checksumDatabase: { state: 'verified', name: 'sum.golang.org' },
      sumLines: 'git.example.com/acme/lib v1.4.0 h1:zipZIPzip=\ngit.example.com/acme/lib v1.4.0/go.mod h1:modMODmod=',
    });
  });

  it('R-GO-019 names the database that verified a version or lacks it, and none for a version that was not checked', () => {
    expect(checksumStateText({ state: 'verified', name: 'sum.golang.org' })).toBe('Verified by sum.golang.org');
    expect(checksumStateText({ state: 'notInDatabase', name: 'sum.example.com' })).toBe('Not in sum.example.com');
    expect(checksumStateText({ state: 'notChecked' })).toBe('Not checked');
    expect(checksumStateHint('notInDatabase')).toBe('This database does not know the version; it was stored as the upstream sent it.');
    const read = (checksumDatabase: unknown) => goModule({ ...metadata, checksumDatabase })?.checksumDatabase;
    expect(read({ state: 'notChecked' })).toEqual({ state: 'notChecked' });
    for (const other of ['verified', { state: 'bogus', name: 'x' }, { state: 'verified' }, null]) expect(read(other)).toBeNull();
  });

  it('R-GO-019 shows no block for another kind, and no state or hashes where the server sends none', () => {
    expect(goModule({ kind: 'helm-chart' })).toBeNull();
    const local = goModule({ kind: 'go-module', module: { path: 'git.example.com/acme/lib', version: 'v1.0.0' }, requires: [] });
    expect(local?.checksumDatabase).toBeNull();
    expect(local?.sumLines).toBe('');
  });

  it('R-GO-019 lists the require lines as the one block of dependencies, an indirect one marked, every path a name to link', () => {
    const groups = goRequires(metadata);
    expect(groups).toEqual([
      {
        label: 'require',
        text: null,
        entries: [
          { alternatives: [{ name: 'golang.org/x/text', written: 'golang.org/x/text', qualifiers: 'v0.21.0' }], mark: null },
          { alternatives: [{ name: 'github.com/google/uuid', written: 'github.com/google/uuid', qualifiers: 'v1.6.0' }], mark: 'indirect' },
        ],
      },
    ]);
    expect(dependencyNames(groups)).toEqual(['golang.org/x/text', 'github.com/google/uuid']);
    expect(goRequires({ kind: 'go-module', requires: [] })).toEqual([]);
  });

  it('R-GO-019 names the other major versions of a module the project holds, in their order, and no path below the root', () => {
    const names = ['git.example.com/acme/lib/v3', 'git.example.com/acme/lib', 'git.example.com/acme/lib/v2', 'git.example.com/acme/lib/sub',
      'git.example.com/acme/library', 'git.example.com/acme/lib/v10'];
    expect(majorRoot('git.example.com/acme/lib/v2')).toBe('git.example.com/acme/lib');
    expect(majorRoot('git.example.com/acme/lib/v1')).toBe('git.example.com/acme/lib/v1');
    expect(otherMajors('git.example.com/acme/lib/v2', names)).toEqual([
      'git.example.com/acme/lib',
      'git.example.com/acme/lib/v3',
      'git.example.com/acme/lib/v10',
    ]);
    expect(otherMajors('git.example.com/acme/lib', ['git.example.com/acme/lib'])).toEqual([]);
  });
});
