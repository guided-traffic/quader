import { PackageReads } from '../../api/package-reads';
import { PackageMaintainerScript, PackageVersionContents } from '../../api/packages-api';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { button, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { DebScripts } from './deb-contents';

const contents = (
  items: PackageMaintainerScript[],
  state: PackageVersionContents['maintainerScripts']['state'] = 'read',
  architectures = ['amd64'],
): PackageVersionContents => ({
  state: 'available',
  repository: 'web/deb-local',
  architecture: architectures[0]!,
  architectures,
  maintainerScripts: { state, items },
});
const script = (name: PackageMaintainerScript['name'], body: string, more: Partial<PackageMaintainerScript> = {}): PackageMaintainerScript => ({
  name,
  kind: 'text',
  size: body.length,
  lines: body.split('\n').length - 1,
  bidi: 0,
  controls: 0,
  text: body,
  ...more,
});
const open = (c: PackageVersionContents | null, names: string[] | null = null, setup?: (fake: FakePackagesApi) => void) =>
  renderScreen(DebScripts, {
    inputs: { packageId: 'pkg_deb', version: '1.0-1', contents: c, names },
    setup: (get) => setup?.(get(PackageReads) as FakePackagesApi),
  });
const shown = (root: HTMLElement, name: string) => root.querySelector(`[data-testid="deb-script-${name}"]`)?.textContent;

describe('The maintainer scripts of a Debian package file', () => {
  it('R-DEB-3980 each script is a closed row that says when it runs, its text plain with its length and a copy action', async () => {
    const r = await open(contents([script('preinst', '#!/bin/sh\n<b>x</b>\n'), script('prerm', 'exit 0\n')]));
    const rows = [...r.root.querySelectorAll('quader-disclosure')].map((d) => {
      const toggle = d.querySelector('button[aria-expanded]')!;
      return [text(toggle).replace('chevron_right', ''), toggle.getAttribute('aria-expanded'), text(d.querySelector('.hint')!)];
    });
    expect(rows).toEqual([
      ['Maintainer script preinst', 'false', 'before the files are unpacked'],
      ['Maintainer script prerm', 'false', 'before the package is removed'],
    ]);
    expect(shown(r.root, 'preinst')).toBe('#!/bin/sh\n<b>x</b>\n');
    expect(r.root.querySelector('pre b')).toBeNull();
    expect(r.root.querySelector('pre')?.getAttribute('dir')).toBe('ltr');
    expect([...r.root.querySelectorAll('.deb-script-head')].map((h) => text(h.querySelector('span')!))).toEqual(['2 lines, 19 B', '1 line, 7 B']);
    expect(r.root.querySelector('quader-copy-button button')?.getAttribute('aria-label')).toBe('Copy preinst');
    await expectAccessible(r.root);
  });

  it('R-DEB-3980 R-UI-215 a long script shows its beginning until it is asked for whole, and what is copied is the whole', async () => {
    const forty = 'echo x\n'.repeat(40);
    const long = `${forty}echo last\n`;
    const wide = `echo ${'y'.repeat(5000)}\n`;
    const r = await open(contents([script('config', forty), script('postinst', long), script('postrm', wide)]));
    expect(shown(r.root, 'config')).toBe(forty);
    expect(shown(r.root, 'postinst')).toBe(forty.trimEnd());
    expect(shown(r.root, 'postrm')).toHaveLength(4000);
    const more = button(r.root, 'Show the whole script (41\u00a0lines)');
    more.click();
    await settle(r.fixture);
    expect(shown(r.root, 'postinst')).toBe(long);
    button(r.root, 'Show less').click();
    await settle(r.fixture);
    expect(shown(r.root, 'postinst')).toBe(forty.trimEnd());
    await expectAccessible(r.root);
  });

  it('R-DEB-3980 a script without text is named with the reason, and what was left out of a text is counted', async () => {
    const r = await open(
      contents([
        { name: 'config', kind: 'not_file', size: 0 },
        { name: 'preinst', kind: 'binary', size: 2048 },
        { name: 'postinst', kind: 'too_large', size: 1_468_006 },
        script('prerm', ''),
        script('postrm', 'exit 0\n', { bidi: 3, controls: 1 }),
      ]),
    );
    const bodies = [...r.root.querySelectorAll('quader-disclosure .body')].map((b) => text(b));
    expect(bodies[0]).toBe("config is not a regular file in the package's control archive.");
    expect(bodies[1]).toBe('preinst is not a text (2.0 KiB).');
    expect(bodies[2]).toBe('postinst has 1.4 MiB. Quader shows a script up to 128 KiB; download the package to read it.');
    expect(bodies[3]).toBe('prerm is empty.');
    expect(bodies[4]).toContain('3 characters that change the reading direction were left out. The text is shown in the order of its bytes.');
    expect(bodies[4]).toContain('1 control character was left out.');
    expect(r.root.querySelectorAll('quader-copy-button')).toHaveLength(1);
    await expectAccessible(r.root);
  });

  it('R-DEB-3980 scripts not read yet or not readable are said so, and only a version without any shows nothing', async () => {
    expect(text((await open(contents([], 'pending'))).root)).toContain('The scripts of this file are being read.');
    expect(text((await open(contents([], 'unread'))).root)).toBe('The scripts of this file could not be read.');
    expect(text((await open(contents([]), [])).root)).toBe('');
  });

  it('R-DEB-3980 a version with several architectures shows the scripts of the one picked', async () => {
    const r = await open(contents([script('postinst', 'echo amd64\n')], 'read', ['amd64', 'arm64', 'i386']), ['postinst'], (fake) => {
      fake.contents = async (_id, _version, query = {}) =>
        ({ ...contents(query.architecture === 'arm64' ? [script('postinst', 'echo arm64\n')] : []), architecture: query.architecture ?? '' });
    });
    const select = r.root.querySelector('select')!;
    const pick = async (a: string) => {
      select.value = a;
      select.dispatchEvent(new Event('change'));
      await settle(r.fixture);
    };
    await pick('arm64');
    expect(shown(r.root, 'postinst')).toBe('echo arm64\n');
    await pick('i386');
    expect(text(r.root)).toContain('The file for i386 has no maintainer script.');
    await expectAccessible(r.root);
  });
});
