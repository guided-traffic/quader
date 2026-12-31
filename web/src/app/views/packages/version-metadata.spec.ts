import {
  ansibleDependencies,
  debFacts,
  dependencyNames,
  licenseLink,
  npmDependencies,
  npmFacts,
  nugetDependencies,
  nugetRepository,
  rpmChangelog,
  rpmDependencies,
  rpmFacts,
  runNotes,
  terraformFacts,
  terraformPlatforms,
} from './version-metadata';
import { PackageVersion } from '../../api/packages-api';
import { formatSize } from '../../features/packages/format-size';

type Kind = NonNullable<PackageVersion['runs']>[number]['kind'];

/*
 * What each format feeds the blocks of a version's general properties (R-UI-221): the dependency groups in the format's words, the facts
 * of its Package details, a size in the unit a person reads. Pure functions; a member a publisher wrote in another type is skipped.
 */
const lines = (groups: ReturnType<typeof npmDependencies>) =>
  groups.map((g) => [g.label, ...g.entries.map((e) => e.alternatives.map((a) => `${a.written} ${a.qualifiers}`.trim()).join(' | ') + (e.mark ? ` (${e.mark})` : ''))]);

describe('The facts of a version, per format (R-UI-221)', () => {
  it('R-UI-221 npm: a group per field of the manifest in the order of an install, the bundled ones with their range, an optional peer marked', () => {
    const groups = npmDependencies({
      devDependencies: { vitest: '^3' },
      dependencies: { lit: '^3', tslib: 7 },
      peerDependencies: { react: '>=18', 'react-dom': '>=18' },
      optionalPeers: ['react-dom'],
      bundleDependencies: ['lit'],
      optionalDependencies: {},
    });
    expect(lines(groups)).toEqual([
      ['dependencies', 'lit ^3'],
      ['peerDependencies', 'react >=18', 'react-dom >=18 (optional)'],
      ['bundleDependencies', 'lit ^3'],
      ['devDependencies', 'vitest ^3'],
    ]);
    expect(dependencyNames(groups)).toEqual(['lit', 'react', 'react-dom', 'vitest']);
  });

  it('R-UI-221 NuGet: a group per target framework, one without a framework for all of them, an empty group kept', () => {
    const groups = nugetDependencies([
      { targetFramework: 'net8.0', dependencies: [{ id: 'Polly', range: '[8.0.0, )' }, { id: 5 }] },
      { dependencies: [{ id: 'System.Memory' }] },
      { targetFramework: 'net462', dependencies: [] },
      'junk',
    ]);
    expect(lines(groups)).toEqual([['net8.0', 'Polly [8.0.0, )'], ['All frameworks', 'System.Memory *'], ['net462']]);
    expect(nugetDependencies('not a list')).toEqual([]);
  });

  it('R-UI-221 Ansible Galaxy: one list without a heading', () => {
    expect(lines(ansibleDependencies({ dependencies: { 'community.general': '>=8.0.0' } }))).toEqual([[null, 'community.general >=8.0.0']]);
    expect(ansibleDependencies({})).toEqual([]);
  });

  it('R-UI-221 npm\'s Package details: the runtimes, the types, the tarball\'s facts in readable units, the install script and the publisher', () => {
    expect(
      npmFacts({ engines: { node: '>=20' }, types: 'index.d.ts', unpackedSize: 1_572_864, fileCount: 1200, hasInstallScript: true, publisher: 'ada' }),
    ).toEqual([
      ['Required runtimes', 'node >=20'],
      ['Types', 'index.d.ts'],
      ['Unpacked size', '1.5\u00a0MiB'],
      ['Files', '1,200'],
      ['Install script', 'Runs a script of the package when it is installed'],
      ['Publisher', 'ada'],
    ]);
    expect(npmFacts({ unpackedSize: 'big', fileCount: -1, hasInstallScript: 'yes' })).toEqual([]);
  });

  it('R-UI-221 Debian\'s Installed size in the unit a person reads, and none for a field that is no number', () => {
    expect(Object.fromEntries(debFacts({ installedSize: '18432' }))['Installed size']).toBe('18.0\u00a0MiB');
    expect(Object.fromEntries(debFacts({ installedSize: 'many' }))['Installed size']).toBeUndefined();
  });

  it('R-VULN-056 a Debian version names the releases of its suites with their end of life, beside its suites; suites of own names add nothing', () => {
    const facts = debFacts({ coordinates: ['bullseye/main', 'bookworm/main'], section: 'utils' }, [
      { product: 'debian', name: 'Debian 11', declared: 'bullseye', state: 'end_of_life', since: '2026-08-31' },
      { product: 'debian', name: 'Debian 12', declared: 'bookworm', state: 'supported', since: null },
    ]);
    expect(facts).toEqual([
      ['Suites and components', 'bullseye/main, bookworm/main'],
      ['End of life of the suites', 'Debian 11: end of life since 31.08.2026 (Mon.), Debian 12: supported'],
      ['Section', 'utils'],
    ]);
    expect(debFacts({ coordinates: ['stable/main'] })).toEqual([['Suites and components', 'stable/main']]);
  });

  it('R-DEB-3980 a Debian version says when its scripts run as root by which it has, and "none" only once they are read', () => {
    const says = (...names: string[]) => runNotes([{ kind: 'maintainer-scripts', names }], 'own').map((n) => `${n.text} ${n.files}`);
    expect(says('config', 'postinst')).toEqual(['Runs scripts of the package as root when it is installed or upgraded: config, postinst']);
    expect(says('postrm')).toEqual(['Runs scripts of the package as root when it is removed or upgraded: postrm']);
    expect(says('postinst', 'prerm')).toEqual(['Runs scripts of the package as root when it is installed, upgraded or removed: postinst, prerm']);
    const none = (m: Record<string, unknown>) => Object.fromEntries(debFacts(m))['Maintainer scripts'];
    expect([none({ maintainerScripts: [] }), none({}), none({ maintainerScripts: ['postinst'] })]).toEqual(['none', undefined, undefined]);
  });

  it('R-UI-221 every kind of what a version runs has its sentence, with the files after it only where the kind names some', () => {
    const says = (kind: Kind, ...names: string[]) =>
      runNotes([{ kind, names }], 'own').map((n) => [n.text, n.files, n.after].filter((x) => x).join(' | '));
    const sentences: Record<Kind, [names: string[], sentence: string][]> = {
      'install-script': [[[], 'Runs a script of the package when it is installed']],
      'build-logic': [[['build/A.targets', 'build/B.props'], 'Adds build logic that runs in every build of a project that references it: | build/A.targets, build/B.props']],
      analyzers: [[['analyzers/A.dll'], 'Adds analyzers or source generators that run in the compiler: | analyzers/A.dll']],
      'powershell-scripts': [[['tools/install.ps1'], 'Runs PowerShell scripts when Visual Studio installs it into a packages.config project: | tools/install.ps1']],
      'chocolatey-scripts': [
        [
          ['tools/chocolateyInstall.ps1'],
          'Runs PowerShell scripts when Chocolatey installs, upgrades or uninstalls it: | tools/chocolateyInstall.ps1 | ' +
            'A script may download further files from addresses it names; those downloads do not pass through Quader.',
        ],
      ],
      'maintainer-scripts': [[['preinst'], 'Runs scripts of the package as root when it is installed or upgraded: | preinst']],
      'install-scripts': [
        [['post-install', 'trigger'], 'Runs scripts of the package as root when it is installed, upgraded or removed: | post-install, trigger'],
        [['trigger'], 'Runs a script of the package as root when a package changes a folder it watches: | trigger'],
      ],
      'link-scripts': [
        [['bin/.own-post-link.sh'], 'Runs scripts when it is installed into or removed from an environment: | bin/.own-post-link.sh'],
        [
          ['bin/.a-post-link.sh', 'bin/.own-post-link.sh'],
          'Runs scripts when it is installed into or removed from an environment: | bin/.a-post-link.sh, bin/.own-post-link.sh',
        ],
        // R-CONDA-11570: those of other packages alone.
        [['bin/.a-post-link.sh'], 'Runs scripts when other packages are installed into or removed from an environment that holds it: | bin/.a-post-link.sh'],
      ],
      scriptlets: [
        [['%post'], 'Runs scripts of the package as root when it is installed, upgraded or removed: | %post'],
        [['%post', '%triggerin'], 'Runs scripts of the package as root when it is installed, upgraded or removed: | %post, %triggerin'],
        [['%triggerin', '%transfiletriggerin'], 'Runs scripts of the package as root when other packages are installed or removed: | %triggerin, %transfiletriggerin'],
      ],
      'source-only': [[[], "Has no wheel: installing it builds the source distribution, which runs the package's build code on the machine that installs it."]],
      'source-fallback': [[[], "Has a source distribution: where none of its wheels fits, installing builds it, which runs the package's build code."]],
      'source-install': [
        [[], 'Has a source package: installing it runs R code of the package.'],
        [['compiled code'], 'Has a source package: installing it runs R code of the package and compiles its sources.'],
      ],
      plugin: [[[], 'A Composer plugin: its code runs inside Composer in every project that allows it.']],
      'build-file': [
        [['mix', 'make'], "Compiled on the machine that uses it; the package's build file decides what runs: | mix, make"],
        [[], "Compiled on the machine that uses it; the package's build file decides what runs."],
      ],
      recipe: [[[], 'Its recipe is a Python file the Conan client runs when it installs the package.']],
      extensions: [[['ext/acme/extconf.rb'], 'Builds a native extension on the machine that installs it, which runs: | ext/acme/extconf.rb']],
      'extensions-fallback': [
        [['ext/acme/extconf.rb'], 'Where the version has no ready-built gem for the machine, installing it builds a native extension, which runs: | ext/acme/extconf.rb'],
      ],
      'build-script': [[['build.rs'], 'Has a build script that is compiled and run at every build of a project that depends on it: | build.rs']],
      'proc-macro': [[[], 'A procedural macro: its code runs in the compiler of a project that depends on it.']],
      'annotation-processor': [
        [
          ['org.acme.Builder', 'org.acme.Mapper'],
          'Has an annotation processor: its code can run in the compiler of a project that depends on it: | org.acme.Builder, org.acme.Mapper',
        ],
      ],
      provisioners: [[['local-exec'], 'Runs commands when it is applied, by its provisioners: | local-exec']],
      'build-hook': [[['hook/build.dart'], 'Has a build hook that runs when a project that depends on it is built: | hook/build.dart']],
    };
    for (const [kind, cases] of Object.entries(sentences) as [Kind, [string[], string][]][]) {
      for (const [names, sentence] of cases) expect(says(kind, ...names)).toEqual([sentence]);
    }
  });

  it('R-UI-221 a version that runs nothing, one Quader does not know it of and a kind of a newer server have no note', () => {
    expect(runNotes([], 'own')).toEqual([]);
    expect(runNotes(undefined, 'own')).toEqual([]);
    expect(runNotes([{ kind: 'toString' as Kind, names: [] }, { kind: 'recipe', names: [] }], 'own').map((n) => n.kind)).toEqual(['recipe']);
  });

  it('R-TF-013 Terraform: a provider names its protocols and the key ID of its signature, and its platforms with both hashes; a module none', () => {
    const provider = {
      kind: 'provider',
      protocols: ['5.0', '6.0'],
      keyId: '89ABCDEF89ABCDEF',
      platforms: [
        { os: 'darwin', arch: 'arm64', file: 'terraform-provider-inventory_0.3.0_darwin_arm64.zip', zh: 'zh:01', h1: 'h1:a=' },
        { os: 'linux', arch: 7, file: 'x.zip', zh: 'zh:02', h1: 'h1:b=' },
        'linux_amd64',
      ],
    };
    expect(terraformFacts(provider)).toEqual([
      ['Plugin protocols', '5.0, 6.0'],
      ['Signed by key ID', '89ABCDEF89ABCDEF'],
    ]);
    // an entry without its platform's words is skipped, as is one that is no object
    expect(terraformPlatforms(provider)).toEqual([
      { platform: 'darwin_arm64', file: 'terraform-provider-inventory_0.3.0_darwin_arm64.zip', zh: 'zh:01', h1: 'h1:a=' },
    ]);
    const module = { kind: 'module', archive: 'tar.gz', platforms: provider.platforms };
    expect(terraformFacts(module)).toEqual([]);
    expect(terraformPlatforms(module)).toEqual([]);
  });

  it('R-UI-221 a licence\'s address is a link only when it is http or https', () => {
    expect(licenseLink({ licenseUrl: 'https://licenses.nuget.org/MIT' })).toBe('https://licenses.nuget.org/MIT');
    expect(licenseLink({ licenseUrl: 'javascript:alert(1)' })).toBeNull();
    expect(licenseLink({})).toBeNull();
  });

  /*
   * The repository address of a NuGet package is the publisher's (the nuspec's <repository url>, up to the nuspec's 1 MiB, uncut by the
   * server). repositoryBase trims its trailing slashes with /\/+$/, which V8 matches in time quadratic in a run of slashes that does not
   * end the path: 20,000 of them hold the page's thread about 0.6 s, 160,000 about 40 s (Node 26, Apple M1 Ultra). Every reader of the
   * version's page runs it, an anonymous one on a public repository. Fails today.
   */
  it('R-UI-221 NuGet: a repository address of a long run of slashes is read in time linear in its length', () => {
    const url = 'https://github.com/' + '/'.repeat(20_000) + 'a';
    const start = performance.now();
    nugetRepository({ repositoryUrl: url, repositoryBranch: 'main' });
    expect(performance.now() - start).toBeLessThan(100);
  });

  it('R-RPM-026 an RPM version names its architectures, build and source, its requirements of one architecture and its newest changes', () => {
    const m = {
      describedArch: 'x86_64',
      architectures: ['src', 'x86_64'],
      buildTime: '2026-01-01T00:00:00Z',
      sourceRpm: 'hello-1.0-1.el10.src.rpm',
      installedSize: 2048,
      vendor: 7,
      requires: [
        { name: 'bash', op: '>=', version: '4.0' },
        { name: '/bin/sh', op: '', version: '' },
      ],
      provides: [{ name: 'hello', op: '=', version: '1.0-1.el10' }],
      changelog: [
        {
          author: 'Ada <ada@example.org> - 1.0-1',
          date: '2026-01-02T00:00:00Z',
          text: '- First.\n',
        },
      ],
    };
    expect(rpmFacts(m).map((f) => f[0])).toEqual([
      'Architectures',
      'Built',
      'Source package',
      'Installed size',
    ]);
    expect(rpmFacts(m)[3]![1]).toBe(formatSize(2048));
    // R-RPM-8530: "none" only once every file's header is read; the scriptlets a version has stand below the facts.
    const scripts = (runs?: PackageVersion['runs']) => Object.fromEntries(rpmFacts(m, runs))['Scriptlets'];
    expect([scripts([]), scripts(), scripts([{ kind: 'scriptlets', names: ['%post'] }])]).toEqual(['none', undefined, undefined]);
    expect(lines(rpmDependencies(m))).toEqual([
      ['Requires (x86_64)', 'bash >= 4.0', '/bin/sh'],
      ['Provides (x86_64)', 'hello = 1.0-1.el10'],
    ]);
    expect(rpmChangelog(m)).toEqual([
      {
        date: expect.any(String),
        at: '2026-01-02T00:00:00Z',
        author: 'Ada <ada@example.org> - 1.0-1',
        text: '- First.',
        masked: 0,
      },
    ]);
    expect(rpmDependencies({})).toEqual([]);
  });

  it('R-RPM-026 a cut list says how many more each kind has and how long the list is, a whole one nothing', () => {
    const row = (name: string) => ({ name, op: '', version: '' });
    const [requires, provides] = rpmDependencies({
      describedArch: 'x86_64',
      requires: [row('bash')],
      requiresTotal: 1,
      provides: [row('kernel'), row('kernel(a)'), row('kmod(b)')],
      providesTotal: 16519,
      providesKinds: [{ name: 'kernel', count: 16177, shown: 10 }, { name: '', count: 31, shown: 0 }, { name: 'kmod', count: '7' }, null],
    });
    expect(requires).not.toHaveProperty('cut');
    expect(provides!.cut).toEqual({
      kinds: ['kernel(…):\u00a016,167\u00a0more', 'Other kinds:\u00a031\u00a0more'],
      sentence: "3 of 16,519\u00a0shown. The repository's index lists every one.",
    });
  });
});
