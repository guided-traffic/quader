import { Component, DestroyRef, ElementRef, afterNextRender, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { ApiError } from '../../api/problem';
import { splitRef } from '../../api/repositories-api';
import { SIGNATURE_BLOCK_KINDS, SignatureBlockKind, SignatureRelease, SignatureReleaseFilters, SignaturesApi } from '../../api/signatures-api';
import { LIVE_IDLE_MS, live } from '../../core/live-refresh';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { PagedResource, asApiError, valueOf } from '../../shared/paged-resource';
import { personName } from '../../shared/person-name';
import { GateActions } from '../../shared/signatures/gate-releases';
import { AgentForms, rowConfirmation } from '../../shared/agent-fill';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, checksumsOf, sha256Fact } from '../../shared/ui/hash-details';
import { Disclosure } from '../../shared/ui/disclosure';
import { FilterCategory, FilterPanel } from '../../shared/ui/filter-panel';
import { ListChip, ListHead } from '../../shared/ui/list-head';
import { TimeAgo } from '../../shared/ui/time-ago';
import { gateReasonWord, releaseArtifact } from '../../views/signatures/gate-words';
import { blockKindWords } from '../../views/signatures/signature-words';

/** One chip of a filter that is set, with the query change that removes it. */
interface Chip extends ListChip {
  readonly remove: Readonly<Record<string, string | null>>;
}

/** A choice of the filter by signer: a blocked signer or an anchor, as the query it sets. */
interface SignerChoice {
  readonly value: string;
  readonly label: string;
  readonly query: Readonly<Record<string, string | null>>;
}

/** The query that clears the filter by signer or anchor. */
const NO_SIGNER: Readonly<Record<string, null>> = { signerKind: null, signer: null, signerIssuer: null, anchor: null };

function sameQuery(a: Readonly<Record<string, string | null>>, b: Readonly<Record<string, string | null>>): boolean {
  return Object.keys(NO_SIGNER).every((k) => (a[k] ?? null) === (b[k] ?? null));
}

/**
 * The section **Releases** of the security dashboard's view **Signatures** (R-SIG-074, Q-SIG-424): every release of the repositories the
 * reader reads, the newest first, with the artifact as its pages name it, the repository, the release's reason (to a reader who is told
 * it) and the gate's reason at the release, who released it and when; **Withdraw release** for the holder of R-SIG-070's rights, which
 * asks first. The view's repository filter applies, and its own filter is a signer: a blocked signer or a trust anchor for a reader of
 * the settings, or the signer a block's dialog links with. Opened by such a link, the section opens itself.
 */
@Component({
  selector: 'quader-signature-releases',
  imports: [Busy, DataTable, Disclosure, ErrorNotice, FilterCategory, FilterPanel, HashDetails, ListHead, RouterLink, TimeAgo],
  template: `
    <quader-disclosure
      id="releases"
      class="releases"
      i18n-heading="@@sig.releases.heading"
      heading="Releases"
      [hint]="hint"
      [(expanded)]="open"
      data-testid="signature-releases-section"
    >
      @if (actionError(); as e) {
        <quader-error-notice [error]="e" />
      }
      <quader-list-head [chips]="chips()" (removeChip)="removeChip($event)" [(filtersOpen)]="panelOpen" [controls]="panel.panelId" />
      <quader-filter-panel #panel [(open)]="panelOpen" [activeCount]="chips().length" (apply)="submitFilters()" (clearAll)="clearFilters()" (dismissed)="restage()">
        <quader-filter-category i18n-label="@@malware.filter.repository" label="Repository">
          <select class="select-input" aria-label="Repository" i18n-aria-label="@@malware.filter.repository" (change)="stage('repository', $any($event.target).value)">
            <option value="" [selected]="!staged().repository" i18n="@@malware.filter.any-repository">Any repository</option>
            @for (r of repositories(); track r) {
              <option [value]="r" [selected]="staged().repository === r" translate="no">{{ r }}</option>
            }
          </select>
        </quader-filter-category>
        @if (signerChoices().length > 0) {
          <quader-filter-category i18n-label="@@sig.releases.filter.signer" label="Signer">
            <select class="select-input" aria-label="Signer" i18n-aria-label="@@sig.releases.filter.signer" (change)="stage('signer', $any($event.target).value)">
              <option value="" [selected]="!staged().signer" i18n="@@sig.releases.filter.any-signer">Any signer</option>
              @for (c of signerChoices(); track c.value) {
                <option [value]="c.value" [selected]="staged().signer === c.value" translate="no">{{ c.label }}</option>
              }
            </select>
          </quader-filter-category>
        }
      </quader-filter-panel>
      <quader-data-table
        [caption]="caption"
        [columns]="columns()"
        [loaded]="list.loaded()"
        [loading]="list.loading()"
        loadingText="Loading the releases."
        i18n-loadingText="@@sig.releases.loading"
        [error]="list.error()"
        [empty]="list.items().length === 0"
        [emptyText]="chips().length > 0 ? emptyFiltered : emptyText"
        [hasMore]="list.hasMore()"
        (more)="list.more()"
        (retry)="list.more()"
        data-testid="signature-releases"
      >
        @for (rel of list.items(); track rel.repository + ' ' + rel.sha256) {
          <tr>
            <th scope="row" class="wrap-name">
              <!-- The artifact by its name; its SHA-256 behind the button at the end of the name (R-UI-283, Q-UI-1959). -->
              <span class="release-name" translate="no">{{ artifact(rel) }}</span>&ngsp;<quader-hash-details
                [hashes]="[sha256(rel.sha256)]"
                [label]="checksums(rel)"
              />
            </th>
            <td class="release-repo"><a [routerLink]="repositoryLink(rel.repository)" translate="no">{{ rel.repository }}</a></td>
            <td class="release-why">
              @if (rel.reason) {
                <span translate="no">{{ rel.reason }}</span>
                <span class="secondary block"><ng-container i18n="@@sig.releases.refused-for">Refused for:</ng-container>&ngsp;{{ reasonWord(rel.refusedReason) }}</span>
              } @else {
                {{ reasonWord(rel.refusedReason) }}
              }
            </td>
            <td class="nowrap">
              <quader-time-ago [at]="rel.releasedAt" absolute="title" />
              <span class="secondary block" translate="no">{{ principal(rel.releasedBy) }}</span>
            </td>
            @if (canRelease()) {
              <td class="actions">
                <button class="btn btn-tertiary" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="withdraw(rel)">
                  {{ withdrawLabel }}<span class="visually-hidden" translate="no">&ngsp;{{ artifact(rel) }}, {{ rel.repository }}</span>
                </button>
              </td>
            }
          </tr>
        }
      </quader-data-table>
    </quader-disclosure>
  `,
  styles: `
    .releases {
      display: block;
      margin-block-start: var(--quader-space-6);
    }
    .release-name {
      font-weight: 600;
      overflow-wrap: anywhere;
    }
    .release-why {
      overflow-wrap: anywhere;
    }
    /* A repository's name breaks at its hyphens and slash where it must, not inside a word. */
    .release-repo {
      overflow-wrap: break-word;
    }
  `,
})
export class SignatureReleases {
  private readonly api = inject(SignaturesApi);
  private readonly router = inject(Router);
  private readonly actions = inject(GateActions);
  private readonly session = inject(SessionStore);

  /** The view's filters, bound by the router through the page: the repository the view shares, and a signer or an anchor. */
  readonly repository = input<string | undefined>();
  readonly signerKind = input<string | undefined>();
  readonly signer = input<string | undefined>();
  readonly signerIssuer = input<string | undefined>();
  readonly anchor = input<string | undefined>();
  /** The repositories the filter offers. */
  readonly repositories = input<readonly string[]>([]);

  protected readonly list = new PagedResource<SignatureRelease>((r) => r.repository + ' ' + r.sha256);
  protected readonly open = signal(false);
  protected readonly panelOpen = signal(false);
  protected readonly staged = signal<{ repository: string; signer: string }>({ repository: '', signer: '' });
  protected readonly busy = signal(false);
  protected readonly actionError = signal<ApiError | null>(null);
  protected readonly artifact = releaseArtifact;
  protected readonly sha256 = sha256Fact;

  protected checksums(rel: SignatureRelease): string {
    return checksumsOf(releaseArtifact(rel));
  }
  protected readonly reasonWord = gateReasonWord;
  protected readonly principal = personName;
  protected readonly canRelease = computed(() => this.actions.canRelease());

  protected readonly hint = $localize`:@@sig.releases.hint:Artifacts released for one repository, which it serves whatever their signatures say.`;
  protected readonly caption = $localize`:@@sig.releases.caption-all:Releases of the repositories`;
  protected readonly emptyText = $localize`:@@sig.releases.empty-all:No artifact is released.`;
  protected readonly emptyFiltered = $localize`:@@sig.releases.empty-filtered:No release matches the filters.`;
  protected readonly withdrawLabel = $localize`:@@sig.withdraw:Withdraw release`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'artifact', label: $localize`:@@sig.refusals.col.artifact:Artifact`, width: '14rem' },
    { id: 'repository', label: $localize`:@@sig.refusals.col.repository:Repository`, width: '13rem' },
    // A reader the releases' reasons are withheld from (Q-MAL-179) reads the gate's reason in their place, under its own title.
    this.list.items().some((r) => !r.reason)
      ? { id: 'reason', label: $localize`:@@sig.releases.col.refused-for:Refused for`, width: '16rem', prefer: true }
      : { id: 'reason', label: $localize`:@@sig.releases.col.reason:Reason of the release`, width: '16rem', prefer: true },
    { id: 'released', label: $localize`:@@sig.releases.col.released:Released` },
    ...(this.canRelease() ? [{ id: 'actions', label: $localize`:@@malware.col.actions:Actions`, hideLabel: true }] : []),
  ]);

  /** The filter as the API takes it. */
  protected readonly filters = computed<SignatureReleaseFilters>(() => {
    const anchor = Number(this.anchor());
    const kind = this.signerKind() as SignatureBlockKind | undefined;
    if (Number.isInteger(anchor) && anchor > 0) return { repository: this.repository() || undefined, anchor };
    if (kind && SIGNATURE_BLOCK_KINDS.includes(kind) && this.signer()) {
      return { repository: this.repository() || undefined, signerKind: kind, signer: this.signer(), signerIssuer: this.signerIssuer() || undefined };
    }
    return { repository: this.repository() || undefined };
  });

  /** The blocked signers and the installation's anchors a reader of the settings may filter by. */
  private readonly choices = resource({
    params: () => (this.open() && this.session.has('settings:read') ? true : undefined),
    loader: async () => {
      const [blocks, anchors] = await Promise.all([this.api.blocks().catch(() => []), this.api.anchors().catch(() => [])]);
      return { blocks, anchors };
    },
  });
  /** The signer the address names (a block's dialog links with one that is not blocked yet), as a choice. */
  private readonly linked = computed<SignerChoice | null>(() => {
    const f = this.filters();
    if (f.anchor !== undefined) return { value: `anchor:${f.anchor}`, label: `#${f.anchor}`, query: { ...NO_SIGNER, anchor: String(f.anchor) } };
    if (!f.signerKind || !f.signer) return null;
    return {
      value: `signer:${f.signerKind}:${f.signerIssuer ?? ''}:${f.signer}`,
      label: `${blockKindWords(f.signerKind)}: ${f.signer}`,
      query: { ...NO_SIGNER, signerKind: f.signerKind, signer: f.signer, signerIssuer: f.signerIssuer ?? null },
    };
  });
  /** The choice the filter in the address names: a loaded one that sets the same query, else the address's own. */
  private readonly chosen = computed(() => {
    const l = this.linked();
    return l ? (this.loadedChoices().find((c) => sameQuery(c.query, l.query)) ?? l) : null;
  });
  private readonly loadedChoices = computed<readonly SignerChoice[]>(() => {
    const c = valueOf(this.choices);
    if (!c) return [];
    return [
      ...c.blocks.map((b) => ({
        value: `block:${b.id}`,
        label: `${blockKindWords(b.kind)}: ${b.value}`,
        query: { ...NO_SIGNER, signerKind: b.kind, signer: b.value, signerIssuer: b.issuer ?? null },
      })),
      ...c.anchors.map((a) => ({ value: `anchor:${a.id}`, label: a.title, query: { ...NO_SIGNER, anchor: String(a.id) } })),
    ];
  });
  protected readonly signerChoices = computed<readonly SignerChoice[]>(() => {
    const loaded = this.loadedChoices();
    const chosen = this.chosen();
    return chosen && !loaded.includes(chosen) ? [...loaded, chosen] : loaded;
  });

  protected readonly chips = computed<readonly Chip[]>(() => {
    const f = this.filters();
    const out: Chip[] = [];
    if (f.repository) out.push({ key: 'repository', label: $localize`:@@malware.filter.repository:Repository`, value: f.repository, remove: { repository: null } });
    const chosen = this.chosen();
    if (chosen) out.push({ key: 'signer', label: $localize`:@@sig.releases.filter.signer:Signer`, value: chosen.label, remove: NO_SIGNER });
    return out;
  });

  constructor() {
    // A withdrawal is a row's own (R-AGENT-011): the assistant hears that each release has its button.
    inject(AgentForms).registerOpener('deleteSignatureRelease', () => rowConfirmation('release'), inject(DestroyRef));
    const host = inject<ElementRef<HTMLElement>>(ElementRef);
    const fragment = inject(ActivatedRoute).snapshot.fragment;
    effect(() => {
      const filters = this.filters();
      untracked(() => {
        this.restage();
        // A link with a signer (a block's dialog) or to the section opens it.
        if (filters.signer || filters.anchor !== undefined || fragment === 'releases') this.open.set(true);
        if (this.open()) void this.list.start(this.api.allReleases(filters));
      });
    });
    effect(() => {
      if (this.open() && !untracked(() => this.list.loaded() || this.list.loading())) {
        untracked(() => void this.list.start(this.api.allReleases(this.filters())));
      }
    });
    // A release granted or withdrawn on this page, or by anyone elsewhere, shows in place (R-UI-213).
    effect(() => {
      if (this.actions.changes() > 0 && untracked(() => this.open())) untracked(() => void this.list.refresh());
    });
    live({ reload: () => (this.open() ? this.list.refresh() : undefined), every: () => LIVE_IDLE_MS });
    afterNextRender(() => {
      if (fragment === 'releases') host.nativeElement.scrollIntoView({ block: 'start' });
    });
  }

  protected repositoryLink(qualified: string): string[] {
    const { project, key } = splitRef(qualified);
    return ['/projects', project, 'repositories', key];
  }

  protected restage(): void {
    this.staged.set({ repository: this.filters().repository ?? '', signer: this.chosen()?.value ?? '' });
  }

  protected stage(key: 'repository' | 'signer', value: string): void {
    this.staged.update((s) => ({ ...s, [key]: value }));
  }

  protected submitFilters(): void {
    const s = this.staged();
    this.navigate({ repository: s.repository || null, ...(this.signerChoices().find((c) => c.value === s.signer)?.query ?? NO_SIGNER) });
  }

  protected clearFilters(): void {
    this.navigate({ repository: null, ...NO_SIGNER });
  }

  protected removeChip(chip: ListChip): void {
    this.navigate({ ...(chip as Chip).remove });
  }

  private navigate(queryParams: Record<string, string | null>): void {
    void this.router.navigate([], { queryParams, queryParamsHandling: 'merge', preserveFragment: true });
  }

  protected async withdraw(rel: SignatureRelease): Promise<void> {
    this.busy.set(true);
    this.actionError.set(null);
    try {
      await this.actions.withdraw(rel.repository, rel.sha256, releaseArtifact(rel));
    } catch (e) {
      this.actionError.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
