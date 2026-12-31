import { Injectable, forwardRef, inject } from '@angular/core';
import { asFailure } from '../core/http/failure';
import { ApiError } from './problem';
import { encodePath } from './refs';
import { readTopEntry } from './tar-gz';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';

/*
 * The screens' upload of a Helm chart (formats/helm.md R-HELM-011, Q-HELM-36): the archive's deploy through /files/ at its canonical path,
 * `charts/<name>/<name>-<version>.tgz`, and a provenance file beside it at `<archive>.prov`.
 */

/** What an upload from the screen stored: the chart's name and version, and whether its provenance file was stored with it. */
export interface HelmPublished {
  readonly name: string;
  readonly version: string;
  readonly provenance: boolean;
  /** Why the provenance file sent with the archive is not stored; null when it is, when there was none and when its upload was cancelled. */
  readonly provenanceFailure: ApiError | null;
}

/** The name and the version a chart's Chart.yaml declares. */
export interface ChartIdentity {
  readonly name: string;
  readonly version: string;
}

/** A path for an archive the screen could not read: the server reads it and answers the path it belongs at, or why it is no chart. */
const UNREAD_PATH = 'chart.tgz';
/** The largest Chart.yaml the screen reads: the server's own bound refuses a larger one with its reason. */
const MAX_CHART_YAML = 1 << 20;

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpHelmApi) })
export abstract class HelmApi {
  /**
   * The screens' upload of a chart archive and optionally its provenance file (R-HELM-011): the name and the version of its Chart.yaml
   * address it at its canonical path; `POST …/upload-tokens` issues the caller's token of five minutes for this repository, and the archive
   * goes with it as the raw body to that path under the repository's `/files/` address (`publishPath`), where the server runs every check
   * of an upload. When the server answers `invalid_chart` with the path the archive belongs at (a Chart.yaml the screen read otherwise, or
   * could not read), the archive goes once more to that path. A provenance file goes after the stored archive, to `<archive>.prov`. The
   * token is revoked once the upload answered, and is never shown, logged, stored or put into an address. A refusal of the archive rejects
   * with the `ApiError` of the files API's problem; once the archive is stored the chart is published, and what became of its provenance
   * file is `provenance` with `provenanceFailure`.
   */
  abstract publish(ref: string, archive: Blob, provenance: Blob | null, options?: TransferOptions): Promise<HelmPublished>;

  /** Puts a provenance file beside a published chart's archive, with a token of its own; a refusal rejects as `publish`'s does. */
  abstract publishProvenance(ref: string, chart: ChartIdentity, file: Blob, options?: TransferOptions): Promise<void>;
}

@Injectable()
export class HttpHelmApi extends HelmApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, archive: Blob, provenance: Blob | null, options: TransferOptions = {}): Promise<HelmPublished> {
    const read = await readChartIdentity(archive);
    const first = read ? chartArchivePath(read.name, read.version) : UNREAD_PATH;
    return this.withToken(ref, async (send) => {
      let path = first;
      try {
        await send(path, archive, options);
      } catch (e) {
        const canonical = canonicalOf(e);
        if (canonical === null || canonical === path) throw e;
        path = canonical;
        await send(path, archive, options);
      }
      const stored = chartArchiveOf(path) ?? { name: read?.name ?? '', version: read?.version ?? '' };
      if (!provenance) return { ...stored, provenance: false, provenanceFailure: null };
      try {
        await send(`${path}.prov`, provenance, { signal: options.signal });
        return { ...stored, provenance: true, provenanceFailure: null };
      } catch (e) {
        return { ...stored, provenance: false, provenanceFailure: isAbort(e) ? null : asFailure(e) };
      }
    });
  }

  override async publishProvenance(ref: string, chart: ChartIdentity, file: Blob, options: TransferOptions = {}): Promise<void> {
    await this.withToken(ref, (send) => send(`${chartArchivePath(chart.name, chart.version)}.prov`, file, options));
  }

  /** Runs `act` with a sender to the paths of the repository's `/files/` address, by a token that lives as long as `act` runs. */
  private async withToken<T>(ref: string, act: (send: (path: string, body: Blob, options: TransferOptions) => Promise<unknown>) => Promise<T>): Promise<T> {
    const issued = await this.tokens.issue(ref);
    const headers = { 'Content-Type': 'application/octet-stream', Authorization: `Bearer ${issued.token}` };
    try {
      return await act((path, body, options) => this.transfer.sendForAnswer('PUT', `${issued.publishPath}${encodePath(path)}`, body, headers, options));
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/**
 * Reads the name and the version of a chart archive's Chart.yaml, as `helm package` writes the archive: a gzip stream of a tar archive
 * whose entries share the chart's directory. Only the two top-level keys are read, as plain or quoted scalars; `null` when the file is no
 * such archive or either key is missing.
 */
export async function readChartIdentity(file: Blob): Promise<ChartIdentity | null> {
  const bytes = await readTopEntry(file, 'Chart.yaml', MAX_CHART_YAML);
  if (!bytes) return null;
  const doc = new TextDecoder().decode(bytes);
  const name = topLevel(doc, 'name');
  const version = topLevel(doc, 'version');
  return name && version ? { name, version } : null;
}

/** The canonical path of a chart version's archive in a Helm repository: `charts/<name>/<name>-<version>.tgz`. */
export function chartArchivePath(name: string, version: string): string {
  return `charts/${name}/${name}-${version}.tgz`;
}

/** The name and the version of an archive's canonical path, `null` for a path of another shape. */
export function chartArchiveOf(path: string): ChartIdentity | null {
  const m = /^charts\/([^/]+)\/([^/]+)\.tgz$/.exec(path);
  if (!m) return null;
  const [, name, file] = m as unknown as [string, string, string];
  if (!file.startsWith(`${name}-`) || file.length === name.length + 1) return null;
  return { name, version: file.slice(name.length + 1) };
}

/** A top-level scalar of a YAML document: `key: value`, the value plain or in quotes, a comment after it dropped. */
function topLevel(doc: string, key: string): string | null {
  const m = new RegExp(`^${key}:[ \\t]*(.*)$`, 'm').exec(doc);
  if (!m) return null;
  let v = (m[1] ?? '').trim();
  if ((v.startsWith('"') && v.endsWith('"')) || (v.startsWith("'") && v.endsWith("'"))) {
    v = v.slice(1, -1);
  } else {
    v = v.replace(/\s+#.*$/, '').trim();
  }
  return v === '' ? null : v;
}

/** The transfer was stopped by its signal (`UploadTransfer`). */
export function isAbort(e: unknown): boolean {
  return e instanceof DOMException && e.name === 'AbortError';
}

/** The path an archive belongs at, as the server's `invalid_chart` names it; `null` for any other answer. */
function canonicalOf(e: unknown): string | null {
  if (!(e instanceof ApiError) || e.problem?.code !== 'invalid_chart') return null;
  const p = e.problem['canonicalPath'];
  return typeof p === 'string' && p !== '' ? p : null;
}
