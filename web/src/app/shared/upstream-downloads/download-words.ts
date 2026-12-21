import { UpstreamDownload, UpstreamDownloadFinished, UpstreamDownloadOutcome } from '../../api/upstream-downloads-api';
import { failureSentence, queueOriginText } from '../../features/repositories/downloads/download-words';
import { ValueText } from '../value-list';
import { formatSize } from '../../features/packages/format-size';
import { elapsedText } from '../duration-text';
import { fileWords } from '../blob-name';

/*
 * The words of the downloads panel of the top bar (api-and-ui.md R-UI-210 to R-UI-212). A row is one download: the unit a person asked
 * for, an image with every file that belongs to it, a version's package, a queue row's run (operations-and-observability.md R-OPS-049);
 * its files are never listed. The queue's origins and a failure's sentence are the queue's own words (R-CUR-018, R-UI-299), so a row
 * reads the same here and on a repository's tab Downloads.
 */

/** A digest with its algorithm (`sha256:<hex>`): an image asked for by its digest, a file named by its digest. */
export function isDigest(value: string): boolean {
  return /^[a-z0-9]+:[0-9a-f]{32,}$/.test(value);
}

/** What a row names and the hash behind its checksums button. */
export interface DownloadSubject {
  /** What stands as the row's name: the package or image, else the file as a person knows it. */
  readonly name: string;
  /** What stands muted beside the name: the version or tag, "by digest", or nothing. */
  readonly detail: string;
  /** The digest the row was asked for by, or the file is named by, behind the button; null for none (R-UI-283). */
  readonly digest: string | null;
}

/**
 * What a row names (R-UI-211, R-UI-283): the name and the version, else the name alone (an image whose tag is not known yet), else the
 * first file of a download of no package by its name. A hash never names the row: an image asked for by its digest reads "by digest"
 * beside its name, a file named by its digest by the image it is part of ("Part of image web/app"); the digest stands behind the
 * row's checksums button.
 */
export function subjectOf(d: Pick<UpstreamDownload, 'name' | 'version' | 'path'>): DownloadSubject {
  if (d.name === '') {
    const last = d.path.split('/').filter((p) => p !== '').pop() ?? d.path;
    return { name: fileWords(d.path), detail: '', digest: isDigest(last) ? last : null };
  }
  if (isDigest(d.version)) return { name: d.name, detail: byDigest(), digest: d.version };
  return { name: d.name, detail: d.version, digest: null };
}

/** The words beside an image asked for by its digest, which names no tag. */
export function byDigest(): string {
  return $localize`:@@upstream-downloads.by-digest:by digest`;
}

/** The title of a row's subject: the name with the whole version, the file's path where no digest names it, the row's words else. */
export function subjectTitle(d: Pick<UpstreamDownload, 'name' | 'version' | 'path'>): string {
  const s = subjectOf(d);
  if (s.digest !== null) return s.detail === '' ? s.name : `${s.name} ${s.detail}`;
  if (d.name === '') return d.path;
  return d.version === '' ? d.name : `${d.name} ${d.version}`;
}

/** The speed in the unit of the sizes per second (`12.3 MiB/s`); the en dash while the API has none yet (the first second). */
export function speedText(bytesPerSecond: number | null): string {
  return bytesPerSecond === null ? '–' : `${formatSize(bytesPerSecond)}/s`;
}

/** A running download's figures: "128.4 MiB of 286.9 MiB · 12.3 MiB/s · 42 s", without a total "128.4 MiB · 12.3 MiB/s · 42 s". */
export function runningFigures(d: { readonly bytes: number; readonly total: number | null; readonly bytesPerSecond: number | null; readonly elapsedSeconds: number }): readonly string[] {
  const size =
    d.total === null
      ? formatSize(d.bytes)
      : $localize`:@@upstream-downloads.of:${formatSize(d.bytes)}:bytes: of ${formatSize(d.total)}:total:`;
  return [size, speedText(d.bytesPerSecond), elapsedText(d.elapsedSeconds)];
}

/** A finished download's figures: "286.9 MiB · 1 min 12 s · 4.0 MiB/s"; no average below one second ("2.2 MiB · < 1 s"). */
export function finishedFigures(d: Pick<UpstreamDownloadFinished, 'bytes' | 'durationSeconds' | 'bytesPerSecond'>): readonly string[] {
  const parts = [formatSize(d.bytes), elapsedText(d.durationSeconds)];
  if (d.durationSeconds >= 1 && d.bytesPerSecond !== null) parts.push(speedText(d.bytesPerSecond));
  return parts;
}

/**
 * What caused a download, in words (R-UI-211): **Client · sam** or **Client**; for the queue the person who started the row, else
 * the queue's word for its origin; **Mirror pass**; **Vulnerability database**.
 */
export function originText(d: Pick<UpstreamDownload, 'origin' | 'queueOrigin' | 'by'>): string {
  switch (d.origin) {
    case 'client': {
      const client = queueOriginText('client');
      return d.by ? `${client} · ${d.by.name}` : client;
    }
    case 'queue':
      if (d.queueOrigin === 'person' || d.queueOrigin === null) return d.by?.name ?? queueOriginText('person');
      return queueOriginText(d.queueOrigin);
    case 'mirror':
      return $localize`:@@upstream-downloads.origin.mirror:Mirror pass`;
    case 'scanner_database':
      return $localize`:@@upstream-downloads.origin.scanner-database:Vulnerability database`;
  }
}

/** The badge of a finished download that did not complete (R-UI-212); null for one that completed. */
export interface OutcomeBadge {
  readonly tone: 'bad' | 'warn' | 'neutral';
  readonly icon: string | null;
  readonly text: string;
  readonly title: string | null;
}

/** The title of a failed download's badge: the failure's code and the file it failed at (R-UI-212), the code alone without one. */
function failureTitle(code: string, path: string | null | undefined): string {
  if (!path) return code;
  return $localize`:@@upstream-downloads.failed-file:${code}:code: at the file ${path}:path:`;
}

/** The badge of a finished download: a failed one says "Failed", and its sentence stands under it (`failureSentenceOf`). */
export function outcomeBadge(d: Pick<UpstreamDownloadFinished, 'outcome' | 'failure'>): OutcomeBadge | null {
  const outcome: UpstreamDownloadOutcome = d.outcome;
  switch (outcome) {
    case 'completed':
      return null;
    case 'failed':
      return {
        tone: 'bad',
        icon: 'error',
        text: $localize`:@@upstream-downloads.outcome.failed:Failed`,
        title: d.failure ? failureTitle(d.failure.code, d.failure.file) : null,
      };
    case 'cancelled':
      return { tone: 'neutral', icon: null, text: $localize`:@@upstream-downloads.outcome.cancelled:Cancelled`, title: null };
    case 'interrupted':
      return {
        tone: 'warn',
        icon: 'warning',
        text: $localize`:@@upstream-downloads.outcome.interrupted:Interrupted`,
        title: $localize`:@@upstream-downloads.outcome.interrupted-title:A replica stopped while this download ran.`,
      };
  }
}

/**
 * Why a finished download failed, in the sentence the repository's tab Downloads says of it (R-UI-299, Q-CUR-331): the list answers the
 * failure's facts in the queue's reader line, its host to who may read it and the preset's name or "the upstream" to anyone else
 * (Q-CUR-325); its stages, attempts and trace stand on the tab, where **Show in queue** opens its row. Null for a download that did
 * not fail or whose failure the list does not name.
 */
export function failureSentenceOf(d: Pick<UpstreamDownloadFinished, 'outcome' | 'failure'>): ValueText | null {
  return d.outcome === 'failed' && d.failure ? failureSentence(d.failure) : null;
}
