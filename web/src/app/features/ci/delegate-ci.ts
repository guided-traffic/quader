import { Component, LOCALE_ID, computed, effect, inject, signal, untracked } from '@angular/core';
import { CiApi, CiDelegation, CiProfile } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { SessionStore } from '../../core/session-store';
import { formatDuration } from '../../shared/access/duration';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Help } from '../../shared/ui/help';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { profileOf } from './ci-profiles';
import { DelegationPin, displayPins } from './delegation-words';
import { MappingList } from './mapping-list';

/** One delegation of the caller as the page shows it: read, failed, or still loading. */
interface DelegationCard {
  readonly issuer: string;
  readonly id: string;
  readonly value: CiDelegation | null;
  readonly error: ApiError | null;
}

/**
 * The delegate's CI mappings (R-UI-035, R-CI-023, Q-UI-1860): for each delegation whose delegate the caller is, through its user or one
 * of its groups (`ciDelegations` of `/authz/me`), what its mappings may pin and grant, and its mappings in the mapping list of
 * R-UI-035 over the delegation's tier, with **New mapping** and **Test with claims**. A delegate is no administrator: the page stands in
 * the main area under **Your work**, beside Projects and Repositories.
 */
@Component({
  selector: 'quader-delegate-ci',
  imports: [ErrorNotice, Help, Loading, MappingList, PageHeader],
  template: `
    <quader-page-header heading="CI mappings" i18n-heading="@@ci.delegate.heading" />
    <p i18n="@@ci.delegate.hint">
      An administrator lets you write the CI mappings of some repositories of a CI system. A mapping decides what a job of those repositories may do in Quader; yours add to the administrators' and never take anything away.
    </p>

    @if (cards().length === 0) {
      <p class="muted" i18n="@@ci.delegate.none">You write no CI mappings. An administrator of Quader delegates them.</p>
    }
    @for (c of cards(); track c.id) {
      <section class="card" [attr.aria-labelledby]="'ci-dg-' + c.id" data-testid="ci-delegation-card">
        <h2 [id]="'ci-dg-' + c.id" translate="no">{{ c.issuer }}</h2>
        @if (c.error; as e) {
          <quader-error-notice [error]="e" (retry)="load()" />
        } @else if (c.value; as d) {
          @if (d.description) {
            <p class="muted" translate="no">{{ d.description }}</p>
          }
          <dl class="bounds">
            <dt>
              <span class="help-anchor" i18n="@@ci.delegate.ids">CI repositories</span><quader-help [text]="idsHelp" [about]="idsName" />
            </dt>
            <dd translate="no">
              @for (pin of pinsOf(d); track pin.kind) {
                <div>{{ pin.claim }} {{ pin.ids.join(', ') }}</div>
              }
            </dd>
            <dt>
              <span class="help-anchor" i18n="@@ci.delegate.repositories">Repositories</span><quader-help [text]="repositoriesHelp" [about]="repositoriesName" />
            </dt>
            <dd translate="no">
              @for (r of d.allowedRepositories; track r) {
                <div>{{ r }}</div>
              }
            </dd>
            <dt i18n="@@ci.delegate.actions">Actions</dt>
            <dd translate="no">{{ d.allowedActions.join(', ') }}</dd>
            <dt i18n="@@ci.delegate.lifetime">Maximum token lifetime</dt>
            <dd>{{ lifetime(d) }}</dd>
          </dl>
          <h3 i18n="@@ci.delegate.mappings">Mappings</h3>
          <quader-ci-mapping-list [issuer]="c.issuer" [delegation]="c.id" [delegate]="true" />
        } @else {
          <quader-loading i18n="@@ci.delegate.loading">Loading the delegation.</quader-loading>
        }
      </section>
    }
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .bounds {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      gap: var(--quader-space-1) var(--quader-space-4);
      margin: 0 0 var(--quader-space-3);
    }
    .bounds dt {
      color: var(--quader-text-muted);
    }
    .bounds dd {
      margin: 0;
      overflow-wrap: anywhere;
    }
    h3 {
      margin: var(--quader-space-4) 0 var(--quader-space-2);
      font: var(--quader-type-title-small);
    }
    /* At 390 px the label stands over its value. */
    @media (max-width: 599.98px) {
      .bounds {
        grid-template-columns: minmax(0, 1fr);
      }
      .bounds dd {
        margin-block-end: var(--quader-space-2);
      }
    }
  `,
})
export class DelegateCi {
  private readonly api = inject(CiApi);
  private readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  private readonly read = signal<ReadonlyMap<string, { value: CiDelegation | null; error: ApiError | null }>>(new Map());
  private readonly profiles = signal<readonly CiProfile[]>([]);
  protected readonly cards = computed<readonly DelegationCard[]>(() =>
    this.session.ciDelegations().map((r) => ({ ...r, value: null, error: null, ...this.read().get(r.id) })),
  );

  protected readonly idsName = $localize`:@@ci.delegate.ids:CI repositories`;
  protected readonly idsHelp = $localize`:@@ci.delegate.ids-help:The IDs at the CI system a mapping of yours pins at the top of its condition: a repository, or every repository of a group.`;
  protected readonly repositoriesName = $localize`:@@ci.delegate.repositories:Repositories`;
  protected readonly repositoriesHelp = $localize`:@@ci.delegate.repositories-help:The repositories of Quader a mapping of yours may grant on, with these actions and no longer than this lifetime.`;

  constructor() {
    effect(() => {
      this.session.ciDelegations();
      untracked(() => void this.load());
    });
  }

  protected pinsOf(d: CiDelegation): readonly DelegationPin[] {
    return displayPins(d, profileOf(this.profiles(), d.issuerProfile.kind, d.issuerProfile.recipe), d.issuerProfile);
  }
  protected lifetime(d: CiDelegation): string {
    return d.maxTtlSeconds ? formatDuration(d.maxTtlSeconds, this.locale) : '–';
  }

  protected async load(): Promise<void> {
    this.profiles.set(await this.api.profiles().catch(() => []));
    const next = new Map<string, { value: CiDelegation | null; error: ApiError | null }>();
    await Promise.all(
      this.session.ciDelegations().map(async (r) => {
        try {
          next.set(r.id, { value: (await this.api.getDelegation(r.issuer, r.id)).value, error: null });
        } catch (e) {
          next.set(r.id, { value: null, error: asApiError(e) });
        }
      }),
    );
    this.read.set(next);
  }
}
