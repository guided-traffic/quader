import { Page, expect } from '@playwright/test';
import { Schema, answer } from './answer';
import { at, bulksUrl, failure, listUrl, listed, readBy, row, rowUrl, rowsOfTab, whoReads, whole } from './downloads';
import { settleAct } from './settle';

/**
 * The tab Downloads of a NuGet remote whose files crossed limits of Quader's own (R-CUR-034, R-UI-299): an archive past the ratio, which
 * no setting raises; one past the entries, which an operator raises; a file above the repository's limit, above the installation's and
 * above the spool; a refusal that names no limit; an archive whose content Quader refuses; a file that is not read
 * in time; a document nested too deep; one with an entry that is too large; and a file whose reader would need too much memory. The rows are answered in the browser as the API answers them to the session's reader. Nothing is changed on the server.
 */

type Row = Schema<'RemoteDownload'>;
type Failure = Schema<'RemoteDownloadFailure'>;

const id = (n: number): string => `0193a1b2-0000-7000-8000-000000000e${String(n).padStart(2, '0')}`;
const priya = { id: '0193a1b2-0000-7000-8000-0000000000aa', name: 'Priya Raman' };
const MiB = 1 << 20;
const GiB = 1024 * MiB;

/** A failed row of the package: Quader's refusal of its file, not retried. `received` 0 is a file refused by its announced length. */
function refused(n: number, name: string, version: string, received: number, over: Partial<Failure>): Row {
  const file = `v3-flatcontainer/${name.toLowerCase()}/${version}/${name.toLowerCase()}.${version}.nupkg`;
  const address = `https://api.nuget.org/${file}`;
  return row({
    id: id(n), name, version, origin: 'person', startedBy: priya, state: 'failed', attempts: 1, files: 1, finishedAt: at(-3 * n),
    failure: failure({
      class: 'bound', step: 'parse', code: 'upstream_item_too_large', retry: { decision: 'none', reason: 'repeats', at: null }, file, address, status: 200,
      received: received || null, trace: '4bf92f3577b34da6a3ce929d0e0e4736', job: `0193a1b2-0000-7000-8000-00000000c0${String(n).padStart(2, '0')}`,
      exchanges: [{ role: 'file', method: 'GET', address, status: 200, contentType: 'application/octet-stream', received, expected: null, ms: 412, answeredHost: null }],
      earlier: [], at: at(-3 * n), ...over,
    }),
  });
}

function limitRows(): Row[] {
  return [
    refused(1, 'Contoso.Assets.Icons', '3.2.0', 1_310_720, {
      code: 'upstream_package_mismatch',
      bound: { key: 'archive_ratio', limit: 100, value: 101, raisedBy: 'nobody', setting: null },
      detail:
        'Quader does not take this: more than 100 times its packed size, and 64 MiB for the archive as a whole, that an archive or one file in it unpacks to. No setting raises this limit. ' +
        'The reader stood at the entry "content/icons/sprites.svg". Another attempt ends the same.',
    }),
    refused(2, 'Contoso.Localization.AllLanguages', '12.0.1', 48_234_496, {
      code: 'upstream_package_mismatch',
      bound: { key: 'archive_entries', limit: 65_535, value: 81_204, raisedBy: 'operator', setting: 'nuget.archive.max_entries' },
      detail: 'Quader does not take this: more than 65,535 entries of an archive. An operator can raise the limit as nuget.archive.max_entries. Another attempt ends the same.',
    }),
    refused(3, 'Contoso.Maps.OfflineTiles', '2026.12.1', 0, {
      step: 'body',
      bound: { key: 'repository_artifact_bytes', limit: 500 * MiB, value: 1_288_490_188, raisedBy: 'repository', setting: 'limits.maxArtifactBytes' },
      detail:
        'Quader does not take this: a file the repository limits is 1.2 GiB, more than the 500 MiB it reads. ' +
        "A Maintainer or Owner can raise the limit in the repository's settings (limits.maxArtifactBytes). Another attempt ends the same.",
    }),
    refused(4, 'Contoso.Speech.Models', '4.1.0', 0, {
      step: 'body',
      bound: { key: 'installation_artifact_bytes', limit: 10 * GiB, value: 12_455_405_158, raisedBy: 'repository', setting: 'limits.maxArtifactBytes' },
      detail:
        'Quader does not take this: a file this installation limits is 11.6 GiB, more than the 10 GiB it reads. ' +
        "A Maintainer or Owner can raise the limit in the repository's settings (limits.maxArtifactBytes). Another attempt ends the same.",
    }),
    refused(5, 'Contoso.Speech.Models.Large', '4.1.0', 0, {
      step: 'body',
      bound: { key: 'spool_bytes', limit: 20 * GiB, value: 27_917_287_424, raisedBy: 'operator', setting: 'storage.spool.max_bytes' },
      detail:
        'Quader does not take this: a file in the whole spool of a replica is 26 GiB, more than the 20 GiB it reads. ' +
        'An operator can raise the limit as storage.spool.max_bytes. Another attempt ends the same.',
    }),
    refused(6, 'Contoso.Reporting.Templates', '1.4.2', 7_340_032, {
      detail: 'Quader stopped the download at a bound of its own. Another attempt ends the same.',
    }),
    refused(7, 'Contoso.Tools.Installer', '0.9.0', 2_097_152, {
      class: 'content_refused',
      code: 'content_refused',
      detail: 'Quader does not accept what api.nuget.org sent for this file. The reason: its .nuspec is no valid XML document. Another attempt ends the same.',
    }),
    { ...refused(8, 'Contoso.Diagnostics.Symbols', '7.0.3', 96_468_992, {
      code: 'upstream_package_mismatch',
      bound: { key: 'read_seconds', limit: 30, value: 30, raisedBy: 'nobody', setting: null },
      attempt: 5,
      retry: { decision: 'none', reason: 'attempts_spent', at: null },
      detail: 'Quader did not finish reading the file within 30 s, so nothing was stored. No setting raises this limit; another attempt reads it again.',
    }), attempts: 5 },
    refused(9, 'Contoso.Telemetry.Schema', '5.0.0', 184_320, {
      bound: { key: 'upstream_document_depth', limit: 64, value: 65, raisedBy: 'nobody', setting: null },
      detail: 'Quader does not take this: 65 nested levels in one document of the upstream, more than the 64 it reads. No setting raises this limit. Another attempt ends the same.',
    }),
    refused(10, 'Contoso.Payments.Client', '8.3.0', 31_457_280, {
      bound: { key: 'upstream_entry_bytes', limit: 16 * MiB, value: 20 * MiB, raisedBy: 'nobody', setting: null },
      detail: 'Quader does not take this: one entry of a document of the upstream is 20 MiB, more than the 16 MiB it reads. No setting raises this limit. Another attempt ends the same.',
    }),
    refused(11, 'Contoso.Fonts.Variable', '2.6.0', 9_437_184, {
      bound: { key: 'decoder_window_bytes', limit: 64 * MiB, value: 512 * MiB, raisedBy: 'nobody', setting: null },
      detail: 'Quader does not take this: the memory a compressed file asks its reader for is 512 MiB, more than the 64 MiB it reads. No setting raises this limit. Another attempt ends the same.',
    }),
  ];
}

const opener = (n: number) => `main quader-remote-downloads button[aria-controls="dl-${id(n)}"]`;

/** The queue with each refusal's sentence, then the refusals opened two at a time to their stages. */
export async function* downloadsLimitsWalk(p: Page): AsyncGenerator<string> {
  await expect(p.locator('main quader-remote-downloads [data-testid="download-rows"]')).toBeVisible();
  const who = await whoReads(p, 'nuget.org');
  const rows = limitRows();
  await p.route(listUrl, (route) =>
    route.request().method() === 'GET'
      ? answer<'RemoteDownloadPage'>(route, {
          items: rows.map(listed).map((r) => readBy(r, who)),
          nextCursor: null,
          counts: { waiting: 0, running: 0, failed: rows.length, done: 0 },
          limit: null,
        })
      : route.fallback(),
  );
  await p.route(rowUrl, (route) => {
    const r = rows.find((x) => x.id === new URL(route.request().url()).pathname.split('/').at(-1));
    return r && route.request().method() === 'GET' ? answer<'RemoteDownload'>(route, readBy(whole(r), who)) : route.fallback();
  });
  await p.route(bulksUrl, (route) => answer<'RemoteDownloadBulkPage'>(route, { items: [], nextCursor: null }));
  await p.reload();
  await expect(p.locator(rowsOfTab)).toHaveCount(rows.length);
  yield 'queue';
  // Each row that opens or closes moves the rows under it: every press waits for the fold before it (Q-UI-2584).
  const toggle = async (n: number): Promise<void> => {
    await p.locator(opener(n)).click();
    await settleAct(p);
  };
  for (const [name, a, b] of [['archive', 1, 2], ['size', 3, 5], ['unnamed', 6, 7], ['time', 1, 8], ['document', 9, 10], ['memory', 5, 11]] as const) {
    await toggle(a);
    await toggle(b);
    await expect(p.locator('main quader-remote-downloads .collapse-region.open [data-testid="download-stages"]')).toHaveCount(2);
    yield name;
    await toggle(a);
    await toggle(b);
  }
  await p.unroute(listUrl);
  await p.unroute(rowUrl);
  await p.unroute(bulksUrl);
}
