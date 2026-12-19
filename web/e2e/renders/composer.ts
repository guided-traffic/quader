import { APIRequestContext } from '@playwright/test';
import { zipArchive } from './advisories';
import { expectStatus, patient } from './seed';

/*
 * The Composer repositories and packages of the renders (formats/composer.md R-COMPOSER-018, R-COMPOSER-025): a remote of Packagist in
 * the platform project, whose tab Upstream the walk of upstream.ts answers in the browser, and a local repository the seed uploads two
 * versions to with one PUT each, as a pipeline's curl --upload-file sends them. Each archive is a zip of a forge's tag (one top-level
 * directory) with composer.json, a source file and, for symfony/console, its README, a few kilobytes, so its bytes and its SHA-1 are the
 * same on every machine. A version stored already answers 200, which is kept.
 *
 *   symfony/console v7.2.1  a README, the block Package, five require and eleven require-dev packages, three platform packages (one of
 *                           require-dev), what it provides, five conflicts and what it suggests (R-COMPOSER-025)
 *   symfony/string v7.2.0   the dependency symfony/console names in this repository, so its name links
 *
 * The screens of the virtual class and the creation flows come with their package (COMPOSER-9).
 */

/** The repositories, in the other project: a remote of Packagist and the local one the seed uploads to. */
export const composerRepos = { remote: 'packagist', local: 'php-local' } as const;

/** The package the screens open: the package's key is its name in lower case (R-COMPOSER-003). */
export const composerPackage = { format: 'composer', name: 'symfony/console', repo: composerRepos.local, version: 'v7.2.1' } as const;

interface PackageSpec {
  readonly name: string;
  readonly version: string;
  readonly manifest: Record<string, unknown>;
  readonly readme?: string;
}

const README = [
  'Console Component',
  '=================',
  '',
  'The Console component eases the creation of beautiful and testable command line interfaces.',
  '',
  'Sponsor',
  '-------',
  '',
  'Help Symfony by [sponsoring][1] its development!',
  '',
  'Resources',
  '---------',
  '',
  ' * [Documentation](https://symfony.com/doc/current/components/console.html)',
  ' * [Contributing](https://symfony.com/doc/current/contributing/index.html)',
  ' * [Report issues](https://github.com/symfony/symfony/issues) and',
  '   [send Pull Requests](https://github.com/symfony/symfony/pulls)',
  '   in the [main Symfony repository](https://github.com/symfony/symfony)',
  '',
  '[1]: https://symfony.com/sponsor',
  '',
].join('\n');

const sf = (constraint: string, ...names: string[]): Record<string, string> => Object.fromEntries(names.map((n) => [`symfony/${n}`, constraint]));

const PACKAGES: readonly PackageSpec[] = [
  {
    name: 'symfony/string',
    version: 'v7.2.0',
    manifest: {
      name: 'symfony/string',
      type: 'library',
      description: 'Provides an object-oriented API to strings and deals with bytes, UTF-8 code points and grapheme clusters in a unified way',
      keywords: ['string', 'utf8', 'utf-8', 'grapheme', 'i18n', 'unicode'],
      homepage: 'https://symfony.com',
      license: 'MIT',
      require: { php: '>=8.2', 'symfony/polyfill-ctype': '~1.8', 'symfony/polyfill-intl-grapheme': '~1.0', 'symfony/polyfill-mbstring': '~1.0' },
      time: '2024-11-13T13:31:26+00:00',
    },
  },
  {
    name: composerPackage.name,
    version: composerPackage.version,
    readme: README,
    manifest: {
      name: 'symfony/console',
      type: 'library',
      description: 'Eases the creation of beautiful and testable command line interfaces',
      keywords: ['console', 'cli', 'command-line', 'terminal'],
      homepage: 'https://symfony.com',
      license: 'MIT',
      authors: [
        { name: 'Fabien Potencier', email: 'fabien@symfony.com' },
        { name: 'Symfony Community', homepage: 'https://symfony.com/contributors' },
      ],
      require: {
        php: '>=8.2',
        'ext-mbstring': '*',
        'symfony/deprecation-contracts': '^2.5|^3',
        'symfony/polyfill-mbstring': '~1.0',
        'symfony/service-contracts': '^2.5|^3',
        'symfony/string': '^6.4|^7.0',
      },
      'require-dev': {
        'ext-pcntl': '*',
        ...sf('^6.4|^7.0', 'config', 'dependency-injection', 'event-dispatcher', 'http-foundation', 'http-kernel', 'lock', 'messenger', 'process', 'stopwatch', 'var-dumper'),
        'psr/log': '^1|^2|^3',
      },
      provide: { 'psr/log-implementation': '1.0|2.0|3.0' },
      conflict: sf('<6.4', 'dependency-injection', 'dotenv', 'event-dispatcher', 'lock', 'process'),
      suggest: { 'symfony/event-dispatcher': '', 'symfony/lock': '', 'symfony/process': '', 'psr/log': 'For using the console logger' },
      support: { issues: 'https://github.com/symfony/symfony/issues', source: 'https://github.com/symfony/console/tree/v7.2.1' },
      time: '2024-12-11T03:49:26+00:00',
    },
  },
];

/** The archive of a version as a forge's archive of its tag holds it: one top-level directory. */
function archive(p: PackageSpec): Buffer {
  const root = `${p.name.replace('/', '-')}-${p.version}/`;
  const entries = [
    { name: `${root}composer.json`, data: Buffer.from(JSON.stringify(p.manifest, null, 4) + '\n') },
    { name: `${root}Application.php`, data: Buffer.from(`<?php\n\nnamespace Symfony\\Component\\${p.name === 'symfony/string' ? 'String' : 'Console'};\n`) },
  ];
  if (p.readme) entries.push({ name: `${root}README.md`, data: Buffer.from(p.readme) });
  return zipArchive(entries);
}

/** Uploads the versions; a second run's upload is a repeat of the same bytes. */
export async function seedComposer(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  for (const p of PACKAGES) {
    const path = `/api/composer/${project}/${composerRepos.local}/${p.name}/${p.version}.zip`;
    const res = await patient(() => ctx.put(path, { data: archive(p), headers: { ...auth, 'Content-Type': 'application/zip' } }));
    await expectStatus(res, [200, 201], `upload ${p.name} ${p.version}`);
  }
}
