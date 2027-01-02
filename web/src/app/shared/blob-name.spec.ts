import { blobName, fileTitle, fileWords, pathTitle, pathWords } from './blob-name';

describe('A stored blob is named by the files that hold it, never by its digest (R-UI-283)', () => {
  const digest = `sha256:${'a1'.repeat(32)}`;

  it('R-UI-283 a blob is named by its first holder and the repository it lies in, a part or manifest of an image by its image, none as a blob no artifact holds', () => {
    const cases: readonly [Parameters<typeof blobName>[0], string][] = [
      [{ project: 'web', repository: 'npm-local', path: 'inventory/-/inventory-0.3.0.tgz' }, 'inventory-0.3.0.tgz in web/npm-local'],
      [{ project: 'web', repository: 'docker-local', path: `acme/app/_blobs/${digest}` }, 'Part of image acme/app in web/docker-local'],
      [{ project: 'web', repository: 'docker-local', path: `acme/app/_manifests/${digest}` }, 'Manifest of image acme/app in web/docker-local'],
      [{ project: 'it', repository: 'generic-local', path: 'docs/notes.txt' }, 'notes.txt in it/generic-local'],
      [null, 'A blob no artifact holds'],
      [undefined, 'A blob no artifact holds'],
    ];
    for (const [holder, name] of cases) {
      expect(blobName(holder)).toBe(name);
      expect(blobName(holder)).not.toMatch(/[0-9a-f]{12}/);
    }
  });

  it('R-UI-283 a file named by its digest outside an image is a file, and a name that only looks like a digest is kept', () => {
    expect(fileWords(digest)).toBe('A file');
    expect(fileWords('releases/sha256:notes.txt')).toBe('sha256:notes.txt');
  });

  it('R-UI-283 an image\'s manifest is named by the tags its label names, one without a label and every part by the image, on its own and as a path', () => {
    const cases: readonly [string, string | undefined, string][] = [
      [`web/app/_manifests/${digest}`, '1.4.0, latest', 'Manifest of 1.4.0, latest'],
      [`web/app/_manifests/${digest}`, '1.4.0, linux/arm64', 'Manifest of 1.4.0, linux/arm64'],
      [`web/app/_manifests/${digest}`, undefined, 'Manifest of image web/app'],
      [`web/app/_blobs/${digest}`, undefined, 'Part of image web/app'],
    ];
    for (const [path, label, name] of cases) {
      expect(fileTitle(path, label), name).toBe(name);
      expect(pathTitle(path, label), name).toBe(name);
    }
    expect(fileTitle(`releases/${digest}`)).toBe(digest); // a file of a generic repository keeps its name
  });

  it('R-UI-283 a file its upstream names by a content address is named by its label, else as built for one Ruby, and every other file by its own name', () => {
    const native = 'gems/acme-1.0-a6fa4896.gem';
    expect(fileTitle(native, 'arm64-darwin, Ruby 4.0')).toBe('acme-1.0.gem, arm64-darwin, Ruby 4.0');
    expect(fileTitle('quick/Marshal.4.8/acme-1.0-a6fa4896.gemspec.rz', 'java')).toBe('acme-1.0.gemspec.rz, java');
    expect(fileWords(native)).toBe('acme-1.0.gem, built for one Ruby version');
    expect(pathWords(native)).toBe('acme-1.0.gem, built for one Ruby version');
    expect(pathTitle(native, 'java')).toBe('gems/acme-1.0.gem, java');
    expect(pathTitle('copies/acme-1.0-a6fa4896.gem', 'java')).toBe('copies/acme-1.0.gem, java');
    for (const own of ['gems/acme-1.0.gem', 'gems/acme-20251224.gem', 'gems/acme-1.0-arm64-darwin.gem', 'builds/acme-1.0-a6fa4896.gem']) {
      expect(fileTitle(own)).toBe(own.split('/')[1]);
      expect(pathWords(own)).toBe(own);
    }
  });

  it('R-UI-283 a folder of a Conan repository is named by its recipe and version, a package by the recipe it is of, a file below them and every other path by its last part', () => {
    const recipe = `acme/1.0.0/_/_/${'5b'.repeat(16)}`;
    const binary = `${recipe}/package/${'8f'.repeat(20)}`;
    const cases: readonly [string, string][] = [
      ['acme', 'acme'],
      ['acme/1.0.0', 'acme/1.0.0'],
      ['acme/1.0.0/_/_', 'acme/1.0.0'],
      [recipe, 'acme/1.0.0'],
      [`acme/1.0.0/_/_/${'5b'.repeat(20)}`, 'acme/1.0.0'], // a revision of a commit
      [`${recipe}/export`, 'acme/1.0.0'],
      [`${recipe}/package`, 'acme/1.0.0'],
      [`acme/1.0.0/platform/stable/${'5b'.repeat(16)}`, 'acme/1.0.0@platform/stable'],
      ['acme/1.0.0/platform/_', 'acme/1.0.0@platform'],
      [binary, 'Package of acme/1.0.0'],
      [`${binary}/${'c3'.repeat(16)}`, 'Package of acme/1.0.0'],
      [`acme/1.0.0/platform/stable/${'5b'.repeat(16)}/package/${'8f'.repeat(20)}`, 'Package of acme/1.0.0@platform/stable'],
      [`${recipe}/export/conanfile.py`, 'conanfile.py'],
      [`${binary}/${'c3'.repeat(16)}/conan_package.tgz`, 'conan_package.tgz'],
      ['acme/1.0.0/_/_/notes', 'notes'],
      [`${recipe}/other`, 'other'],
      [`${recipe}/package/notes`, 'notes'],
    ];
    for (const [path, name] of cases) expect(fileTitle(path, undefined, 'conan'), path).toBe(name);
    expect(fileTitle(recipe, undefined, 'generic')).toBe('5b'.repeat(16));
    expect(fileTitle(recipe)).toBe('5b'.repeat(16));
  });
});
