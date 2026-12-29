import { gzipSync } from 'node:zlib';
import { APIRequestContext, Page, expect } from '@playwright/test';
import { Schema, amend } from './answer';
import { ar, debPackage, expectStatus, otherProject, patient, tarGz } from './seed';
import { settleAct } from './settle';

/**
 * Debian packages that tell what Debian tells about a package (W-30 G8, R-DEB-038, R-DEB-039): every relation field with alternatives and
 * long constraints, a long description of several paragraphs with a list, a changelog of thirty entries, a copyright file in the
 * machine-readable format and 300 files in two architectures; a package of more files than Quader keeps; and one whose data archive is no
 * archive, which Quader stores and serves and does not read. Their maintainer scripts (R-DEB-3980): all five with a long one (docsDeb), a
 * program, one too large and one that lost characters (forwarderDeb), those of a removal alone (brokenDeb) and none (docLinkedDeb); the
 * states no upload keeps are answered in the browser (debScriptStates). The seed uploads the packages into the Debian repository of the
 * other project and waits until the reader has run.
 */
export const docsDeb = { format: 'deb', name: 'acme-observability-agent', version: '4.2.0-3' } as const;
export const manyFilesDeb = { format: 'deb', name: 'acme-icon-theme', version: '2026.11-1', files: 10_050 } as const;
export const brokenDeb = { format: 'deb', name: 'acme-legacy-tools', version: '0.9-1' } as const;
/** A package whose documentation directory links to the agent's, as a -dev package does (R-DEB-039): its tab Changelog links the agent. */
export const docLinkedDeb = { format: 'deb', name: 'acme-observability-agent-dev', version: '4.2.0-3' } as const;
/** A package that uses acme-observability-agent under its own name and under a name it provides (R-API-086, used-by.ts). */
export const forwarderDeb = { format: 'deb', name: 'acme-log-forwarder', version: '1.0.0-1' } as const;

/** A tar entry of a regular file, a directory (a name ending in `/`) or a symbolic link (`link`). */
function entry(name: string, content: Buffer, link = ''): Buffer {
  const header = Buffer.alloc(512);
  const octal = (value: number, width: number): string => value.toString(8).padStart(width - 1, '0') + '\0';
  const dir = name.endsWith('/');
  header.write(name, 0, 100, 'utf8');
  header.write(octal(dir ? 0o755 : 0o644, 8), 100, 'ascii');
  header.write(octal(0, 8), 108, 'ascii');
  header.write(octal(0, 8), 116, 'ascii');
  header.write(octal(link !== '' ? 0 : content.length, 12), 124, 'ascii');
  header.write(octal(1767225600, 12), 136, 'ascii');
  header.write(' '.repeat(8), 148, 'ascii');
  header.write(dir ? '5' : link !== '' ? '2' : '0', 156, 'ascii');
  header.write(link, 157, 100, 'utf8');
  header.write('ustar\0' + '00', 257, 'ascii');
  let sum = 0;
  for (const b of header) sum += b;
  header.write(octal(sum, 7) + ' ', 148, 'ascii');
  const pad = (512 - (content.length % 512)) % 512;
  return Buffer.concat([header, link !== '' ? Buffer.alloc(0) : content, Buffer.alloc(link !== '' ? 0 : pad)]);
}

function dataTar(entries: readonly Buffer[]): Buffer {
  return gzipSync(Buffer.concat([...entries, Buffer.alloc(1024)]));
}

function changelog(name: string): string {
  const out: string[] = [];
  const changes = [
    'Ship the journal reader as a systemd unit of its own.',
    'Retry a batch with backoff while the log store answers 503.',
    'Keep the position in each file across restarts (closes: #2041).',
    'Rebuild against libssl3t64.',
    'Bound the memory of the batch queue to 64 MiB.',
  ];
  for (let i = 30; i >= 1; i--) {
    const minor = Math.floor(i / 10);
    const version = `4.${minor}.${i % 10}-${(i % 3) + 1}`;
    const day = String(((i * 7) % 28) + 1).padStart(2, '0');
    out.push(
      `${name} (${version}) unstable; urgency=medium\n\n` +
        `  * ${changes[i % changes.length]}\n` +
        (i % 4 === 0 ? `  * Update the translations of the setup prompts.\n  * Raise Standards-Version to 4.7.0.\n` : '') +
        `\n -- Platform engineering <platform@example.invalid>  Mon, ${day} Sep 2026 10:${String(i).padStart(2, '0')}:00 +0000\n`,
    );
  }
  return out.join('\n');
}

const copyright = `Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/
Upstream-Name: acme-observability-agent
Upstream-Contact: Platform engineering <platform@example.invalid>
Source: https://git.example.invalid/platform/acme-observability-agent

Files: *
Copyright: 2023-2026 Acme Platform Engineering
License: Apache-2.0

Files: vendor/github.com/klauspost/compress/*
Copyright: 2019 Klaus Post
License: BSD-3-Clause

Files: debian/*
Copyright: 2024-2026 Platform engineering <platform@example.invalid>
License: GPL-2+

License: Apache-2.0
 Licensed under the Apache License, Version 2.0 (the "License");
 you may not use this file except in compliance with the License.
 .
 On Debian systems, the complete text of the Apache License 2.0 can be
 found in "/usr/share/common-licenses/Apache-2.0".

License: BSD-3-Clause
 Redistribution and use in source and binary forms, with or without
 modification, are permitted provided that the conditions are met.

License: GPL-2+
 On Debian systems, the complete text of the GNU General Public License
 version 2 can be found in "/usr/share/common-licenses/GPL-2".
`;

function control(fields: string, scripts: readonly (readonly [string, string | Buffer])[] = []): Buffer {
  return tarGz([['./', Buffer.alloc(0)], ['./control', Buffer.from(fields)], ...scripts.map(([name, body]) => [`./${name}`, Buffer.from(body)] as const)]);
}

/** The scripts of the agent, as a packager writes them: the postinst is longer than what the page shows of a script at first. */
const agentScripts: readonly (readonly [string, string])[] = [
  ['config', '#!/bin/sh\nset -e\n\n. /usr/share/debconf/confmodule\n\ndb_input high acme-observability-agent/endpoint || true\ndb_go || true\n'],
  ['preinst', '#!/bin/sh\nset -e\n\nif [ "$1" = upgrade ] && dpkg --compare-versions "$2" lt 4.0~; then\n\trm -f /etc/cron.d/acme-agent\nfi\n'],
  [
    'postinst',
    `#!/bin/sh
# Prepares the host for acme-observability-agent.
set -e

. /usr/share/debconf/confmodule

USER=acme-agent
GROUP=acme-agent
STATE=/var/lib/acme-observability-agent
CONFIG=/etc/acme-observability-agent/agent.yaml

create_user() {
\tif ! getent group "$GROUP" >/dev/null; then
\t\taddgroup --quiet --system "$GROUP"
\tfi
\tif ! getent passwd "$USER" >/dev/null; then
\t\tadduser --quiet --system --ingroup "$GROUP" --home "$STATE" --no-create-home --gecos "Acme observability agent" "$USER"
\tfi
\t# The agent reads the journal and the files under /var/log.
\tfor group in adm systemd-journal; do
\t\tif getent group "$group" >/dev/null; then
\t\t\tadduser --quiet "$USER" "$group"
\t\tfi
\tdone
}

write_endpoint() {
\tdb_get acme-observability-agent/endpoint
\tif [ -n "$RET" ] && [ ! -e "$CONFIG" ]; then
\t\tinstall -d -m 0755 "$(dirname "$CONFIG")"
\t\tprintf 'endpoint: %s\\n' "$RET" >"$CONFIG"
\t\tchown root:"$GROUP" "$CONFIG"
\t\tchmod 0640 "$CONFIG"
\tfi
\tdb_stop
}

case "$1" in
configure)
\tcreate_user
\twrite_endpoint
\tinstall -d -o "$USER" -g "$GROUP" -m 0750 "$STATE"
\t;;
abort-upgrade | abort-remove | abort-deconfigure) ;;
*)
\techo "postinst called with unknown argument: $1" >&2
\texit 1
\t;;
esac

if [ -d /run/systemd/system ]; then
\tsystemctl --system daemon-reload >/dev/null || true
\tif [ -n "$2" ]; then
\t\tdeb-systemd-invoke restart acme-observability-agent.service >/dev/null || true
\telse
\t\tdeb-systemd-invoke start acme-observability-agent.service >/dev/null || true
\tfi
fi

exit 0
`,
  ],
  ['prerm', '#!/bin/sh\nset -e\n\nif [ -d /run/systemd/system ] && [ "$1" = remove ]; then\n\tdeb-systemd-invoke stop acme-observability-agent.service >/dev/null || true\nfi\n'],
  ['postrm', '#!/bin/sh\nset -e\n\nif [ "$1" = purge ]; then\n\trm -rf /var/lib/acme-observability-agent /etc/acme-observability-agent\nfi\n'],
];

/** The scripts of the forwarder: a compiled program, one past what Quader keeps and one with characters the text leaves out. */
const forwarderScripts: readonly (readonly [string, string | Buffer])[] = [
  ['preinst', Buffer.concat([Buffer.from('\u007fELF'), Buffer.alloc(3072)])],
  ['postinst', Array.from({ length: 3200 }, (_, i) => `install -m 0644 /usr/share/acme/rules/${i}.yaml /etc/acme\n`).join('')],
  ['postrm', '#!/bin/sh\n# \u2066J\u00f6rg\u2069: keep the queue on removal\u200e\nset -e\nprintf \'\u001b[1mremoved\\n\'\n'],
];

/** The package of every relation field: 300 files, a link, the changelog and the copyright, for one architecture. */
function docsPackage(arch: string): Buffer {
  const { name, version } = docsDeb;
  const fields =
    `Package: ${name}\nSource: acme-observability (4.2.0-3)\nVersion: ${version}\nArchitecture: ${arch}\n` +
    'Maintainer: Platform engineering <platform@example.invalid>\nInstalled-Size: 18432\n' +
    'Pre-Depends: init-system-helpers (>= 1.54~)\n' +
    'Depends: libc6 (>= 2.36), libssl3t64 (>= 3.0.0) | libssl3 (>= 3.0.0), libsystemd0 (>= 252), adduser, ' +
    'python3:any (>= 3.11~), default-logrotate | logrotate (>= 3.21.0-1~deb12u1)\n' +
    'Recommends: ca-certificates, acme-observability-agent-doc (= 4.2.0-3)\n' +
    'Suggests: acme-observability-dashboards, prometheus-node-exporter [amd64 arm64]\n' +
    'Enhances: rsyslog, systemd-journal-remote\n' +
    'Breaks: acme-log-shipper (<< 3.0~)\nConflicts: acme-agent-legacy\nReplaces: acme-log-shipper (<< 3.0~)\n' +
    'Provides: acme-telemetry-agent (= 4.2.0), log-shipper\n' +
    'Section: admin\nPriority: optional\nMulti-Arch: foreign\nHomepage: https://git.example.invalid/platform/acme-observability-agent\n' +
    'Description: collects the logs, metrics and traces of a host for the platform\n' +
    ' acme-observability-agent follows the journal and the files under /var/log, reads the\n' +
    ' metrics of the host and of its services, and sends both to the platform\'s stores over\n' +
    ' TLS, retrying while a store is away.\n' +
    ' .\n' +
    ' It ships the following components:\n' +
    '  * the log shipper, which keeps its position in each file across restarts;\n' +
    '  * the metrics reader, with collectors for the kernel, systemd and the network;\n' +
    '  * the trace relay, which forwards OTLP from local services.\n' +
    ' .\n' +
    ' This package holds the agent and its systemd units; the dashboards are in\n' +
    ' acme-observability-dashboards.\n';
  const entries: Buffer[] = [entry('./', Buffer.alloc(0)), entry('./usr/', Buffer.alloc(0)), entry('./usr/bin/', Buffer.alloc(0))];
  entries.push(entry(`./usr/bin/${name}`, Buffer.from('#!/bin/sh\necho agent\n')));
  entries.push(entry('./usr/bin/acme-agent', Buffer.alloc(0), name));
  entries.push(entry(`./usr/share/doc/${name}/`, Buffer.alloc(0)));
  entries.push(entry(`./usr/share/doc/${name}/changelog.Debian.gz`, gzipSync(Buffer.from(changelog(name)))));
  entries.push(entry(`./usr/share/doc/${name}/copyright`, Buffer.from(copyright)));
  const libdir = arch === 'arm64' ? 'aarch64-linux-gnu' : 'x86_64-linux-gnu';
  for (let i = 0; i < 296; i++) {
    const group = ['collectors', 'shippers', 'relays', 'templates'][i % 4];
    entries.push(entry(`./usr/lib/${libdir}/${name}/${group}/module-${String(i).padStart(3, '0')}.so`, Buffer.alloc((i % 7) * 100)));
  }
  return ar([
    ['debian-binary', Buffer.from('2.0\n')],
    ['control.tar.gz', control(fields, agentScripts)],
    ['data.tar.gz', dataTar(entries)],
  ]);
}

/** A package of more files than Quader keeps of a list (10,000). */
function manyFilesPackage(): Buffer {
  const { name, version, files } = manyFilesDeb;
  const fields =
    `Package: ${name}\nVersion: ${version}\nArchitecture: all\nMaintainer: Platform engineering <platform@example.invalid>\n` +
    'Installed-Size: 40960\nSection: graphics\nPriority: optional\nDescription: the icons of the platform\'s desktop images\n';
  const entries: Buffer[] = [];
  for (let i = 0; i < files; i++) {
    entries.push(entry(`./usr/share/icons/acme/${48 + (i % 4) * 16}x${48 + (i % 4) * 16}/apps/icon-${String(i).padStart(5, '0')}.png`, Buffer.alloc(0)));
  }
  return ar([
    ['debian-binary', Buffer.from('2.0\n')],
    ['control.tar.gz', control(fields)],
    ['data.tar.gz', dataTar(entries)],
  ]);
}

/** A package whose data archive is gzip but no tar: stored, indexed and served, and not read; its scripts are, those of a removal alone. */
function brokenPackage(): Buffer {
  const { name, version } = brokenDeb;
  const fields =
    `Package: ${name}\nVersion: ${version}\nArchitecture: amd64\nMaintainer: Platform engineering <platform@example.invalid>\n` +
    'Section: admin\nPriority: optional\nDescription: the tools of the platform\'s first hosts\n';
  return ar([
    ['debian-binary', Buffer.from('2.0\n')],
    ['control.tar.gz', control(fields, agentScripts.slice(3))],
    ['data.tar.gz', gzipSync(Buffer.from('this is no tar archive\n'.repeat(40)))],
  ]);
}

/** The -dev package of the agent: a header file and its documentation directory a link to the agent's. */
function docLinkedPackage(): Buffer {
  const { name, version } = docLinkedDeb;
  const fields =
    `Package: ${name}\nSource: acme-observability (4.2.0-3)\nVersion: ${version}\nArchitecture: all\n` +
    'Maintainer: Platform engineering <platform@example.invalid>\nDepends: acme-observability-agent (= 4.2.0-3)\n' +
    'Section: devel\nPriority: optional\nDescription: the headers of the agent\'s plugin interface\n';
  return ar([
    ['debian-binary', Buffer.from('2.0\n')],
    ['control.tar.gz', control(fields)],
    [
      'data.tar.gz',
      dataTar([
        entry('./', Buffer.alloc(0)),
        entry('./usr/', Buffer.alloc(0)),
        entry('./usr/include/', Buffer.alloc(0)),
        entry('./usr/include/acme-agent-plugin.h', Buffer.from('/* the plugin interface */\n')),
        entry('./usr/share/', Buffer.alloc(0)),
        entry('./usr/share/doc/', Buffer.alloc(0)),
        entry(`./usr/share/doc/${name}`, Buffer.alloc(0), docsDeb.name),
      ]),
    ],
  ]);
}

/**
 * The package of "Used by": it depends on the agent and on a name the agent provides, and suggests a name the agent provides at 4.2.0,
 * asking for 5.0 or later, which "Used by" marks "other version" (Q-UI-1709). Its
 * relations are mixed (R-UI-221): the agent and acme-agent lie in its repository and link, log-shipper is only provided and
 * acme-log-shipper lies in another project's remote, so both stay text; one group has one alternative of each.
 */
function forwarderPackage(): Buffer {
  const { name, version } = forwarderDeb;
  const fields =
    `Package: ${name}\nVersion: ${version}\nArchitecture: all\nMaintainer: Platform engineering <platform@example.invalid>\n` +
    'Depends: acme-observability-agent (>= 4.2.0), log-shipper | acme-agent (>= 1.3.0-1)\nSuggests: acme-telemetry-agent (>= 5.0)\n' +
    'Breaks: acme-log-shipper (<< 3.0~)\n' +
    'Section: admin\nPriority: optional\nDescription: forwards the agent\'s logs to a second store\n';
  return ar([
    ['debian-binary', Buffer.from('2.0\n')],
    ['control.tar.gz', control(fields, forwarderScripts)],
    ['data.tar.gz', dataTar([entry('./', Buffer.alloc(0))])],
  ]);
}

async function until(seconds: number, what: string, ok: () => Promise<boolean>): Promise<void> {
  const deadline = Date.now() + seconds * 1000;
  while (!(await ok())) {
    if (Date.now() > deadline) throw new Error(`${what}: not within ${seconds} s`);
    await new Promise((r) => setTimeout(r, 1000));
  }
}

/** Uploads the six package files and waits until Quader read (or refused) each one's data archive. */
export async function seedDebDocs(ctx: APIRequestContext, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const uploads: [string, Buffer][] = [
    [`${docsDeb.name}_${docsDeb.version}_amd64.deb`, docsPackage('amd64')],
    [`${docsDeb.name}_${docsDeb.version}_arm64.deb`, docsPackage('arm64')],
    [`${manyFilesDeb.name}_${manyFilesDeb.version}_all.deb`, manyFilesPackage()],
    [`${brokenDeb.name}_${brokenDeb.version}_amd64.deb`, brokenPackage()],
    [`${forwarderDeb.name}_${forwarderDeb.version}_all.deb`, forwarderPackage()],
    [`${docLinkedDeb.name}_${docLinkedDeb.version}_all.deb`, docLinkedPackage()],
  ];
  for (const [file, data] of uploads) {
    const res = await patient(() =>
      ctx.put(`/api/deb/${otherProject}/${debPackage.repo}/upload/${file}?distribution=stable&component=main`, {
        data,
        headers: { ...auth, 'Content-Type': 'application/vnd.debian.binary-package' },
      }),
    );
    await expectStatus(res, [200, 201, 409], `deb upload ${file}`);
  }
  // Every file the screens show, each by its architecture: a contents read without one answers for the first architecture alone, so
  // the arm64 file of the agent (its architecture switch) and the forwarder (its "Used by") could still be pending at the capture.
  const files: [{ name: string; version: string }, string][] = [
    [docsDeb, 'amd64'],
    [docsDeb, 'arm64'],
    [manyFilesDeb, 'all'],
    [brokenDeb, 'amd64'],
    [forwarderDeb, 'all'],
    [docLinkedDeb, 'all'],
  ];
  for (const [p, arch] of files) {
    await until(120, `the contents of ${p.name} ${p.version} ${arch}`, async () => {
      const found = await ctx.get(`/api/v1/packages/lookup?format=deb&name=${p.name}`, { headers: auth });
      if (!found.ok()) return false;
      const id = ((await found.json()) as { id: string }).id;
      const res = await ctx.get(
        `/api/v1/packages/${id}/versions/${encodeURIComponent(p.version)}/contents?architecture=${arch}&limit=1`,
        { headers: auth },
      );
      if (!res.ok()) return false;
      const contents = (await res.json()) as { state: string; architecture: string };
      return contents.state !== 'pending' && contents.architecture === arch;
    });
  }
}

/**
 * The answers of a Debian version's page that are its normal state (R-DEB-039): the tab Changelog looks up the package the documentation
 * directory names, and a name no repository the reader may read holds answers 404, which leaves it text. The relations are one read of
 * the package list (R-UI-221), which answers 200.
 */
export const debRelationLookups = [
  {
    match: /^GET \/api\/v1\/packages\/lookup\?format=deb&name=[a-z0-9][a-z0-9.+-]* answered 404$/,
    why: 'the documentation directory names a package the reader may not read: its lookup answers 404 and the name stays text',
  },
];

/** Opens every script of Details (R-UI-221), each once the screen stands still: a script that opens moves the ones below it down (Q-UI-51540). */
export async function openScripts(page: Page): Promise<void> {
  const rows = page.locator('main quader-package-scripts quader-disclosure button.inline-toggle');
  for (const row of await rows.all()) {
    await settleAct(page);
    await row.click();
    await expect(row).toHaveAttribute('aria-expanded', 'true');
  }
}

/** Details with its maintainer scripts closed, then every one open, then a long one shown whole (R-DEB-3980). */
export async function* debScripts(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-package-scripts quader-disclosure').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await openScripts(page);
  yield 'scripts';
  const whole = page.locator('main quader-package-scripts .more button');
  if ((await whole.count()) > 0) {
    await whole.first().click();
    yield 'script-whole';
  }
}

/** A package file whose data archive is refused: the sentence of its changelog, then its scripts, which are read all the same. */
export async function* debRefused(page: Page): AsyncGenerator<string> {
  yield '';
  await page.goto(page.url().replace('tab=changelog', 'tab=details'));
  await expect(page.locator('main quader-package-scripts quader-disclosure').first()).toBeVisible();
  await openScripts(page);
  yield 'scripts';
}

/**
 * The states of the maintainer scripts no seeded file stays in (R-DEB-3980), answered in the browser: a file the reader has not read yet,
 * one whose control archive could not be read, and one with an entry that is no regular file beside an empty script.
 */
export async function* debScriptStates(page: Page): AsyncGenerator<string> {
  const states: readonly { name: string; scripts: Pick<Schema<'PackageVersionScripts'>, 'state' | 'items'>; shown: string }[] = [
    { name: 'pending', scripts: { state: 'pending', items: [] }, shown: 'quader-loading' },
    { name: 'unread', scripts: { state: 'unread', items: [] }, shown: 'p.note.warn' },
    {
      name: 'not-file',
      scripts: {
        state: 'read',
        items: [
          { name: 'config', interpreter: '', kind: 'not_file', size: 0, bidi: 0, controls: 0 },
          { name: 'postinst', interpreter: '', kind: 'text', size: 0, lines: 0, bidi: 0, controls: 0, text: '' },
        ],
      },
      shown: 'quader-disclosure',
    },
  ];
  let now = states[0]!;
  await page.route('**/api/v1/packages/*/versions/*/contents?**', (route) =>
    amend<'PackageVersionContents'>(route, ({ repository, architecture, architectures, ...rest }) => {
      const file = { repository, architecture, architectures };
      return now.scripts.state === 'pending' ? { state: 'pending', ...file } : { ...rest, ...file };
    }),
  );
  await page.route('**/api/v1/packages/*/versions/*/scripts', (route) => amend<'PackageVersionScripts'>(route, (file) => ({ ...file, ...now.scripts })));
  await page.route(/\/api\/v1\/packages\/[^/]+\/versions\/[^/?]+$/, (route) =>
    amend<'PackageVersion'>(route, (version) => {
      // The names stand in the metadata and in what the version runs once every file is read.
      const { maintainerScripts: _, ...metadata } = version.metadata ?? {};
      const { runs: __, ...rest } = version;
      if (now.scripts.state !== 'read') return { ...rest, metadata };
      const names = now.scripts.items.map((i) => i.name);
      const runs = names.length > 0 ? [{ kind: 'maintainer-scripts' as const, names }] : [];
      return { ...rest, runs, metadata: { ...metadata, maintainerScripts: names } };
    }),
  );
  for (now of states) {
    await page.reload();
    await expect(page.locator(`main quader-package-scripts ${now.shown}`).first()).toBeVisible();
    if (now.scripts.state === 'read') await openScripts(page);
    yield now.name;
  }
}
