import { Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { TabContent, TabGroup, TabPage } from '../../shared/ui/tabs';
import { Router } from '@angular/router';
import { CiApi, CiIssuer } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { asApiError } from '../../shared/paged-resource';
import { IssuanceList } from './issuance-list';
import { ciNewIssuerTitle } from './ci-system-names';
import { IssuerForm } from './issuer-form';
import { IssuerKeys } from './issuer-keys';
import { EveryJob } from './every-job';
import { MappingList } from './mapping-list';
import { DelegationList } from './delegation-list';
import { ErrorNotice } from '../../shared/error-notice';
import { Disclosure } from '../../shared/ui/disclosure';
import { PageHeader } from '../../shared/ui/page-header';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';
import { Unavailable } from '../../shared/ui/unavailable';
import { AgentForms, lacks, openWhen } from '../../shared/agent-fill';

/** The tabs of the issuer page, in this order; the query parameter `tab` names the open one. */
export const ISSUER_TABS = ['settings', 'keys', 'mappings', 'delegations', 'issuances'] as const;
export type IssuerTab = (typeof ISSUER_TABS)[number];

/**
 * One CI issuer (R-UI-035): its settings (an editor for an issuer that API created, read-only with the
 * configuration named as the source for one declared in the Helm values), its signing keys, its mappings
 * in evaluation order, the delegations of its mappings to users and groups (R-CI-023) and the tokens issued through it. The tab
 * shows in the address (`?tab=`), so a link
 * opens it. Deleting asks for the name and says what goes with the issuer.
 */
@Component({
  selector: 'quader-ci-issuer-detail',
  imports: [
    Loading,
    Busy,
    PageHeader,
    TabContent,
    TabGroup,
    TabPage,
    ErrorNotice,
    IssuanceList,
    IssuerForm,
    IssuerKeys,
    EveryJob,
    MappingList,
    DelegationList,
    Disclosure,
    Unavailable,
  ],
  template: `
    <quader-page-header [heading]="issuer()" [name]="true">
      <span meta class="badge" i18n="@@ci.issuer.heading">CI issuer</span>
    </quader-page-header>

    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    @if (current(); as i) {
      <p class="muted url" translate="no">{{ i.issuer }}</p>
      <quader-tab-group [selectedIndex]="index()" (selectedIndexChange)="select($event)">
        <quader-tab label="Settings" i18n-label="@@ci.issuer.tab.settings">
          <ng-template quaderTabContent>
            <div class="settings">
              <quader-ci-issuer-form [issuer]="i" [etag]="etag()" (saved)="saved($event.value, $event.etag)" />
              @if (session.has('ci:write')) {
                <quader-disclosure
                  i18n-heading="@@ci.issuer.advanced"
                  heading="Advanced"
                  i18n-hint="@@ci.issuer.advanced-hint"
                  hint="Delete this issuer."
                >
                  <p class="muted" i18n="@@ci.issuer.delete-note">Deleting the issuer revokes the tokens issued through it and deletes its mappings.</p>
                  <!-- Declared in the Helm configuration, Delete says why it cannot act (R-UI-270). -->
                  <button
                    class="btn btn-danger"
                    type="button"
                    [disabled]="busy()"
                    [quaderBusy]="busy()"
                    [quaderUnavailable]="deleteReason()"
                    (click)="remove()"
                    i18n="@@ci.issuer.delete"
                  >Delete issuer</button>
                </quader-disclosure>
              }
            </div>
          </ng-template>
        </quader-tab>
        <quader-tab label="Keys" i18n-label="@@ci.issuer.tab.keys">
          <ng-template quaderTabContent>
            <section aria-labelledby="ci-keys">
              <h2 id="ci-keys" i18n="@@ci.issuer.keys">Signing keys</h2>
              <quader-ci-issuer-keys [issuer]="i.name" />
            </section>
          </ng-template>
        </quader-tab>
        <quader-tab label="Mappings" i18n-label="@@ci.issuer.tab.mappings">
          <ng-template quaderTabContent>
            <!-- What every job of the issuer reads stands before the mappings: it adds to them and never shadows one (R-CI-039). -->
            <quader-ci-every-job [issuer]="i" />
            <section aria-labelledby="ci-mappings">
              <h2 id="ci-mappings" i18n="@@ci.issuer.mappings">Mappings</h2>
              <quader-ci-mapping-list [issuer]="i.name" />
            </section>
          </ng-template>
        </quader-tab>
        <quader-tab label="Delegations" i18n-label="@@ci.issuer.tab.delegations">
          <ng-template quaderTabContent>
            <section aria-labelledby="ci-delegations">
              <h2 id="ci-delegations" i18n="@@ci.issuer.delegations">Delegations</h2>
              <quader-ci-delegation-list [issuer]="i.name" [issuerFacts]="i" />
            </section>
          </ng-template>
        </quader-tab>
        <quader-tab label="Issuances" i18n-label="@@ci.issuer.tab.issuances">
          <ng-template quaderTabContent>
            <section aria-labelledby="ci-issuances">
              <h2 id="ci-issuances" i18n="@@ci.issuer.issuances">Issued tokens</h2>
              <quader-ci-issuance-list [issuer]="i.name" />
            </section>
          </ng-template>
        </quader-tab>
      </quader-tab-group>
    } @else if (!error()) {
      <quader-loading size="page" i18n="@@ci.issuer.loading">Loading the issuer.</quader-loading>
    }
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .settings {
      max-inline-size: var(--quader-settings-measure);
    }
    /* An issuer URL is one word as long as a Bitbucket workspace's: it breaks anywhere rather than widen the page at 390 px. */
    .url {
      overflow-wrap: anywhere;
    }
  `,
})
export class IssuerDetail {
  /** Route parameter `:issuer`. */
  readonly issuer = input.required<string>();
  /** Query parameter `tab`. */
  readonly tab = input<string | undefined>();

  private readonly api = inject(CiApi);
  private readonly router = inject(Router);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  protected readonly session = inject(SessionStore);

  protected readonly current = signal<CiIssuer | null>(null);
  protected readonly etag = signal('');
  protected readonly error = signal<ApiError | null>(null);
  protected readonly busy = signal(false);

  protected readonly index = computed(() => {
    const i = ISSUER_TABS.indexOf((this.tab() ?? 'mappings') as IssuerTab);
    return i < 0 ? 2 : i;
  });
  /** An issuer of the configuration is deletable only once it is no longer declared (R-CI-001): **Delete** says so (R-UI-270). */
  protected readonly deleteReason = computed(() => {
    const i = this.current();
    return i?.source === 'configuration' && !i.removedFromConfiguration
      ? $localize`:@@ci.issuer.delete.helm:Declared in config.ci.issuers of the Helm configuration: remove it there first, then delete it here.`
      : '';
  });

  constructor() {
    effect(() => {
      this.issuer();
      untracked(() => void this.load());
    });
    // The issuer's forms stand on their tabs, and its delete asks first (R-AGENT-011): an opener shows the tab, or asks.
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.registerOpener('replaceCiIssuer', openWhen(() => this.select(ISSUER_TABS.indexOf('settings'))), destroyed);
    forms.registerOpener('putCiEveryJob', openWhen(() => this.select(ISSUER_TABS.indexOf('mappings'))), destroyed);
    forms.registerOpener(
      'deleteCiIssuer',
      openWhen(
        () => this.remove(),
        () => (this.session.has('ci:write') ? this.deleteReason() || null : lacks('ci:write')),
      ),
      destroyed,
    );
  }

  protected async load(): Promise<void> {
    try {
      const loaded = await this.api.getIssuer(this.issuer());
      this.error.set(null);
      this.current.set(loaded.value);
      this.etag.set(loaded.etag);
    } catch (e) {
      this.current.set(null);
      this.error.set(asApiError(e));
    }
  }

  protected saved(value: CiIssuer, etag: string): void {
    this.current.set(value);
    this.etag.set(etag);
  }

  protected select(index: number): void {
    void this.router.navigate([], { queryParams: { tab: ISSUER_TABS[index] }, replaceUrl: true });
  }

  protected async remove(): Promise<void> {
    const i = this.current();
    if (!i) return;
    const count = i.mappingCount ?? 0;
    const answer = await this.confirmer.ask({
      agentForm: 'deleteCiIssuer',
      title: $localize`:@@ci.issuer.delete-title:Delete issuer ${i.name}:name:?`,
      lines: [
        $localize`:@@ci.issuer.delete-text:The tokens issued through this issuer are revoked at once and no job of the instance can exchange a token any more.`,
        ...(count === 1
          ? [$localize`:@@ci.issuer.delete-mappings-one:Its mapping and its principal are deleted with it.`]
          : count > 1
            ? [$localize`:@@ci.issuer.delete-mappings:Its ${count}:count:\u00a0mappings and their principals are deleted with it.`]
            : []),
      ],
      confirmLabel: $localize`:@@ci.issuer.delete-confirm:Delete issuer`,
      typeToConfirm: i.name,
    });
    if (answer === null) return;
    this.busy.set(true);
    try {
      await this.api.deleteIssuer(i.name, count > 0);
      this.notifier.status($localize`:@@ci.issuer.deleted:CI issuer deleted.`);
      await this.router.navigate(['/admin/ci']);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}

/** The form of a new issuer (R-UI-035): after the save the issuer's page opens. */
@Component({
  selector: 'quader-ci-issuer-create',
  imports: [PageHeader, IssuerForm],
  template: `
    <quader-page-header [heading]="heading()" />
    <div class="settings">
      <quader-ci-issuer-form (saved)="created($event.value.name)" (kindChange)="kind.set($event)" />
    </div>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .settings {
      max-inline-size: var(--quader-settings-measure);
    }
  `,
})
export class IssuerCreate {
  private readonly router = inject(Router);
  /** The CI system the form is for; the title names it (R-UI-035). */
  protected readonly kind = signal('gitlab');
  protected readonly heading = computed(() => ciNewIssuerTitle(this.kind()));

  protected created(name: string): void {
    void this.router.navigate(['/admin/ci', name], { queryParams: { tab: 'keys' } });
  }
}
