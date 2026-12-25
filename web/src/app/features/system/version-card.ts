import { Component, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ReleaseCheck, SystemInfo } from '../../api/system-api';
import { HashDetails, HashFact, revisionFact } from '../../shared/ui/hash-details';
import { reasonText } from '../../shared/ui/connection-test-words';
import { Loading } from '../../shared/ui/loading';
import { TimePipe } from '../../shared/time-pipe';
import { EXTERNAL_REL } from '../packages/package-links';

/** Why a check failed, in the reader's words: the check's own reasons, else the connection's as a connection test says them (R-UI-288). */
export function releaseCheckReason(check: ReleaseCheck): string {
  switch (check.reason) {
    case 'http_status':
      return $localize`:@@dashboard.release.reason.status:The chart repository answered with the error ${String(check.httpStatus ?? '')}:status:.`;
    case 'too_large':
      return $localize`:@@dashboard.release.reason.too-large:The chart repository's index is larger than Quader reads.`;
    case 'unreadable':
      return $localize`:@@dashboard.release.reason.unreadable:The answer lists no released version of Quader.`;
    default:
      return reasonText(check.reason) ?? '';
  }
}

/** "The replicas run different versions: v0.399.10 on 2 replicas, v0.400.0 on 1 replica."; empty while they run one. */
export function mixedVersionsText(versions: Readonly<Record<string, number>>): string {
  const all = Object.entries(versions).sort(([a], [b]) => a.localeCompare(b, 'en', { numeric: true }));
  if (all.length < 2) return '';
  const parts = all.map(([v, n]) =>
    n === 1 ? $localize`:@@dashboard.release.mixed.one:${v}:version: on 1\u00a0replica` : $localize`:@@dashboard.release.mixed.more:${v}:version: on ${n}:count:\u00a0replicas`,
  );
  return $localize`:@@dashboard.release.mixed:The replicas run different versions: ${parts.join(', ')}:versions:.`;
}

/**
 * The card **Version** of the dashboard (R-OPS-1080, R-UI-038): the running version with the day it was built, the newest released one
 * with the day it was released, and one sentence on how the two stand or why nothing is known. The server looks once a day and stores
 * what it found; the card reads that and asks nobody outside. The dashboard reads it again with its other parts (R-UI-213).
 */
@Component({
  selector: 'quader-version-card',
  imports: [HashDetails, Loading, RouterLink, TimePipe],
  templateUrl: './version-card.html',
  styleUrl: './version-card.scss',
})
export class VersionCard {
  readonly info = input.required<SystemInfo>();
  /** The stored check; undefined before the first answer and after a read that failed. */
  readonly check = input<ReleaseCheck | undefined>(undefined);
  readonly loading = input(false);

  protected readonly externalRel = EXTERNAL_REL;
  protected readonly reason = releaseCheckReason;
  /** Of the replica that answered the check, so that the sentence speaks of the version beside it while replicas are being replaced. */
  protected readonly running = computed(() => {
    const c = this.check()?.running;
    const v = this.info().version;
    const built = c ? c.builtAt : v.buildTime;
    return {
      version: c?.version ?? v.version,
      builtAt: built !== null && !Number.isNaN(Date.parse(built)) ? built : null,
      revision: c?.revision ?? v.revision,
    };
  });
  protected readonly mixed = computed(() => mixedVersionsText(this.info().replicas.versions));

  /** The revision a build was made from, whole, behind the button beside its version (R-UI-283). */
  protected revision(value: string): HashFact {
    return revisionFact(value);
  }

  protected revisionOf(version: string): string {
    return $localize`:@@system.install.revision-of:Revision of Quader ${version}:version:`;
  }
}
