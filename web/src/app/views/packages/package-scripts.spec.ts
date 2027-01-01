import { PackageReads } from '../../api/package-reads';
import { PackageScript, PackageVersionScripts } from '../../api/packages-api';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { LIVE_FAST_MS, LIVE_IDLE_MS } from '../../core/live-refresh';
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
/** A script the package names without a text. */
const textless = (name: string, kind: PackageScript['kind']): PackageScript => ({ name, interpreter: '', kind, size: 0, bidi: 0, controls: 0 });
const open = (a: PackageVersionScripts, inputs: { names?: string[]; words?: ScriptWords; active?: boolean } = {}, setup?: (fake: FakePackagesApi) => void) =>
  renderScreen(PackageScripts, {
    inputs: { packageId: 'pkg_deb', version: '1.0-1', words: scriptWords('deb', 'my-tool'), names: null, ...inputs },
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
        { name: 'config', interpreter: '', kind: 'not_file', size: 0, bidi: 0, controls: 0 },
        { name: 'preinst', interpreter: '', kind: 'binary', size: 2048, bidi: 0, controls: 0 },
        { name: 'postinst', interpreter: '', kind: 'too_large', size: 1_468_006, bidi: 0, controls: 0 },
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

  it('R-BAS-106 a Bastion names the one file whose scripts it holds where the version has several, and says when it left them out', async () => {
    const at = async (a: PackageVersionScripts | null): Promise<HTMLElement> => {
      const r = await open(answer([]), {}, (fake) => {
        Object.defineProperty(fake, 'filesOfEveryArchitecture', { value: false });
        fake.scripts = (async () => a) as unknown as FakePackagesApi['scripts'];
      });
      expect(r.root.querySelector('select')).toBeNull();
      await expectAccessible(r.root);
      return r.root;
    };
    const two = await at(answer([script('postinst', 'x\n')], 'read', ['amd64', 'arm64']));
    expect(text(two.querySelector('.of')!)).toBe('Scripts of amd64.deb');
    expect((await at(answer([script('postinst', 'x\n')]))).querySelector('.of')).toBeNull();
    expect(text(await at(null))).toBe("The scripts of this package do not fit this Bastion's catalogue. The main installation shows them.");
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

  it('R-RPM-8530 a scriptlet rpm changes before it runs it says so above its text, and no other does', async () => {
    const r = await open(answer([script('%pre', 'true\n'), script('%post', 'echo %{_arch}\n', { rewritten: true }), script('%preun', '', { rewritten: true })]), {
      words: scriptWords('rpm', 'my-tool')!,
    });
    const note = 'rpm replaces macros or fields in this text before it runs it.';
    const bodies = [...r.root.querySelectorAll('quader-disclosure .body')].map((b) => text(b));
    expect(bodies.map((b) => b.startsWith(note))).toEqual([false, true, false]);
    expect(bodies.filter((b) => b.includes(note))).toHaveLength(1);
    await expectAccessible(r.root);
  });

  it('R-APK-11560 an Alpine script says when it runs, the trigger with the folders it watches in its name', async () => {
    const names = ['pre-install', 'post-install', 'pre-upgrade', 'post-upgrade', 'pre-deinstall', 'post-deinstall', 'trigger -- /bin, /usr/bin', 'other'];
    const r = await open(answer(names.map((name) => script(name, 'true\n'))), { words: scriptWords('apk', 'my-tool')! });
    const rows = [...r.root.querySelectorAll('quader-disclosure')];
    expect(rows.map((d) => text(d.querySelector('button[aria-expanded]')!).replace('chevron_right', ''))).toEqual(names.map((n) => `Install script ${n}`));
    expect(rows.map((d) => text(d.querySelector('.hint') ?? document.createElement('i')))).toEqual([
      "before the package's files are installed",
      "after the package's files are installed",
      'before the package is upgraded',
      'after the package is upgraded',
      'before the package is removed',
      'after the package is removed',
      'after a package changes a named folder',
      '',
    ]);
    await expectAccessible(r.root);
  });

  it('R-CONDA-11570 a link script says when it runs by its path, on Windows for a .bat', async () => {
    const names = ['pre-link.sh', 'post-link.sh', 'pre-unlink.sh', 'pre-link.bat', 'post-link.bat', 'pre-unlink.BAT', 'x.sh'].map((n) => `bin/.my-tool-${n}`);
    const r = await open(answer(names.map((name) => script(name, 'true\n'))), { words: scriptWords('conda', 'my-tool')! });
    const rows = [...r.root.querySelectorAll('quader-disclosure')];
    expect(rows.map((d) => text(d.querySelector('button[aria-expanded]')!).replace('chevron_right', ''))).toEqual(names.map((n) => `Link script ${n}`));
    expect(rows.map((d) => text(d.querySelector('.hint') ?? document.createElement('i')))).toEqual([
      "before the package's files are linked (an old form)",
      "after the package's files are linked into the environment",
      "before the package's files are removed from the environment",
      "on Windows, before the package's files are linked (an old form)",
      "on Windows, after the package's files are linked into the environment",
      "on Windows, before the package's files are removed from the environment",
      '',
    ]);
    await expectAccessible(r.root);
  });

  it('R-CONDA-11570 a link script named for another package says for which it runs', async () => {
    const names = ['bin/.python-post-link.sh', 'bin/.python-pre-unlink.sh', 'bin/.a-post-link-post-unlink.sh', 'Scripts/.python-post-link.bat'];
    const r = await open(answer([...names, 'Scripts/.python-pre-unlink.bat', 'Scripts/.python-post-unlink.bat'].map((n) => script(n, 'true\n'))), {
      words: scriptWords('conda', 'my-tool')!,
    });
    expect([...r.root.querySelectorAll('quader-disclosure .hint')].map((h) => text(h))).toEqual([
      'after the files of python are linked into an environment that holds this package',
      'before the files of python are removed from an environment that holds this package',
      'after the files of a-post-link are removed from an environment that holds this package',
      'on Windows, after the files of python are linked into an environment that holds this package',
      'on Windows, before the files of python are removed from an environment that holds this package',
      'on Windows, after the files of python are removed from an environment that holds this package',
    ]);
  });

  it('R-CONDA-11570 a script named without its text says why', async () => {
    const r = await open(answer([textless('bin/.a-post-link.sh', 'pending'), textless('bin/.a-pre-link.sh', 'unread'), textless('bin/.a-pre-unlink.sh', 'missing')]), {
      words: scriptWords('conda', 'my-tool')!,
    });
    expect([...r.root.querySelectorAll('quader-disclosure .body')].map((b) => text(b))).toEqual([
      'The text of this script is being read.',
      'The text of bin/.a-pre-link.sh could not be read.',
      "The package's list of files names bin/.a-pre-unlink.sh but the package does not hold it.",
    ]);
    await expectAccessible(r.root);
  });

  it('R-CONDA-11570 R-UI-213 the text of a script that waited shows by itself, and nothing is read after it', async () => {
    let fake!: FakePackagesApi;
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    try {
      const r = await open(answer([textless('bin/.a-post-link.sh', 'pending')]), { words: scriptWords('conda', 'my-tool')! }, (f) => (fake = f));
      fake.scriptFixtures.set('pkg_deb@1.0-1', answer([script('bin/.a-post-link.sh', 'echo linked\n')]));
      await vi.advanceTimersByTimeAsync(LIVE_FAST_MS);
      await settle(r.fixture);
      expect(shown(r.root, 'bin/.a-post-link.sh')).toBe('echo linked\n');
      const calls = fake.scriptCalls.length;
      await vi.advanceTimersByTimeAsync(LIVE_IDLE_MS);
      expect(fake.scriptCalls.length).toBe(calls);
    } finally {
      vi.useRealTimers();
    }
  });

  it('R-RPM-8530 a scriptlet says when it runs by the first word of its name, and which program runs it unless it is the shell', async () => {
    const r = await open(
      answer([
        script('%pre', 'echo a\n', { interpreter: '/bin/sh' }),
        script('%post', 'print(1)\n', { interpreter: '<lua>' }),
        script('%postun', '', { interpreter: '/sbin/ldconfig' }),
        script('%triggerin -- systemd >= 250', 'echo b\n', { interpreter: '/bin/sh' }),
        script('%transfiletriggerpostun -- /usr/share/icons', '', { interpreter: '/usr/bin/gtk-update-icon-cache /usr/share/icons' }),
        script('%verifyscript', '', { interpreter: '' }),
      ]),
      { words: scriptWords('rpm', 'my-tool')! },
    );
    const rows = [...r.root.querySelectorAll('quader-disclosure')].map((d) => [
      text(d.querySelector('button[aria-expanded]')!).replace('chevron_right', ''),
      text(d.querySelector('.hint')!),
      d.querySelector('.body p.note') ? text(d.querySelector('.body p.note')!) : '',
    ]);
    expect(rows).toEqual([
      ['Scriptlet %pre', "before the package's files are installed", ''],
      ['Scriptlet %post', "after the package's files are installed", 'Run by <lua>.'],
      ['Scriptlet %postun', 'after the package is removed', 'Runs the program /sbin/ldconfig alone, without a script.'],
      ['Scriptlet %triggerin -- systemd >= 250', 'after a named package is installed', ''],
      [
        'Scriptlet %transfiletriggerpostun -- /usr/share/icons',
        'after a transaction that removes files below a named folder',
        'Runs the program /usr/bin/gtk-update-icon-cache /usr/share/icons alone, without a script.',
      ],
      ['Scriptlet %verifyscript', 'when rpm verifies the package', '%verifyscript is empty.'],
    ]);
    await expectAccessible(r.root);
  });

  it('R-RPM-8530 every name of a scriptlet or trigger says when it runs, and a name Quader does not know says nothing', () => {
    const { when } = scriptWords('rpm', 'my-tool')!;
    const names = ['pretrans', 'pre', 'post', 'posttrans', 'preuntrans', 'preun', 'postun', 'postuntrans', 'verifyscript'];
    const triggers = ['prein', 'in', 'un', 'postun'].map((t) => `trigger${t}`);
    const files = ['in', 'un', 'postun'].flatMap((t) => [`filetrigger${t}`, `transfiletrigger${t}`]);
    const said = [...names, ...triggers, ...files].map((n) => when(`%${n}`));
    expect(said).not.toContain('');
    expect(new Set(said).size).toBe(19);
    expect(when('%other')).toBe('');
  });

  it('R-UI-221 what was left out of a name or a program is counted where the script has no text', async () => {
    const r = await open(
      answer([
        script('%post', '', { interpreter: '/sbin/ldconfig', bidi: 1 }),
        { name: '%preun', interpreter: '/bin/sh', kind: 'binary', size: 2048, bidi: 0, controls: 2 },
        { name: '%postun', interpreter: '/bin/sh', kind: 'too_large', size: 1_468_006, bidi: 2, controls: 0 },
      ]),
      { words: scriptWords('rpm', 'my-tool')! },
    );
    const bodies = [...r.root.querySelectorAll('quader-disclosure .body')].map((b) => text(b));
    expect(bodies[0]).toContain('1 character that changes the reading direction was left out.');
    expect(bodies[0]).not.toContain('order of its bytes');
    expect(bodies[1]).toContain('2 control characters were left out.');
    expect(bodies[2]).toContain('2 characters that change the reading direction were left out.');
  });

  it('R-BAS-107 a Bastion says how many addresses of the main installation a mark stands for, and nothing where none does', async () => {
    const one = 'curl [internal address]/setup\n';
    const r = await open(
      answer([
        script('preinst', one, { masked: 1 }),
        script('postinst', `${one}${one}`, { masked: 2 }),
        // The author's own words are no mark.
        script('prerm', one),
      ]),
    );
    const notes = [...r.root.querySelectorAll('quader-disclosure .body')].map((b) => {
      const note = b.querySelector('[data-testid="masked-note"]');
      return note ? text(note) : null;
    });
    expect(notes).toEqual(['1 internal address was replaced by [internal address].', '2 internal addresses were replaced by [internal address].', null]);
    expect(shown(r.root, 'preinst')).toBe(one);
    await expectAccessible(r.root);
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
