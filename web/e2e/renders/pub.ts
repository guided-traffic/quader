import { gzipSync } from 'node:zlib';
import { APIRequestContext } from '@playwright/test';
import { expectStatus, patient, tarEntry } from './seed';

/*
 * The Dart and Flutter packages of the renders (formats/pub.md R-PUB-011, R-PUB-012, R-PUB-025, R-PUB-026). The seed puts each archive at
 * its path under `/files/`, which is a publish with every check of `dart pub publish`. Each archive is a gzipped tar of a pubspec, one line
 * of Dart and the texts its package has, a few kilobytes at most, with a fixed time in every entry, so its bytes and its checksum are the
 * same on every machine. The same archive again is no change.
 *
 *   acme_design 2.1.0     a Flutter package: README, CHANGELOG, license, twelve dependencies of three kinds, three dev dependencies and a
 *                         build hook
 *   acme_design 2.0.1     retracted with its reason (R-PUB-012)
 *   acme_design 2.0.0     the version before it
 *   acme_core 1.4.0+2     a Dart package acme_design names in this repository, so its name links
 *   acme_http_client      discontinued, replaced by acme_core (R-PUB-012)
 *   a long name           a pre-release alone, without a README
 */

/**
 * The repositories, all in the other project: the local one the seed publishes to, at Public; an empty local one; a remote of pub.dev,
 * which fetches nothing in the profile: its tab Upstream is answered in the browser (upstream.ts); and the virtual over the first and the
 * remote, the local one its deploy target, at Internal.
 */
export const pubRepos = { local: 'dart-local', empty: 'dart-prototypes', remote: 'pub-dev', virtual: 'dart' } as const;

/** The packages as the screens open them. */
export const pubPackage = { format: 'pub', name: 'acme_design', repo: pubRepos.local, version: '2.1.0', retracted: '2.0.1' } as const;
export const pubDiscontinued = { format: 'pub', name: 'acme_http_client', repo: pubRepos.local, version: '0.9.4', replacement: 'acme_core' } as const;
export const pubLongName = { format: 'pub', name: 'acme_customer_portal_accessibility_widgets_for_flutter', repo: pubRepos.local, version: '0.3.0-dev.1' } as const;

/** The reason of the retraction: long enough to wrap the banner at 390 px. */
const RETRACTION = 'Buttons lose their focus ring in high-contrast mode on Windows; 2.1.0 has the fix.';

interface PubArchive {
  readonly name: string;
  readonly version: string;
  /** The pubspec's lines after its name, version and description. */
  readonly pubspec: readonly string[];
  readonly description: string;
  readonly texts?: Readonly<Record<string, string>>;
}

const README = `# acme_design

The design system of Acme's Flutter apps: colours, type, spacing and the widgets every app shares.

## Getting started

Add the package and wrap your app in an \`AcmeTheme\`:

\`\`\`dart
import 'package:acme_design/acme_design.dart';

void main() => runApp(const AcmeTheme(child: PortalApp()));
\`\`\`

## What is in it

| Widget | Use |
|---|---|
| \`AcmeButton\` | The one button, with its three emphases |
| \`AcmeField\` | A text field with its label, hint and error |
| \`AcmeScaffold\` | The page frame with the app bar of the portal |

Dark and light follow the platform; \`AcmeTheme.brightness\` sets one.
`;

const CHANGELOG = `## 2.1.0

- \`AcmeButton\` keeps its focus ring in high-contrast mode on Windows.
- New: \`AcmeScaffold.bottomBar\`.

## 2.0.1

- \`AcmeField\` shows its error under the hint.

## 2.0.0

- **Breaking:** \`AcmeTheme\` takes a \`child\` in place of a \`builder\`.
`;

const LICENSE = `Copyright 2026 Acme. All rights reserved.

Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:

    * Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.
    * Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.
    * Neither the name of Acme nor the names of its contributors may be used to endorse or promote products derived from this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES ARE DISCLAIMED.
`;

const LINKS = [
  'homepage: https://design.example-company.com',
  'repository: https://git.example-company.com/mobile/acme_design',
  'issue_tracker: https://git.example-company.com/mobile/acme_design/-/issues',
  'documentation: https://design.example-company.com/flutter',
];

const design = (version: string): PubArchive => ({
  name: pubPackage.name,
  version,
  description: "The design system of Acme's Flutter apps: colours, type, spacing and the widgets every app shares.",
  pubspec: [
    ...LINKS,
    'topics: [design-system, widgets, accessibility]',
    'environment:',
    '  sdk: ^3.9.0',
    "  flutter: '>=3.35.0'",
    'dependencies:',
    '  flutter:',
    '    sdk: flutter',
    '  flutter_localizations:',
    '    sdk: flutter',
    '  acme_core: ^1.4.0',
    '  collection: ^1.19.0',
    '  go_router: ^16.2.0',
    '  google_fonts: ^6.3.0',
    '  intl: any',
    "  meta: '>=1.16.0 <2.0.0'",
    '  provider: ^6.1.5',
    '  vector_math: ^2.2.0',
    '  acme_icons:',
    '    hosted: https://pub.example-company.com',
    '    version: ^4.0.0',
    '  acme_charts:',
    '    git:',
    '      url: https://git.example-company.com/mobile/acme_charts.git',
    '      ref: v0.8.2',
    '      path: packages/acme_charts',
    'dev_dependencies:',
    '  flutter_test:',
    '    sdk: flutter',
    '  flutter_lints: ^6.0.0',
    '  golden_toolkit: ^0.15.0',
  ],
  texts: { 'README.md': README, 'CHANGELOG.md': CHANGELOG, LICENSE },
});

const dart = (name: string, version: string, description: string, texts: Readonly<Record<string, string>>): PubArchive => ({
  name,
  version,
  description,
  pubspec: [`repository: https://git.example-company.com/mobile/${name}`, 'environment:', '  sdk: ^3.9.0', 'dependencies:', '  meta: ^1.16.0', 'dev_dependencies:', '  lints: ^6.0.0', '  test: ^1.26.0'],
  texts,
});

const PACKAGES: readonly PubArchive[] = [
  dart('acme_core', '1.4.0+2', 'Results, money and dates the Dart packages of Acme share.', { 'README.md': '# acme_core\n\nResults, money and dates.\n', LICENSE }),
  dart(pubDiscontinued.name, pubDiscontinued.version, 'The HTTP client of the first apps.', { 'README.md': '# acme_http_client\n\nUse acme_core instead.\n' }),
  { ...design(pubLongName.version), name: pubLongName.name, description: 'Larger targets, spoken labels and reduced motion for the widgets of the customer portal.', texts: {} },
  design('2.0.0'),
  design(pubPackage.retracted),
  { ...design(pubPackage.version), texts: { ...design(pubPackage.version).texts, 'hook/build.dart': '/// Compiles the shaders.\nvoid main(List<String> args) {}\n' } },
];

/** The archive Upload package's walk chooses (R-PUB-025): a version the seed does not publish; the walk's answer stores it. */
export const pubUpload: PubArchive = design('2.2.0');

/** A version's archive as `dart pub publish --to-archive` writes it: a gzipped tar, with a fixed time and system in its header. */
export function pubArchive(p: PubArchive): Buffer {
  const pubspec = [`name: ${p.name}`, `version: ${p.version}`, `description: ${JSON.stringify(p.description)}`, ...p.pubspec, ''].join('\n');
  const files: [string, string][] = [['pubspec.yaml', pubspec], [`lib/${p.name}.dart`, `/// ${p.description}\nlibrary;\n`], ...Object.entries(p.texts ?? {})];
  const out = gzipSync(Buffer.concat([...files.map(([name, text]) => tarEntry(name, Buffer.from(text))), Buffer.alloc(1024)]), { level: 9 });
  out.writeUInt32LE(0, 4);
  out[9] = 0xff;
  return out;
}

/** The path of a version's archive in its repository. */
export const pubPath = (p: { readonly name: string; readonly version: string }): string => `packages/${p.name}/versions/${p.version}.tar.gz`;

/** Publishes the packages, retracts acme_design 2.0.1 and discontinues acme_http_client; a second run changes nothing. */
export async function seedPub(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const headers = { Authorization: `Bearer ${token}` };
  for (const p of PACKAGES) {
    const path = `/files/${project}/${pubRepos.local}/${pubPath(p).replace('+', '%2B')}`;
    const res = await patient(() => ctx.put(path, { data: pubArchive(p), headers: { ...headers, 'Content-Type': 'application/octet-stream' } }));
    await expectStatus(res, [200, 201], `publish ${p.name} ${p.version}`);
  }
  const packages = `/api/v1/projects/${project}/repositories/${pubRepos.local}/packages`;
  const retraction = { version: pubPackage.retracted, reason: RETRACTION };
  await expectStatus(await patient(() => ctx.put(`${packages}/${pubPackage.name}/yank`, { data: retraction, headers })), [200], `retract ${pubPackage.name}`);
  const discontinuation = { alternatePackage: { name: pubDiscontinued.replacement } };
  const res = await patient(() => ctx.put(`${packages}/${pubDiscontinued.name}/deprecation`, { data: discontinuation, headers }));
  await expectStatus(res, [200], `discontinue ${pubDiscontinued.name}`);
}
