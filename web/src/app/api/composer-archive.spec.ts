import { composerArchiveOf, composerArchivePath, pick, readComposerManifest } from './composer-archive';
import { zipOf } from './testing/zip';

const manifest = (doc: Record<string, unknown>) => JSON.stringify(doc, null, 4);

describe('What the screen reads of a Composer archive (R-COMPOSER-009)', () => {
  it('R-COMPOSER-025 reads the name and the version of composer.json at the root, stored or deflated', async () => {
    const stored = await zipOf([{ name: 'composer.json', text: manifest({ name: 'acme/billing', version: '1.3.0' }) }, { name: 'src/Client.php', text: '<?php' }]);
    expect(await readComposerManifest(stored)).toEqual({ name: 'acme/billing', version: '1.3.0' });
    const deflated = await zipOf([{ name: 'composer.json', text: manifest({ name: 'Acme/Billing' }), deflate: true }]);
    expect(await readComposerManifest(deflated)).toEqual({ name: 'acme/billing', version: null });
  });

  it("R-COMPOSER-025 reads the composer.json of the only top-level folder, as a forge's archive of a tag holds it", async () => {
    const zip = await zipOf([
      { name: '__MACOSX/._composer.json', text: '' },
      { name: 'symfony-console-v7.2.1/composer.json', text: manifest({ name: 'symfony/console' }) },
      { name: 'symfony-console-v7.2.1/README.md', text: '# Console' },
    ]);
    expect(await readComposerManifest(zip)).toEqual({ name: 'symfony/console', version: null });
  });

  it('R-COMPOSER-025 reads nothing of a file that is no zip, one of two folders, or a composer.json without a name', async () => {
    expect(await readComposerManifest(new Blob(['not a zip']))).toBeNull();
    const two = await zipOf([{ name: 'a/composer.json', text: manifest({ name: 'acme/a' }) }, { name: 'b/composer.json', text: manifest({ name: 'acme/b' }) }]);
    expect(await readComposerManifest(two)).toBeNull();
    expect(await readComposerManifest(await zipOf([{ name: 'composer.json', text: manifest({ version: '1.0.0' }) }]))).toBeNull();
    expect(pick([{ name: 'src/composer.json' }, { name: 'README.md' }])).toBeNull();
  });

  it('R-COMPOSER-009 the path of a version is <name>/<version>.zip, and back', () => {
    expect(composerArchivePath('acme/billing', 'v1.3.0')).toBe('acme/billing/v1.3.0.zip');
    expect(composerArchiveOf('acme/billing/v1.3.0.zip')).toEqual({ name: 'acme/billing', version: 'v1.3.0' });
    expect(composerArchiveOf('package.zip')).toBeNull();
  });
});
