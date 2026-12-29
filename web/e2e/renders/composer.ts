import { APIRequestContext } from '@playwright/test';
import { zipArchive } from './advisories';
import { expectStatus, patient } from './seed';

/*
 * The Composer repositories and packages of the renders (formats/composer.md R-COMPOSER-018, R-COMPOSER-019, R-COMPOSER-025), in the
 * platform project: a remote of Packagist, whose tab Upstream the walk of upstream.ts answers in the browser; a local repository the seed
 * uploads to with one PUT each, as a pipeline's curl --upload-file sends them (R-COMPOSER-009); and the virtual over both, the local one
 * its deploy target (R-COMPOSER-020). Each archive is a zip of a few kilobytes, so its bytes and its SHA-1 are the same on every machine.
 * A version stored already answers 200, which is kept.
 *
 *   symfony/console v7.2.1  a README, the block Package, five require and eleven require-dev packages, three platform packages (one of
 *                           require-dev), what it provides, five conflicts and what it suggests (R-COMPOSER-025)
 *   symfony/string v7.2.0   the dependency symfony/console names in this repository, so its name links
 *   acme/billing 1.2.0 and 1.3.0, acme/http-client 2.0.1   the platform team's own packages, a composer.json and one class each;
 *                           acme/http-client abandoned for acme/billing (R-COMPOSER-012)
 *   acme/composer-licences 1.0.0  a Composer plugin, whose page says that its code runs inside Composer (R-UI-221)
 *
 * A dev version is a remote's alone (a local holds tagged versions, Q-COMPOSER-13), and the remote fetches nothing in the profile: no render
 * shows one.
 */

/** The repositories, in the other project: a remote of Packagist, the local one the seed uploads to and the virtual over both. */
export const composerRepos = { remote: 'packagist', local: 'php-local', virtual: 'php' } as const;

/** The package the screens open: the package's key is its name in lower case (R-COMPOSER-003). */
export const composerPackage = { format: 'composer', name: 'symfony/console', repo: composerRepos.local, version: 'v7.2.1' } as const;

/** The abandoned package, with the package to use instead (R-COMPOSER-012). */
export const composerAbandoned = { format: 'composer', name: 'acme/http-client', repo: composerRepos.local, version: '2.0.1', replacement: 'acme/billing' } as const;

/** The plugin, whose version says what it runs (R-UI-221). */
export const composerPlugin = { format: 'composer', name: 'acme/composer-licences', repo: composerRepos.local, version: '1.0.0' } as const;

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

const ACME = [
  { name: 'acme/billing', version: '1.2.0', description: 'Invoices and payment runs of the platform team.' },
  { name: 'acme/billing', version: '1.3.0', description: 'Invoices and payment runs of the platform team.' },
  { name: 'acme/http-client', version: '2.0.1', description: 'The HTTP client the platform services share.' },
  { name: composerPlugin.name, version: composerPlugin.version, description: 'Writes the licences of the installed packages into one file.', type: 'composer-plugin' },
] as const;

/**
 * The archive the upload dialog's render chooses (R-COMPOSER-025): a new version of acme/billing as `composer archive` writes it, whose
 * composer.json names the version or, as it mostly does, none.
 */
export function composerUploadArchive(version: string | null): Buffer {
  const composerJson = { name: 'acme/billing', description: ACME[0].description, type: 'library', license: 'MIT', ...(version ? { version } : {}) };
  return zipArchive([
    { name: 'composer.json', data: Buffer.from(JSON.stringify(composerJson, null, 4) + '\n') },
    { name: 'src/Client.php', data: Buffer.from(`<?php\n\nnamespace Acme;\n\nfinal class Client\n{\n}\n`) },
  ]);
}

/** The archive of a version as `composer archive` writes it: its composer.json and one class. */
function acmeArchive(p: (typeof ACME)[number]): Buffer {
  const composerJson = {
    name: p.name,
    description: p.description,
    type: 'type' in p ? p.type : 'library',
    license: 'MIT',
    require: { php: '>=8.2', ...('type' in p ? { 'composer-plugin-api': '^2.6' } : {}) },
    autoload: { 'psr-4': { 'Acme\\': 'src/' } },
  };
  return zipArchive([
    { name: 'composer.json', data: Buffer.from(JSON.stringify(composerJson, null, 4) + '\n') },
    { name: 'src/Client.php', data: Buffer.from(`<?php\n\nnamespace Acme;\n\nfinal class Client\n{\n}\n`) },
  ]);
}

/** Uploads the versions; a second run's upload is a repeat of the same bytes. */
export async function seedComposer(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  for (const p of PACKAGES) {
    const path = `/api/composer/${project}/${composerRepos.local}/${p.name}/${p.version}.zip`;
    const res = await patient(() => ctx.put(path, { data: archive(p), headers: { ...auth, 'Content-Type': 'application/zip' } }));
    await expectStatus(res, [200, 201], `upload ${p.name} ${p.version}`);
  }
  for (const p of ACME) {
    const path = `/api/composer/${project}/${composerRepos.local}/${p.name}/${p.version}.zip`;
    const res = await patient(() => ctx.put(path, { data: acmeArchive(p), headers: { ...auth, 'Content-Type': 'application/zip' } }));
    await expectStatus(res, [200, 201], `upload ${p.name} ${p.version}`);
  }
  // Composer's abandoned is the package's deprecation, with the package to use instead and no message (R-COMPOSER-012); the same mark
  // again answers 200.
  const deprecation = `/api/v1/projects/${project}/repositories/${composerRepos.local}/packages/${encodeURIComponent(composerAbandoned.name)}/deprecation`;
  const res = await patient(() => ctx.put(deprecation, { data: { alternatePackage: { name: composerAbandoned.replacement } }, headers: auth }));
  await expectStatus(res, [200], `abandon ${composerAbandoned.name}`);
}
