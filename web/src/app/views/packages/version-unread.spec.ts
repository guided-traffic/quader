import { PackageVersion } from '../../api/packages-api';
import { expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { VersionUnread } from './version-unread';

type File = PackageVersion['files'][number];

/** The note of a version with the files `names`, those of `unread` with the code why Quader could not read them. */
function show(names: readonly string[], unread: Readonly<Record<string, string>>) {
  const files = names.map((n) => ({ path: `acme/${n}`, sizeBytes: 1, storedAt: '2026-12-01T00:00:00Z', unread: unread[n] }) as File);
  return renderScreen(VersionUnread, { inputs: { files } });
}

describe('The note of a version with a file Quader could not read (R-UI-221)', () => {
  it('R-UI-221 a version whose files were all read has no note', async () => {
    expect((await show(['acme-1.0.0.tgz'], {})).root.querySelector('[data-testid="unread-note"]')).toBeNull();
  });

  it('R-UI-221 one note says what is missing and that the file is served, for the one file, one of several and some of several', async () => {
    const wheels = ['a.whl', 'b.whl', 'c.whl', 'd.whl', 'e.tar.gz'];
    const sentence = (root: Element) => text(root.querySelector('[data-testid="unread-note"] p')!);
    expect(sentence((await show(['acme-1.0.0.tgz'], { 'acme-1.0.0.tgz': 'npm_too_large' })).root)).toBe(
      "Quader could not read this version's file, so what stands only in it is missing here, such as the README or the dependencies. " +
        'The file is still served, but it cannot be copied to another repository.',
    );
    expect(sentence((await show(wheels, { 'b.whl': 'invalid_filename' })).root)).toContain(
      "Quader could not read one of this version's 5 files, so what stands only in it is missing here.",
    );
    const two = await show(wheels, { 'b.whl': 'invalid_filename', 'e.tar.gz': 'invalid_distribution' });
    expect(two.root.querySelectorAll('[data-testid="unread-note"]').length).toBe(1);
    expect(sentence(two.root)).toContain("Quader could not read 2 of this version's 5 files, so what stands only in them is missing here.");
    // The file and its code are a detail, one line per file.
    two.root.querySelector<HTMLButtonElement>('button')!.click();
    await settle(two.fixture);
    expect([...two.root.querySelectorAll('[data-testid="unread-files"] li')].map((li) => text(li))).toEqual([
      'b.whl invalid_filename',
      'e.tar.gz invalid_distribution',
    ]);
    await expectAccessible(two.root);
  });
});
