import { PackageReads } from '../../api/package-reads';
import { PackageScript, PackageVersionScripts } from '../../api/packages-api';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { button, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { PackageScripts } from './package-scripts';
import { ScriptWords, scriptWords } from './script-words';

const answer = (items: PackageScript[], state: PackageVersionScripts['state'] = 'read', labels = ['amd64']): PackageVersionScripts => ({
  repository: 'web/deb-local',
  file: `${labels[0]!}.deb`,
  files: labels.map((label) => ({ path: `${label}.deb`, label })),
  state,
  items,
});
const script = (name: string, body: string, more: Partial<PackageScript> = {}): PackageScript => ({
  name,
  interpreter: '',
  kind: 'text',
  size: body.length,
  lines: body.split('\n').length - 1,
  bidi: 0,
  controls: 0,
  text: body,
  ...more,
});
const open = (a: PackageVersionScripts, inputs: { names?: string[]; words?: ScriptWords; active?: boolean } = {}, setup?: (fake: FakePackagesApi) => void) =>
  renderScreen(PackageScripts, {
    inputs: { packageId: 'pkg_deb', version: '1.0-1', words: scriptWords('deb'), names: null, ...inputs },
    setup: (get) => {
      const fake = get(PackageReads) as FakePackagesApi;
      fake.scriptFixtures.set('pkg_deb@1.0-1', a);
      setup?.(fake);
    },
  });
const shown = (root: HTMLElement, name: string) => root.querySelector(`[data-testid="package-script-${name}"]`)?.textContent;

describe('The scripts of a package file', () => {
  it('R-DEB-3980 each script is a closed row that says when it runs, its text plain with its length and a copy action', async () => {
    const r = await open(answer([script('preinst', '#!/bin/sh\n<b>x</b>\n'), script('prerm', 'exit 0\n')]));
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
    expect([...r.root.querySelectorAll('.head')].map((h) => text(h.querySelector('span')!))).toEqual(['2 lines, 19 B', '1 line, 7 B']);
    expect(r.root.querySelector('quader-copy-button button')?.getAttribute('aria-label')).toBe('Copy preinst');
    await expectAccessible(r.root);
  });

  it('R-DEB-3980 R-UI-215 a long script shows its beginning until it is asked for whole, and what is copied is the whole', async () => {
    const forty = 'echo x\n'.repeat(40);
    const long = `${forty}echo last\n`;
    const wide = `echo ${'y'.repeat(5000)}\n`;
    const r = await open(answer([script('config', forty), script('postinst', long), script('postrm', wide)]));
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
      answer([
        { name: 'config', interpreter: '', kind: 'not_file', size: 0 },
        { name: 'preinst', interpreter: '', kind: 'binary', size: 2048 },
        { name: 'postinst', interpreter: '', kind: 'too_large', size: 1_468_006 },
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

  it('R-DEB-3980 scripts not read yet or not readable are said so, and a version without any shows nothing and reads nothing', async () => {
    expect(text((await open(answer([], 'pending'))).root)).toContain('The scripts of this file are being read.');
    expect(text((await open(answer([], 'unread'))).root)).toBe('The scripts of this file could not be read.');
    let api: FakePackagesApi | undefined;
    const none = await open(answer([]), { names: [] }, (fake) => (api = fake));
    expect(text(none.root)).toBe('');
    expect(api?.scriptCalls).toEqual([]);
  });

  it('R-DEB-3980 a version with several package files shows the scripts of the one picked', async () => {
    const all = answer([script('postinst', 'echo amd64\n')], 'read', ['amd64', 'arm64', 'i386']);
    const asked: unknown[] = [];
    const r = await open(all, { names: ['postinst'] }, (fake) => {
      fake.scripts = async (_id, _version, query = {}) => {
        asked.push(query);
        return query.file ? { ...all, file: query.file, items: query.file === 'arm64.deb' ? [script('postinst', 'echo arm64\n')] : [] } : all;
      };
    });
    const select = r.root.querySelector('select')!;
    expect(text(select.closest('label')!.querySelector('span')!)).toBe('Maintainer scripts for the architecture');
    const pick = async (file: string) => {
      select.value = file;
      select.dispatchEvent(new Event('change'));
      await settle(r.fixture);
    };
    await pick('arm64.deb');
    expect(shown(r.root, 'postinst')).toBe('echo arm64\n');
    await pick('i386.deb');
    expect(text(r.root)).toContain('The file for i386 has no maintainer script.');
    expect(asked).toEqual([{}, { file: 'arm64.deb', repository: 'web/deb-local' }, { file: 'i386.deb', repository: 'web/deb-local' }]);
    await expectAccessible(r.root);
  });

  it('R-UI-221 a format brings its own words, and the program that runs a script is named', async () => {
    const words: ScriptWords = {
      run: 'install-script',
      heading: 'Scriptlet',
      when: (name) => `when ${name}`,
      files: 'Scriptlets of the file',
      notFile: 'is no file.',
      none: (label) => `${label} has none.`,
      loading: 'Loading the scriptlets.',
    };
    const r = await open(answer([script('post', 'x\n', { interpreter: '/usr/bin/lua' }), script('post', 'y\n')]), { words });
    const rows = [...r.root.querySelectorAll('quader-disclosure')];
    expect(rows.map((d) => text(d.querySelector('button[aria-expanded]')!).replace('chevron_right', ''))).toEqual(['Scriptlet post', 'Scriptlet post']);
    expect(rows.map((d) => text(d.querySelector('.hint')!))).toEqual(['when post', 'when post']);
    expect(rows.map((d) => text(d.querySelector('.body')!).startsWith('Run by /usr/bin/lua.'))).toEqual([true, false]);
  });

  it('R-UI-221 the texts are read once their tab is opened, and kept', async () => {
    let api: FakePackagesApi | undefined;
    const r = await open(answer([script('postinst', 'x\n')]), { active: false }, (fake) => (api = fake));
    expect(api?.scriptCalls).toEqual([]);
    for (const active of [true, false, true]) {
      r.fixture.componentRef.setInput('active', active);
      await settle(r.fixture);
      expect(shown(r.root, 'postinst')).toBe('x\n');
    }
    expect(api?.scriptCalls).toEqual(['pkg_deb@1.0-1']);
  });
});
