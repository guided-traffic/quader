import { TimePipe } from '../../shared/time-pipe';
import { Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { IndexState, IndexStateApi, IndexUnit } from '../../api/index-state-api';
import { FormatDescriptor } from '../../api/repositories-api';
import { ApiError } from '../../api/problem';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Loading } from '../../shared/ui/loading';
import { HashDetails, HashFact, fingerprintFact } from '../../shared/ui/hash-details';
import { formatSize } from '../packages/format-size';
import { runtimeVerdict } from '../../shared/vulnerability/runtime-words';

/** The state is read again this often while a unit waits for its build (R-UI-291). */
export const INDEX_POLL_INTERVAL_MS = 3_000;

/** The words of a unit's state; the colour is a second signal, never the only one (R-UI-044). */
export function unitStateText(state: IndexUnit['state']): string {
  switch (state) {
    case 'current':
      return $localize`:@@index-state.state.current:Current`;
    case 'failed':
      return $localize`:@@index-state.state.failed:Failed`;
    default:
      return $localize`:@@index-state.state.pending:Waiting for a build`;
  }
}

/**
 * The words a format names its units with (R-UI-291): Debian's suites, apk's architecture directories; a format whose words the panel does not know yet names them
 * indexes.
 */
export interface UnitWords {
  /** The heading of the first column. */
  readonly column: string;
  readonly caption: string;
  /** What an index without units says. */
  readonly empty: string;
}

export function unitWords(format: string | undefined): UnitWords {
  switch (format) {
    case 'deb':
      return {
        column: $localize`:@@index-state.deb.col.unit:Suite`,
        caption: $localize`:@@index-state.deb.caption:Suites of this repository`,
        empty: $localize`:@@index-state.deb.empty:No suite has packages yet. A suite appears with the first package uploaded to it.`,
      };
    // An apk repository's unit is an architecture directory, `<path>/<arch>`, which holds both indexes (R-APK-009, Q-UI-2366).
    case 'apk':
      return {
        column: $localize`:@@index-state.apk.col.unit:Directory`,
        caption: $localize`:@@index-state.apk.caption:Architecture directories of this repository`,
        empty: $localize`:@@index-state.apk.empty:No directory has packages yet. A directory appears with the first package uploaded to it.`,
      };
    case 'rpm':
      return {
        column: $localize`:@@index-state.rpm.col.unit:Folder`,
        caption: $localize`:@@index-state.rpm.caption:Folders of this repository`,
        empty: $localize`:@@index-state.rpm.empty:No folder has packages yet. A folder appears with the first package uploaded to it.`,
      };
    default:
      return {
        column: $localize`:@@index-state.col.unit:Index`,
        caption: $localize`:@@index-state.caption:Indexes of this repository`,
        empty: $localize`:@@index-state.empty:Nothing is indexed yet. An index appears with the first package uploaded.`,
      };
  }
}

/** The name of a unit; an RPM repository's root at depth 0 has none and is the top level. */
export function unitName(unit: { readonly unit: string }): string {
  return unit.unit === '' ? $localize`:@@index-state.top-level:Top level` : unit.unit;
}

/**
 * Why the last build of a unit failed, in words (R-UI-291; Debian's member codes of R-DEB-016 and R-DEB-029). The API sends a code, with
 * the member's name behind a colon for the member codes of a virtual repository where the caller reads its configuration; a code the panel does not know is shown as it is.
 */
export function failureReasonText(reason: string): string {
  const at = reason.indexOf(':');
  const code = (at < 0 ? reason : reason.slice(0, at)).trim();
  const detail = at < 0 ? '' : reason.slice(at + 1).trim();
  switch (code) {
    case 'no_signing_key':
      return $localize`:@@index-state.reason.no-key:The repository has no primary signing key, so nothing can be signed. Reinstate a withheld key, or create a next key and promote it.`;
    case 'member_unverified':
      if (!detail) return $localize`:@@index-state.reason.unverified-unnamed:A member's release could not be verified against its upstream keys.`;
      return $localize`:@@index-state.reason.unverified:A member's release could not be verified against its upstream keys: ${detail}:member:.`;
    case 'member_expired':
      if (!detail) {
        return $localize`:@@index-state.reason.expired-unnamed:A member's release is past its Valid-Until. The build goes on once the member's upstream serves a newer release or the member accepts releases past their date.`;
      }
      return $localize`:@@index-state.reason.expired:A member's release is past its Valid-Until: ${detail}:member:. If its upstream is an archive that no longer changes, switch on “Accept releases past their Valid-Until” in the member's settings.`;
    case 'member_rollback': // refused by this repository's record or by the member's own floor: the help holds for both (Q-DEB-37510)
      if (!detail) {
        return $localize`:@@index-state.reason.rollback-unnamed:The upstream of a member serves a release older than one Quader already took from it. The build goes on once the upstream serves a newer release.`;
      }
      return $localize`:@@index-state.reason.rollback:The upstream of the member ${detail}:member: serves a release older than one Quader already took from it. The build goes on once the upstream serves a newer release. To accept the older one, take the member out and add it back; if the build fails again, use a new remote repository instead.`;
    // A member that failed the build (R-DEB-026, formats/rpm.md R-RPM-021), named to a caller who reads the configuration (R-API-090).
    case 'member_unavailable':
      if (detail) {
        return $localize`:@@index-state.reason.unavailable-member:The member ${detail}:member: could not be asked, and Quader holds no copy of its index. The next build tries again.`;
      }
      return $localize`:@@index-state.reason.unavailable:A remote member could not be asked, and Quader holds no copy of its index for this folder. The next build tries again.`;
    case 'member_invalid':
      if (detail) {
        return $localize`:@@index-state.reason.invalid-member:An index of the member ${detail}:member: could not be read. If it is a local member, rebuild its indexes, then those of this repository. If it is a remote one, the build goes on once its upstream changes.`;
      }
      return $localize`:@@index-state.reason.invalid:A member's index could not be read or does not match its checksums. The member's next change builds the folder again.`;
    case 'members_too_large':
      return membersTooLargeText(detail);
    // After a restore a local member's index waits for its build, and the merge with it (Q-ARCH-1534).
    case 'member_withheld':
      return detail
        ? $localize`:@@index-state.reason.withheld-member:After a restore the index of the member ${detail}:member: is built again first, then this one follows by itself. If it stays this way, that member's settings say why under Indexes.`
        : $localize`:@@index-state.reason.withheld:After a restore a member's index is built again first, then this one follows by itself. If it stays this way, that member's settings say why under Indexes.`;
    case 'key_too_young':
      return $localize`:@@index-state.reason.too-young:The primary signing key was created later than this server's clock says it is now. Check the server's clock.`;
    case 'deb_members_unreadable':
      return $localize`:@@index-state.reason.unreadable:A member of this virtual repository cannot be read with your permissions: ${detail}:member:.`;
    // A build that found too little temporary room on its replica (Q-REPO-190590).
    case 'spool_busy':
      return $localize`:@@index-state.reason.spool-busy:The server had no temporary room for the index while it was built. Quader tries again a few times. If it stays this way, rebuild the index when fewer uploads run; if that fails too, the index needs more temporary room than the server has, and an operator has to give it more (storage.spool.max_bytes and the volume behind it).`;
    case 'spool_too_small':
      return $localize`:@@index-state.reason.spool-too-small:A file of the index is larger than the server's whole temporary room, so it cannot be built. An operator has to raise storage.spool.max_bytes; then rebuild the index.`;
    // A build the object store is at fault for: its job waits and builds the index by itself (R-REPO-081, Q-STOR-15330).
    case 'store_full':
      return $localize`:@@index-state.reason.store-full:The object store is full, so the index cannot be written. It is built by itself once there is room.`;
    case 'store_unavailable':
      return $localize`:@@index-state.reason.store-unavailable:The object store does not answer. The index is built by itself once it does.`;
    default:
      return reason;
  }
}

/**
 * The words of an RPM folder whose members list more together than one folder holds (R-RPM-021, Q-RPM-114530). The detail is what passed
 * its bound with the bound in bytes, then the largest members with what each adds and the number of the others:
 * `rows 268435456, team-a 125829120, team-b 94371840, +3`. A detail that reads otherwise follows the sentence as it is.
 */
function membersTooLargeText(detail: string): string {
  const unnamed = $localize`:@@index-state.reason.too-large-unnamed:The members of this folder list more together than one folder holds. Take a member out of this repository, give the members different folders, or delete packages a member no longer needs.`;
  if (!detail) return unnamed;
  const [bound, ...entries] = detail.split(', ').map((e) => /^(\S+) (\d+)$/.exec(e) ?? /^()\+(\d+)$/.exec(e));
  const more = entries.at(-1)?.[1] === '' ? entries.pop() : undefined;
  if (!bound?.[1] || entries.length === 0 || entries.some((e) => !e?.[1])) return `${unnamed} (${detail})`;
  const size = formatSize(Number(bound[2]));
  const holds =
    bound[1] === 'rows'
      ? $localize`:@@index-state.reason.too-large-rows:package entries of ${size}:size:`
      : $localize`:@@index-state.reason.too-large-list:${size}:size: for one list of the index`;
  const members = entries.map((e) => `${e![1]} ${formatSize(Number(e![2]))}`);
  if (more) members.push($localize`:@@index-state.reason.too-large-more:${more[2]}:count:\u00a0more`);
  return $localize`:@@index-state.reason.too-large:The members of this folder list more together than one folder holds (${holds}:bound:). Largest first: ${members.join(', ')}:members:. Take a member out of this repository, give the members different folders, or delete packages a member no longer needs.`;
}

/** The column of a Debian suite's release and its end of life (Q-VULN-340), the same for a repository's own suites and a remote's. */
export function endOfLifeColumn(): TableColumn {
  return {
    id: 'end-of-life',
    label: $localize`:@@index-state.deb.col.end-of-life:End of life`,
    wrap: true,
    help: $localize`:@@index-state.deb.help.end-of-life:The release of Debian or Ubuntu whose codename the suite's name is, and whether it is still supported, by the data of endoflife.date. A dash: the name is no codename of a release.`,
  };
}

/** The changes a unit's published generation is behind by. */
export function behindBy(unit: IndexUnit): number {
  return Math.max(0, unit.changeSeq - unit.publishedSeq);
}

/**
 * The index of a local or virtual repository whose format builds one (R-UI-291, R-API-090, R-REPO-081): for each unit (a Debian suite,
 * an RPM root) its state in words, the change number an upload answered with, the number the published generation was built from, the
 * generation, when it was published, how many keys signed it with their fingerprints behind a button (R-UI-283) and, for a failed build,
 * the reason in words, plus the format's own facts of the unit: for a Debian suite the release its codename names with the server's verdict
 * on its end of life (Q-VULN-340). While a unit waits for its build the state is read again every few seconds; the polling ends when the
 * panel is left. The page shows it where `GET …/index` answers, so not for a virtual apk repository, which merges at each request and
 * keeps no index of its own (Q-REPO-682); the rebuild stands below it (`quader-index-rebuild`, Q-UI-2407).
 */
@Component({
  selector: 'quader-repository-index-state',
  imports: [Loading, TimePipe, DataTable, ErrorNotice, HashDetails],
  template: `
    <section class="index" aria-labelledby="index-state-heading">
      <h2 id="index-state-heading" class="visually-hidden" i18n="@@index-state.heading">Index state</h2>
      <p class="hint" i18n="@@index-state.intro">
        The indexes are built from the stored packages a moment after a change. A client that must see an upload at once waits for the
        change number the upload answered with.
      </p>

      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="load()" />
      } @else if (state(); as s) {
        <quader-data-table [caption]="words().caption" [columns]="columns()" [empty]="s.units.length === 0" [emptyText]="words().empty" data-testid="index-state-table">
          @for (unit of s.units; track unit.unit) {
            <tr [attr.data-state]="unit.state">
              <th scope="row" [attr.translate]="unit.unit === '' ? null : 'no'">{{ name(unit) }}</th>
              <td>
                <span class="badge" [class.ok]="unit.state === 'current'" [class.bad]="unit.state === 'failed'" [class.info]="unit.state === 'pending'">
                  <span class="material-icons inline" aria-hidden="true">{{ icon(unit) }}</span>
                  {{ stateText(unit.state) }}
                </span>
                @if (unit.state === 'failed' && unit.reason; as reason) {
                  <p class="reason" data-testid="index-state-reason">{{ reasonText(reason) }}</p>
                }
              </td>
              @if (debian()) {
                <!-- The release the suite's name names, with the server's verdict in the words of a version's runtime (Q-VULN-340, Q-UI-1850):
                     "Debian 11: end of life since 31.08.2026", the verdict in the warning's colour once the release has ended. -->
                <td data-testid="index-state-release">
                  @if (unit.deb?.release; as r) {
                    <span class="release"
                      ><span translate="no">{{ r.name }}</span>:&ngsp;<span [class.ended]="r.state === 'end_of_life'">{{ verdict(r) }}</span></span
                    >
                  } @else {
                    –
                  }
                </td>
              }
              @if (counted()) {
                <td class="num" data-testid="index-state-packages">{{ unit.apk?.packages ?? '–' }}</td>
              }
              <td class="num">{{ unit.changeSeq }}</td>
              <td class="num">
                {{ unit.publishedSeq }}
                @if (behind(unit) > 0) {
                  <span class="hint">(<ng-container i18n="@@index-state.behind">behind by</ng-container>&ngsp;{{ behind(unit) }})</span>
                }
              </td>
              <td class="num">{{ unit.generation }}</td>
              <td>
                @if (unit.publishedAt; as at) {
                  <time [attr.datetime]="at">{{ at | time }}</time>
                } @else {
                  –
                }
              </td>
              <!-- How many keys signed the published generation; their fingerprints behind the button (R-UI-283). -->
              <td data-testid="index-state-signed">
                @if (unit.signedBy?.length) {
                  <span class="signed"
                    >{{ signedText(unit) }}<quader-hash-details [hashes]="hashes(unit)" [label]="hashesLabel(unit)"
                  /></span>
                } @else {
                  –
                }
              </td>
            </tr>
          }
        </quader-data-table>

      } @else {
        <quader-loading i18n="@@index-state.loading">Loading the index state.</quader-loading>
      }
    </section>
  `,
  styles: `
    .index {
      margin-block-end: var(--quader-space-6);
    }
    /* The button follows the count on its line (R-UI-175). */
    .signed quader-hash-details {
      margin-inline-start: var(--quader-space-1);
    }
    .reason {
      margin: var(--quader-space-1) 0 0;
      max-width: 40rem;
      overflow-wrap: anywhere; /* a setting's key is wider than the card's column on a phone */
    }
    .ended {
      color: var(--quader-status-warn);
    }
  `,
})
export class RepositoryIndexState {
  private readonly api = inject(IndexStateApi);
  private readonly destroyed = inject(DestroyRef);

  /** The qualified name `<project>/<key>` of the repository. */
  readonly key = input.required<string>();
  /** The repository's format, whose words name the units and whose own facts get their columns. */
  readonly format = input<FormatDescriptor | null>(null);
  readonly intervalMs = input(INDEX_POLL_INTERVAL_MS);

  protected readonly state = signal<IndexState | null>(null);
  protected readonly failure = signal<ApiError | null>(null);

  protected readonly words = computed(() => unitWords(this.format()?.name));
  /** Debian's suites add the release their codename names. */
  protected readonly debian = computed(() => this.format()?.name === 'deb');
  /** Whether the units carry their package counts: apk's directories (Q-REPO-673). */
  protected readonly counted = computed(() => (this.state()?.units ?? []).some((u) => u.apk !== undefined));
  protected readonly columns = computed((): readonly TableColumn[] => [
    { id: 'unit', label: this.words().column },
    { id: 'state', label: $localize`:@@index-state.col.state:State` },
    ...(this.debian() ? [endOfLifeColumn()] : []),
    // The packages a unit holds, where the format counts them: apk's architecture directories (R-APK-022, Q-UI-2366).
    ...(this.counted() ? [{ id: 'packages', label: $localize`:@@index-state.col.packages:Packages`, numeric: true }] : []),
    {
      id: 'change',
      label: $localize`:@@index-state.col.change:Change number`,
      numeric: true,
      help: $localize`:@@index-state.help.change:The number an upload answered with. It rises with every change of the index's packages.`,
    },
    {
      id: 'published',
      label: $localize`:@@index-state.col.published:Published number`,
      numeric: true,
      help: $localize`:@@index-state.help.published:The change number the published index was built from. It is current when it reaches the change number.`,
    },
    { id: 'generation', label: $localize`:@@index-state.col.generation:Generation`, numeric: true },
    { id: 'published-at', label: $localize`:@@index-state.col.published-at:Published` },
    {
      id: 'signed',
      label: $localize`:@@index-state.col.signed:Signed by`,
      help: $localize`:@@index-state.help.signed:The keys that signed the published index. Their fingerprints stand behind the button, to compare with the signing keys.`,
    },
  ]);

  protected readonly stateText = unitStateText;
  protected readonly name = unitName;
  protected readonly verdict = runtimeVerdict;
  protected readonly reasonText = failureReasonText;
  protected readonly behind = behindBy;
  protected readonly waiting = computed(() => (this.state()?.units ?? []).some((u) => u.state === 'pending'));

  private generation = 0;

  constructor() {
    this.destroyed.onDestroy(() => this.stop());
    effect(() => {
      this.key();
      untracked(() => this.load());
    });
    // Read again in place (R-UI-213): every few seconds while a unit waits for its build, every half minute after, so a push that
    // changes a unit shows without a reload. A failed read keeps the state shown.
    live({
      reload: async () => {
        if (this.state() === null) return;
        const run = this.generation;
        const state = await this.api.state(this.key());
        if (run !== this.generation) return;
        this.state.set(state);
        this.failure.set(null);
      },
      every: () => (this.waiting() ? this.intervalMs() : LIVE_SLOW_MS),
    });
  }

  /** "1 key", "2 keys": an index is signed by the primary key, and by the next key while one exists where the format co-signs (R-REPO-080). */
  protected signedText(unit: IndexUnit): string {
    const n = unit.signedBy?.length ?? 0;
    return n === 1 ? $localize`:@@index-state.signed.one:1\u00a0key` : $localize`:@@index-state.signed.other:${n}:count:\u00a0keys`;
  }

  protected hashes(unit: IndexUnit): readonly HashFact[] {
    return (unit.signedBy ?? []).map((f) => fingerprintFact(f));
  }

  protected hashesLabel(unit: IndexUnit): string {
    return $localize`:@@index-state.signed.fingerprints-of:Fingerprints of the keys that signed ${unitName(unit)}:unit:`;
  }

  protected icon(unit: IndexUnit): string {
    switch (unit.state) {
      case 'current':
        return 'check_circle';
      case 'failed':
        return 'error';
      default:
        return 'schedule';
    }
  }

  /** Reads the state again, as after a build the page saw end. */
  reload(): void {
    this.load();
  }

  /** Reads the state; a failure before stays until the answer, so its notice stays in place while it reads again (R-UI-216). */
  protected load(): void {
    this.stop();
    void this.poll(++this.generation);
  }

  private stop(): void {
    this.generation++;
  }

  private async poll(run: number): Promise<void> {
    try {
      const state = await this.api.state(this.key());
      if (run !== this.generation) return;
      this.state.set(state);
      this.failure.set(null);
    } catch (e) {
      if (run === this.generation) this.failure.set(asApiError(e));
    }
  }
}
