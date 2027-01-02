import { PathName, folderHashes, folderWords, itemTitle, packageOf } from './folder-names';
import { formatTime } from './time-format';

// What the browser names the folders of a Conan repository by, whose own names are hashes (R-UI-283, Q-UI-143390). Pure functions, no data.
describe('A folder named by a hash is named by what a person knows (R-UI-283)', () => {
  const rrev = '5b'.repeat(16);
  const pkg = '8f'.repeat(20);
  const prev = 'c3'.repeat(16);
  const revision = `acme/1.0.0/_/_/${rrev}`;
  const binary = `${revision}/package/${pkg}`;
  const at = '2026-12-30T09:00:00Z';
  const later = '2026-12-31T10:00:00Z';
  const settings = 'Linux · x86_64 · gcc 13 · Release';
  const names: readonly PathName[] = [{ path: revision, revisedAt: at }, { path: binary, label: settings, revisedAt: later }, { path: `${binary}/${prev}`, revisedAt: later }];
  const named = (path: string): PathName | undefined => names.find((n) => n.path === path);

  it('R-UI-283 a folder is named by its revision\'s time or its package\'s settings, one of a revision that is not complete says so, and every other entry keeps its name', () => {
    const cases: readonly [string, string | null][] = [
      [revision, `Recipe revision of ${formatTime(at)}`],
      [binary, settings],
      [`${binary}/${prev}`, `Package revision of ${formatTime(later)}`],
      ['acme/1.0.0', null],
      ['acme/1.0.0/_/_', null],
      [`${revision}/package`, null],
      [`${revision}/export/conanfile.py`, null],
      [`${binary}/${prev}/conan_package.tgz`, null],
    ];
    for (const [path, words] of cases) expect(folderWords(path, named(path), 'conan'), path).toBe(words);
    expect(folderWords(binary, { revisedAt: later }, 'conan')).toBe(`Package of ${formatTime(later)}`);
    expect(folderWords(revision, undefined, 'conan')).toBe('Recipe revision, not complete');
    expect(folderWords(binary, undefined, 'conan')).toBe('Package, not complete');
    expect(folderWords(`${binary}/${prev}`, undefined, 'conan')).toBe('Package revision, not complete');
    // Before the answer is there, nothing is said of the revision but what it is.
    expect([revision, binary, `${binary}/${prev}`].map((p) => folderWords(p, null, 'conan'))).toEqual(['Recipe revision', 'Package', 'Package revision']);
    expect(folderWords(revision, undefined, 'generic')).toBeNull();
  });

  it('R-UI-283 a title names a folder by its recipe and what tells it apart, and what lies in it by its name and the folder', () => {
    const cases: readonly [string, string][] = [
      [revision, `acme/1.0.0, ${formatTime(at)}`],
      [binary, `Package of acme/1.0.0, ${settings}`],
      [`${binary}/${prev}`, `Package of acme/1.0.0, ${settings}, ${formatTime(later)}`],
      [`${revision}/export`, `export in acme/1.0.0, ${formatTime(at)}`],
      [`${revision}/export/conanfile.py`, `export/conanfile.py in acme/1.0.0, ${formatTime(at)}`],
      [`${binary}/${prev}/conan_package.tgz`, `conan_package.tgz in Package of acme/1.0.0, ${settings}, ${formatTime(later)}`],
      ['acme/1.0.0/_/_', 'acme/1.0.0/_/_'],
    ];
    for (const [path, title] of cases) {
      expect(itemTitle({ path, pathNames: names }, 'conan'), path).toBe(title);
      expect(itemTitle({ path }, 'conan'), path).not.toMatch(/[0-9a-f]{12}/);
    }
    expect(itemTitle({ path: revision }, 'conan')).toBe('acme/1.0.0, not complete');
    expect(itemTitle({ path: `web/app/_manifests/sha256:${'a1'.repeat(32)}` }, 'oci')).toBe('Manifest of image web/app');
    expect(itemTitle({ path: 'docs/a.txt' }, 'generic')).toBe('docs/a.txt');
    expect(itemTitle({ path: 'gems/acme-1.0-a6fa4896.gem', label: 'java' }, 'rubygems')).toBe('acme-1.0.gem, java');
  });

  it('R-UI-283 the hashes of a path are its details, each whole and by its own word', () => {
    expect(folderHashes(`${binary}/${prev}/conan_package.tgz`, 'conan').map((h) => [h.label, h.value])).toEqual([
      ['Recipe revision', rrev],
      ['Package ID', pkg],
      ['Package revision', prev],
    ]);
    expect(folderHashes(`${revision}/export`, 'conan').map((h) => h.value)).toEqual([rrev]);
    expect(folderHashes('acme/1.0.0/_/_', 'conan')).toEqual([]);
    expect(folderHashes(binary, 'generic')).toEqual([]);
    expect(packageOf(`${binary}/${prev}`, 'conan')).toBe('acme/1.0.0');
    expect(packageOf(`acme/1.0.0/team/stable/${rrev}`, 'conan')).toBe('acme/1.0.0@team/stable');
    expect(packageOf('acme/1.0.0', 'conan')).toBeNull();
  });

  it("R-UI-283 a commit's folder is named by its branches and tags, else its date, in its repository and in a generic virtual one, and its hash is a detail", () => {
    const commit = '9a04e1'.repeat(7).slice(0, 40);
    const model = 'models/acme/tiny';
    const folder = `${model}/${commit}`;
    const refs = [{ name: 'main', kind: 'branch' }, { name: 'v1.0', kind: 'tag' }] as const;
    const tagged: PathName = { path: folder, refs, committedAt: at };
    const dated = `Commit from ${formatTime(at, { part: 'stamp' })}`;
    for (const format of ['huggingface', 'generic']) {
      expect(folderWords(folder, tagged, format), format).toBe('main, v1.0');
      expect(folderWords(folder, { committedAt: at }, format), format).toBe(dated);
      expect(folderWords(`${folder}/onnx`, undefined, format), format).toBeNull();
      expect(folderHashes(`${folder}/onnx/model.onnx`, format, [tagged]).map((h) => [h.label, h.value]), format).toEqual([['Commit hash', commit]]);
      expect(itemTitle({ path: folder, pathNames: [tagged] }, format), format).toBe('acme/tiny, main, v1.0');
      expect(itemTitle({ path: `${folder}/onnx/model.onnx`, pathNames: [tagged] }, format), format).toBe('onnx/model.onnx in acme/tiny, main, v1.0');
      expect(packageOf(folder, format, [tagged]), format).toBe('acme/tiny');
    }
    // Nothing names the commit, or the answer is not there yet; a model without an organization and a dataset have the same layout.
    for (const path of [folder, `models/tiny/${commit}`, `datasets/acme/tickets/${commit}`]) {
      expect([undefined, null].map((named) => folderWords(path, named, 'huggingface')), path).toEqual(['Commit', 'Commit']);
      expect(folderWords(path, undefined, 'generic'), path).toBeNull();
    }
    expect(folderWords(model, undefined, 'huggingface')).toBeNull();
    expect(packageOf(model, 'huggingface')).toBeNull();
  });

  it('R-UI-283 the digest an image\'s file is named by is its detail', () => {
    const digest = `sha256:${'a1'.repeat(32)}`;
    expect(folderHashes(`web/app/_blobs/${digest}`, 'oci').map((h) => [h.label, h.value])).toEqual([['Digest', digest]]);
  });
});
