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
});
