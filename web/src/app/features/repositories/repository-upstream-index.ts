import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { IndexState, IndexStateApi } from '../../api/index-state-api';
import { FormatDescriptor } from '../../api/repositories-api';
import { ApiError } from '../../api/problem';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { TechnicalDetails } from '../../shared/technical-details';
import { TimePipe } from '../../shared/time-pipe';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, HashFact, fingerprintFact, keyIdFact } from '../../shared/ui/hash-details';
import { Loading } from '../../shared/ui/loading';
import { runtimeVerdict } from '../../shared/vulnerability/runtime-words';
import { endOfLifeColumn, unitName } from './repository-index-state';

/** The words of a remote repository's list of what it holds of its upstream's indexes (R-UI-291). */
export interface UpstreamWords {
  readonly intro: string;
  /** The heading of the first column. */
  readonly column: string;
  readonly caption: string;
  /** What a remote that has fetched no index yet says. */
  readonly empty: string;
  /** The hint of the closed section. */
  readonly hint: string;
  /** What the first read says while it runs. */
  readonly loading: string;
}

/**
 * The words of a format whose remotes name what they hold: Debian's suites (Q-DEB-30090) and RPM's folders of a tree (Q-RPM-27610); null
 * for every other format, whose remotes the page does not ask.
 */
export function upstreamWords(format: string | undefined): UpstreamWords | null {
  switch (format) {
    case 'deb':
      return {
        intro: $localize`:@@upstream-index.deb.intro:A suite whose release has reached its end of life gets no more security updates.`,
        column: $localize`:@@index-state.deb.col.unit:Suite`,
        caption: $localize`:@@upstream-index.deb.caption:Suites fetched from the upstream`,
        empty: $localize`:@@upstream-index.deb.empty:No suite has been fetched yet. A suite appears here after its first fetch.`,
        hint: $localize`:@@upstream-index.deb.hint:The suites fetched from the upstream, and the end of life of their releases.`,
        loading: $localize`:@@upstream-index.loading:Loading the suites.`,
      };
    case 'rpm':
      return {
        intro: $localize`:@@upstream-index.rpm.intro:RPM metadata has no expiry date. A folder whose revision stays old may come from a mirror that is no longer updated.`,
        column: $localize`:@@index-state.rpm.col.unit:Folder`,
        caption: $localize`:@@upstream-index.rpm.caption:Folders fetched from the upstream`,
        empty: $localize`:@@upstream-index.rpm.empty:No folder has been fetched yet. A folder appears here after its first fetch.`,
        hint: $localize`:@@upstream-index.rpm.hint:The folders fetched from the upstream, when each last changed, and why new metadata was refused.`,
        loading: $localize`:@@upstream-index.rpm.loading:Loading the folders.`,
      };
    default:
      return null;
  }
}

/** Why an RPM remote did not take the upstream's newer metadata of a folder, by the refusal's code (R-RPM-017). */
export function refusalText(code: string): string {
  return code === 'rpm_upstream_signature_invalid'
    ? $localize`:@@upstream-index.rpm.refused.signature:No upstream key of this repository verifies the newer metadata. If the vendor signs with a new key, add it to the upstream keys. Clients get the state stored before until then.`
    : $localize`:@@upstream-index.rpm.refused.unusable:The newer metadata cannot be used. Clients get the state stored before until the upstream corrects it.`;
}

/**
 * What a remote repository holds of its upstream's indexes (R-UI-291, R-API-090, Q-DEB-30090): each suite of a Debian remote with the
 * release its codename names and the server's verdict on its end of life (Q-VULN-340), the date the upstream gave its release file and
 * when Quader stored it; each folder of an RPM remote with its revision, when it last changed and, where the upstream's newer metadata
 * was refused, since when and why, the keys its signature names behind a button (R-UI-283) and the server's sentence under Technical
 * details (Q-RPM-27610); where the upstream went back to an older state, since when and from which time (Q-RPM-60590). The upstream builds and signs these indexes, so there is no state of a build. The list is read again by itself
 * (R-UI-213).
 */
@Component({
  selector: 'quader-repository-upstream-index',
  imports: [Loading, TimePipe, DataTable, ErrorNotice, HashDetails, TechnicalDetails],
  template: `
    @if (words(); as w) {
      <section class="index" aria-labelledby="upstream-index-heading">
        <h2 id="upstream-index-heading" class="visually-hidden">{{ w.caption }}</h2>
        <p class="hint">{{ w.intro }}</p>
        @if (failure(); as f) {
          <quader-error-notice [error]="f" (retry)="load()" />
        } @else if (state(); as s) {
          <quader-data-table [caption]="w.caption" [columns]="columns()" [empty]="units().length === 0" [emptyText]="w.empty" data-testid="upstream-index-table">
            @for (unit of units(); track unit.unit) {
              <tr>
                <th scope="row" [attr.translate]="unit.unit === '' ? null : 'no'">{{ name(unit) }}</th>
                @if (!rpm()) {
                  <td data-testid="upstream-index-release">
                    @if (unit.release; as r) {
                      <span translate="no">{{ r.name }}</span>:&ngsp;<span [class.ended]="r.state === 'end_of_life'">{{ verdict(r) }}</span>
                    } @else {
                      –
                    }
                  </td>
                }
                <td>
                  @if (unit.publishedAt; as at) {
                    <time [attr.datetime]="at">{{ at | time }}</time>
                  } @else if (unit.rpm?.revision; as revision) {
                    <span translate="no">{{ revision }}</span>
                  } @else {
                    –
                  }
                </td>
                <td>
                  <time [attr.datetime]="unit.storedAt">{{ unit.storedAt | time }}</time>
                </td>
                @if (rpm()) {
                  <td data-testid="upstream-index-state">
                    @if (unit.rpm?.refusal; as r) {
                      <span class="badge bad"
                        ><span class="material-icons inline" aria-hidden="true">error</span>
                        <ng-container i18n="@@upstream-index.state.refused">Update refused</ng-container></span
                      >
                      <p class="since">
                        <ng-container i18n="@@upstream-index.refused.since">Since</ng-container>&ngsp;<time [attr.datetime]="r.since">{{ r.since | time }}</time>
                      </p>
                      <p class="reason">
                        {{ reason(r.code) }}
                        @if (r.keys.length > 0) {
                          <quader-hash-details [hashes]="keys(r.keys)" [label]="keysLabel(unit)" />
                        }
                      </p>
                      <quader-technical-details [text]="r.detail" [code]="r.code" />
                    }
                    @if (unit.rpm?.wentBack; as w) {
                      <span class="badge warn" data-testid="upstream-index-went-back"
                        ><span class="material-icons inline" aria-hidden="true">history</span>
                        <ng-container i18n="@@upstream-index.state.went-back">Older than before</ng-container></span
                      >
                      <p class="since">
                        <ng-container i18n="@@upstream-index.refused.since">Since</ng-container>&ngsp;<time [attr.datetime]="w.since">{{ w.since | time }}</time>
                      </p>
                      <p class="reason" i18n="@@upstream-index.rpm.went-back">The upstream served metadata of <time [attr.datetime]="w.newest">{{ w.newest | time }}</time> before and went back to an older state, which clients get now. This happens when a mirror is behind or the vendor takes a release back. If it stays, check the upstream.</p>
                    }
                    @if (!unit.rpm?.refusal && !unit.rpm?.wentBack) {
                      <span class="badge ok"
                        ><span class="material-icons inline" aria-hidden="true">check_circle</span>
                        <ng-container i18n="@@upstream-index.state.accepted">Accepted</ng-container></span
                      >
                    }
                  </td>
                }
              </tr>
            }
          </quader-data-table>
        } @else {
          <quader-loading>{{ w.loading }}</quader-loading>
        }
      </section>
    }
  `,
  styles: `
    .index {
      margin-block-end: var(--quader-space-6);
    }
    .index > .hint {
      margin-block-end: var(--quader-space-3);
    }
    .ended {
      color: var(--quader-status-warn);
    }
    /* Muted size: the time does not wrap and stays on the line of its word in the narrow column. */
    .since {
      margin: var(--quader-space-1) 0 0;
      font-size: var(--quader-text-muted-size);
      color: var(--quader-text-muted);
    }
    .reason {
      margin: var(--quader-space-1) 0;
      max-width: 40rem;
      line-height: var(--quader-text-line);
    }
    /* The second state of a folder, below a refusal. */
    quader-technical-details + .badge {
      margin-block-start: var(--quader-space-3);
    }
  `,
})
export class RepositoryUpstreamIndex {
  private readonly api = inject(IndexStateApi);

  /** The qualified name `<project>/<key>` of the repository. */
  readonly key = input.required<string>();
  readonly format = input<FormatDescriptor | null>(null);

  protected readonly state = signal<IndexState | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly units = computed(() => this.state()?.upstream ?? []);
  protected readonly words = computed(() => upstreamWords(this.format()?.name));
  /** RPM's folders show their revision and whether the upstream's newest metadata was taken, Debian's suites their release. */
  protected readonly rpm = computed(() => this.format()?.name === 'rpm');
  protected readonly columns = computed(() => (this.rpm() ? this.rpmColumns() : this.debColumns()));
  private readonly rpmColumns = computed((): readonly TableColumn[] => [
    { id: 'unit', label: this.words()?.column ?? '' },
    {
      id: 'revision',
      label: $localize`:@@upstream-index.rpm.col.revision:Revision`,
      help: $localize`:@@upstream-index.rpm.help.revision:When the upstream wrote this metadata, or the name it gave the revision.`,
    },
    {
      id: 'stored-at',
      label: $localize`:@@upstream-index.rpm.col.changed:Last change`,
      help: $localize`:@@upstream-index.rpm.help.changed:When Quader stored this state. It stays while the upstream sends the same metadata, or newer metadata that is refused.`,
    },
    { id: 'state', label: $localize`:@@index-state.col.state:State` },
  ]);
  private readonly debColumns = computed((): readonly TableColumn[] => [
    { id: 'unit', label: this.words()?.column ?? '' },
    endOfLifeColumn(),
    {
      id: 'published-at',
      label: $localize`:@@index-state.col.published-at:Published`,
      help: $localize`:@@upstream-index.help.published:The date the upstream gave the suite's release file.`,
    },
    {
      id: 'stored-at',
      label: $localize`:@@upstream-index.col.stored:Stored`,
      help: $localize`:@@upstream-index.help.stored:When Quader stored this state of the suite.`,
    },
  ]);

  protected readonly name = unitName;
  protected readonly verdict = runtimeVerdict;
  protected readonly reason = refusalText;

  private generation = 0;

  constructor() {
    effect(() => {
      this.key();
      untracked(() => void this.load());
    });
    live({ reload: () => (this.state() === null ? Promise.resolve() : this.read(this.generation)), every: () => LIVE_SLOW_MS });
  }

  /** The keys a refused signature names: a fingerprint, or the 16 digits of a key ID where the signature names no fingerprint. */
  protected keys(keys: readonly string[]): readonly HashFact[] {
    return keys.map((k) => (k.length > 16 ? fingerprintFact(k) : keyIdFact(k)));
  }

  protected keysLabel(unit: { readonly unit: string }): string {
    return $localize`:@@upstream-index.rpm.refused.keys-of:Keys that signed the refused metadata of ${unitName(unit)}:unit:`;
  }

  /** Reads the list; a failure before stays until the answer, so its notice stays in place while it reads again (R-UI-216). */
  protected async load(): Promise<void> {
    const run = ++this.generation;
    try {
      await this.read(run);
    } catch (e) {
      if (run === this.generation) this.failure.set(asApiError(e));
    }
  }

  private async read(run: number): Promise<void> {
    const state = await this.api.state(this.key());
    if (run !== this.generation) return;
    this.state.set(state);
    this.failure.set(null);
  }
}
