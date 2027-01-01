import { DownloadRestartReason } from '../../api/upstream-downloads-api';
import { formatSize } from '../../features/packages/format-size';

/** What a running transfer that was cut before went on from: the bytes that were there when it was taken up again, or why it starts again. */
export interface Resumption {
  readonly resumedBytes: number;
  readonly restarted: DownloadRestartReason | null;
}

/**
 * What a transfer that was cut before does now (R-UI-300, storage.md R-STOR-118): "Continues at 12.5 GiB", or that it starts again and
 * why; null for one that was never cut.
 */
export function resumeText(p: Resumption): string | null {
  if (p.restarted !== null) return restartText(p.restarted);
  return p.resumedBytes > 0 ? $localize`:@@transfer.continues:Continues at ${formatSize(p.resumedBytes)}:bytes:` : null;
}

/**
 * What a running download that waits for its turn under the remote's pace says in place of its progress (R-UI-299, R-REPO-3270); null for
 * one that waits for none.
 */
export function turnText(p: { readonly waitsForTurnUntil: string | null }): string | null {
  return p.waitsForTurnUntil === null
    ? null
    : $localize`:@@transfer.waits-for-turn:Waits for its turn: the repository's settings limit how many requests a minute it sends its upstream.`;
}

/** That a cut transfer starts again from its first byte, and why. */
export function restartText(reason: DownloadRestartReason): string {
  switch (reason) {
    case 'range_ignored':
      return $localize`:@@transfer.restart.range-ignored:Started again from the first byte: the upstream did not answer the range`;
    case 'range_refused':
      return $localize`:@@transfer.restart.range-refused:Started again from the first byte: the upstream refused to send the rest`;
    case 'changed':
      return $localize`:@@transfer.restart.changed:Started again from the first byte: the file changed at the upstream`;
    case 'source_changed':
      return $localize`:@@transfer.restart.source-changed:Started again from the first byte: the repository's upstream or account changed`;
    case 'too_old':
      return $localize`:@@transfer.restart.too-old:Started again from the first byte: the part downloaded before had expired`;
  }
}
