import { UpstreamDownload, UpstreamDownloadFinished, UpstreamDownloadOutcome } from '../../api/upstream-downloads-api';
import { failureSentence, queueOriginText } from '../../features/repositories/downloads/download-words';
import { ValueText } from '../value-list';
import { formatSize } from '../../features/packages/format-size';
import { buildLocale } from '../format-count';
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

/**
 * A number of a transfer as it stands (`text`) with what it is in a short sentence with its value (`tip`), its tooltip and its
 * accessible description (api-and-ui.md R-UI-300, Q-UI-2523).
 */
export interface Figure {
  readonly text: string;
  readonly tip: string;
}

/** What a running transfer reports: the bytes so far, the whole where it is known, the speed and the time since it began. */
export interface TransferProgress {
  readonly bytes: number;
  readonly total: number | null;
  readonly bytesPerSecond: number | null;
  readonly elapsedSeconds: number;
}

/** The share of the whole in the reader's language ("42%", German "42 %"), never 100 before the last byte. */
export function shareText(bytes: number, total: number, locale: string = buildLocale()): string {
  const ratio = total > 0 ? Math.min(Math.max(bytes / total, 0), 1) : 0;
  const shown = ratio < 1 ? Math.min(Math.floor(ratio * 100), 99) / 100 : 1;
  return new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 0 }).format(shown);
}

/** The time left at the current speed, in seconds; null without a whole, without a speed, or with nothing left. */
export function secondsLeft(p: TransferProgress): number | null {
  if (p.total === null || p.bytesPerSecond === null || p.bytesPerSecond <= 0 || p.bytes >= p.total) return null;
  return (p.total - p.bytes) / p.bytesPerSecond;
}

/**
 * A running transfer's figures (R-UI-211, R-CUR-018): the bytes ("128.4 MiB of 286.9 MiB", without a whole "128.4 MiB"), the speed, the
 * time since it began, and where the whole and the speed are known the time left ("about 2 min left"); each with its tooltip.
 */
export function runningFigures(p: TransferProgress): readonly Figure[] {
  const bytes = formatSize(p.bytes);
  const out: Figure[] = [];
  if (p.total === null) {
    out.push({ text: bytes, tip: $localize`:@@transfer.tip.bytes-so-far:Downloaded so far: ${bytes}:bytes:. The whole size is not known yet.` });
  } else {
    const total = formatSize(p.total);
    out.push({
      text: $localize`:@@upstream-downloads.of:${bytes}:bytes: of ${total}:total:`,
      tip: $localize`:@@transfer.tip.bytes-of:Downloaded so far: ${bytes}:bytes: of ${total}:total:`,
    });
  }
  const speed = speedText(p.bytesPerSecond);
  out.push({
    text: speed,
    tip:
      p.bytesPerSecond === null
        ? $localize`:@@transfer.tip.speed-none:Current speed: not measured yet`
        : $localize`:@@transfer.tip.speed:Current speed: ${speed}:speed:`,
  });
  const elapsed = elapsedText(p.elapsedSeconds);
  out.push({ text: elapsed, tip: $localize`:@@transfer.tip.elapsed:Running for ${elapsed}:time:` });
  const left = secondsLeft(p);
  if (left !== null) {
    const time = elapsedText(Math.max(left, 1));
    out.push({
      text: $localize`:@@transfer.left:about ${time}:time: left`,
      tip: $localize`:@@transfer.tip.left:About ${time}:time: left at the current speed`,
    });
  }
  return out;
}

/** The bar's value in words and its tooltip (Q-UI-2522): "42% of 286.9 MiB"; without a whole the bytes so far. */
export function barText(p: Pick<TransferProgress, 'bytes' | 'total'>): string {
  if (p.total === null || p.total <= 0) {
    return $localize`:@@transfer.bar.unknown:${formatSize(p.bytes)}:bytes: so far; the whole size is not known yet`;
  }
  return $localize`:@@transfer.bar.share:${shareText(p.bytes, p.total)}:share: of ${formatSize(p.total)}:total:`;
}

/**
 * A finished download's figures, each with its tooltip: "286.9 MiB · 1 min 12 s · 4.0 MiB/s", the size, the duration and the average;
 * no average below one second ("2.2 MiB · < 1 s").
 */
export function finishedFigures(d: Pick<UpstreamDownloadFinished, 'bytes' | 'durationSeconds' | 'bytesPerSecond'>): readonly Figure[] {
  const size = formatSize(d.bytes);
  const took = elapsedText(d.durationSeconds);
  const parts: Figure[] = [
    { text: size, tip: $localize`:@@transfer.tip.downloaded:Downloaded: ${size}:bytes:` },
    { text: took, tip: $localize`:@@transfer.tip.took:Took ${took}:time:` },
  ];
  if (d.durationSeconds >= 1 && d.bytesPerSecond !== null) {
    const speed = speedText(d.bytesPerSecond);
    parts.push({ text: speed, tip: $localize`:@@transfer.tip.average:Average speed: ${speed}:speed:` });
  }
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
