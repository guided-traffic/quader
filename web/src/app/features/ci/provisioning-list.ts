import { Component, computed, inject, signal } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { CiApi, CiIssuer, CiMapping, CiProfile } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { docHref } from '../../core/help-topics';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Needs } from '../../shared/access/needs';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { QuaderDialog } from '../../shared/ui/dialog';
import { PageHeader } from '../../shared/ui/page-header';
import { TimeAgo } from '../../shared/ui/time-ago';
import { factsOf } from './ci-profiles';
import { ProvisioningDialog, ProvisioningDialogData } from './provisioning-dialog';
import { choiceWords } from './provisioning-words';

/**
 * **Provisioning pipelines** (R-CI-040, R-UI-035), the owner's "Hierfür kann im Admin Panel eine Pipeline gewählt werden": the pipelines
 * whose CI token administers the installation's configuration when their job asks for `admin`. One row per choice with its pipeline (the
 * repository, the branch, the environment and the issuer), what it administers and its last exchange, read again while the page is seen
 * (R-UI-213); **Choose a pipeline** opens the dialog, whose pipeline comes from the picker; **Remove** asks first and says that the
 * choice's tokens end (Q-CI-128). A connect at the provider leaves the page and comes back with `?choose=<issuer>&connect=…`, which
 * opens the dialog again for that issuer.
 */
@Component({
  selector: 'quader-ci-provisioning-list',
  imports: [Busy, DataTable, ErrorNotice, Needs, PageHeader, TimeAgo],
  template: `
    <quader-page-header
      i18n-heading="@@ci.provisioning.heading"
      heading="Provisioning pipelines"
      [count]="loaded() ? choices().length : null"
      i18n-description="@@ci.provisioning.description"
      description="The pipelines whose CI token administers this installation when their job asks for admin."
    >
      <button
        actions
        class="btn btn-confirm"
        type="button"
        data-testid="provisioning-choose"
        [disabled]="!writable() || opening()"
        [quaderBusy]="opening()"
        aria-describedby="needs-ci-provisioning"
        (click)="choose(null, null)"
        i18n="@@ci.provisioning.choose"
      >
        Choose a pipeline
      </button>
    </quader-page-header>
    <div id="needs-ci-provisioning">
      <quader-needs capability="ci:write" />
      <quader-needs capability="roles:write" />
    </div>
    <p class="hint" data-testid="provisioning-may">
      <ng-container i18n="@@ci.provisioning.may"
        >Such a pipeline creates and changes projects, repositories, members, policies, CI mappings and settings. It never reads artifacts beyond
        what its choice reads, issues a token, binds a role or runs maintenance.</ng-container
      >&ngsp;<a [href]="manual" target="_blank" rel="noopener" i18n="@@ci.provisioning.manual">How a pipeline provisions Quader</a>
    </p>

    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    <quader-data-table
      [caption]="caption"
      [columns]="columns()"
      [loaded]="loaded()"
      [loading]="loading() && !error()"
      loadingText="Loading the provisioning pipelines."
      i18n-loadingText="@@ci.provisioning.loading"
      [empty]="choices().length === 0"
      i18n-emptyText="@@ci.provisioning.empty"
      emptyText="No pipeline provisions this installation."
    >
      @for (c of rows(); track c.mapping.issuer + '/' + c.mapping.name) {
        <tr>
          <th scope="row">
            <span class="name" translate="no">{{ c.words.pipeline }}</span>
            @if (!c.mapping.enabled) {
              &ngsp;<span class="badge"><span class="material-icons" aria-hidden="true">block</span><ng-container i18n="@@ci.provisioning.disabled">Disabled</ng-container></span>
            }
            <span class="secondary pins"
              ><span class="dot-separated">
                <span translate="no">{{ c.mapping.issuer }}</span>
                @if (c.words.branch; as b) {
                  <span><ng-container i18n="@@ci.provisioning.branch">branch</ng-container>&ngsp;<span translate="no">{{ b }}</span></span>
                }
                @if (c.words.environment; as env) {
                  <span><ng-container i18n="@@ci.provisioning.environment">environment</ng-container>&ngsp;<span translate="no">{{ env }}</span></span>
                }
              </span></span
            >
            @if (c.noEnvironment) {
              <span class="note-line" data-testid="provisioning-no-environment"
                ><span class="material-icons" aria-hidden="true">warning</span
                ><span i18n="@@ci.provisioning.no-environment">Every job of this branch provisions. Pin an environment to let only the deployment job do it.</span></span
              >
            }
          </th>
          <td class="scope wrap">
            @if (c.projects; as ps) {
              <!-- A project key is never broken at its hyphen: each stands whole, the list wraps after its commas. -->
              <ng-container i18n="@@ci.provisioning.projects">Projects</ng-container>&ngsp;@for (p of ps; track p; let last = $last) {
                <span class="key" translate="no">{{ p }}</span>{{ last ? '' : ', ' }}
              }
            } @else {
              <ng-container i18n="@@ci.provisioning.all">All configuration</ng-container>
            }
          </td>
          <td>
            @if (c.mapping.lastExchangeAt; as at) {
              <quader-time-ago [at]="at" absolute="title" />
            } @else {
              <span class="no-time muted" i18n="@@ci.provisioning.never">Never</span>
            }
          </td>
          @if (writable()) {
            <td class="actions">
              <button
                class="btn btn-tertiary"
                type="button"
                [disabled]="removing() === c.key"
                [quaderBusy]="removing() === c.key"
                (click)="remove(c.mapping)"
                ><ng-container i18n="@@ci.provisioning.remove">Remove</ng-container><span class="visually-hidden" translate="no">&ngsp;{{ c.words.pipeline }}</span></button
              >
            </td>
          }
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .hint {
      margin-block: 0 var(--quader-space-4);
      max-inline-size: var(--quader-settings-measure);
    }
    .name {
      overflow-wrap: anywhere;
    }
    .pins {
      display: block;
      font-weight: normal;
    }
    .note-line {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin-block-start: var(--quader-space-1);
      font-weight: normal;
      color: var(--quader-on-surface);
    }
    .note-line .material-icons {
      flex: none;
      color: var(--quader-status-warn);
    }
    td.scope .key {
      white-space: nowrap;
    }
  `,
})
export class ProvisioningList {
  private readonly api = inject(CiApi);
  private readonly dialog = inject(QuaderDialog);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);

  protected readonly choices = signal<readonly CiMapping[]>([]);
  private readonly issuers = signal<readonly CiIssuer[]>([]);
  private readonly profiles = signal<readonly CiProfile[]>([]);
  protected readonly loaded = signal(false);
  protected readonly loading = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  protected readonly removing = signal<string | null>(null);
  protected readonly opening = signal(false);

  /** A choice's writes declare `roles:write` and ask `ci:write` besides (R-CI-040): the role `admin` holds both. */
  protected readonly writable = computed(() => this.session.has('ci:write') && this.session.has('roles:write'));
  protected readonly manual = docHref('administer/provisioning-pipelines');
  protected readonly caption = $localize`:@@ci.provisioning.caption:Pipelines that provision this installation`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'pipeline', label: $localize`:@@ci.provisioning.col.pipeline:Pipeline`, width: '12rem', prefer: true },
    {
      id: 'scope',
      label: $localize`:@@ci.provisioning.col.scope:Administers`,
      width: '10rem',
      help: $localize`:@@ci.provisioning.col.scope-help:All configuration, or only the projects whose key matches; a choice of projects creates only such a project and changes no setting of the installation.`,
    },
    { id: 'last', label: $localize`:@@ci.provisioning.col.last:Last exchange` },
    ...(this.writable() ? [{ id: 'actions', label: $localize`:@@ci.provisioning.col.actions:Actions`, hideLabel: true }] : []),
  ]);

  /** The rows in words: the issuer's CI system decides which claim is the repository, the branch and the environment. */
  protected readonly rows = computed(() =>
    this.choices().map((m) => {
      const facts = factsOf(this.profiles(), this.issuers().find((i) => i.name === m.issuer) ?? null);
      const words = choiceWords(m, facts);
      const projects = m.provisioning?.projects ?? 'all';
      return {
        key: `${m.issuer}/${m.name}`,
        mapping: m,
        words,
        projects: projects === 'all' ? null : projects,
        // Only where the CI system names an environment (Q-CI-125): elsewhere there is none to pin.
        noEnvironment: facts.environment !== null && words.environment === null,
      };
    }),
  );

  constructor() {
    void this.load().then(() => this.returnFromConnect());
    // A pipeline's exchange changes its row's last exchange without the reader's act (R-UI-213).
    live({ reload: () => this.read(), every: () => LIVE_SLOW_MS });
  }

  /** The first read and Retry: says that it loads and what failed. */
  protected async load(): Promise<void> {
    this.loading.set(true);
    try {
      await this.read();
      this.error.set(null);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.loading.set(false);
    }
  }

  /** Reads the choices, and once the issuers and the CI systems' profiles that name a choice's claims; a failure is thrown. */
  private async read(): Promise<void> {
    const [choices, issuers, profiles] = await Promise.all([
      this.api.listProvisioning(),
      this.loaded() ? Promise.resolve(this.issuers()) : this.api.listIssuers(),
      this.loaded() ? Promise.resolve(this.profiles()) : this.api.profiles().catch(() => [] as readonly CiProfile[]),
    ]);
    this.issuers.set(issuers);
    this.profiles.set(profiles);
    this.choices.set(choices);
    this.loaded.set(true);
  }

  /** Back from a connect at the provider: the dialog opens again for the issuer, and the query of the bounce is removed. */
  private returnFromConnect(): void {
    const q = this.route.snapshot.queryParamMap;
    const issuer = q.get('choose');
    if (!issuer) return;
    void this.router.navigate([], { queryParams: { choose: null, connect: null, provider: null }, queryParamsHandling: 'merge', replaceUrl: true });
    if (this.writable()) void this.choose(issuer, q.get('connect'));
  }

  protected async choose(issuer: string | null, connect: string | null): Promise<void> {
    this.opening.set(true);
    let issuers: readonly CiIssuer[];
    try {
      // The issuers again: one may have got its picker since the page was read.
      issuers = await this.api.listIssuers();
      this.issuers.set(issuers);
    } catch (e) {
      this.error.set(asApiError(e));
      return;
    } finally {
      this.opening.set(false);
    }
    const data: ProvisioningDialogData = { issuers, profiles: this.profiles(), choices: this.choices(), issuer, connect };
    const ref = this.dialog.open<ProvisioningDialog, ProvisioningDialogData, boolean>(ProvisioningDialog, { data, width: '40rem', maxWidth: '40rem' });
    await firstValueFrom(ref.closed);
    // Whatever closed it (Done, Escape after a save with warnings, Cancel): the list reads again, in place.
    await this.read().catch((e: unknown) => this.error.set(asApiError(e)));
  }

  /** Asks first and says that the tokens end (Q-CI-128): the choice owns its tokens, and its end revokes them. */
  protected async remove(m: CiMapping): Promise<void> {
    const facts = factsOf(this.profiles(), this.issuers().find((i) => i.name === m.issuer) ?? null);
    const name = choiceWords(m, facts).pipeline;
    const answer = await this.confirmer.ask({
      title: $localize`:@@ci.provisioning.remove-title:Stop ${name}:pipeline: provisioning this installation?`,
      lines: [
        $localize`:@@ci.provisioning.remove-text:Its tokens end at once, also the token of a job that runs now. From then on its exchange that asks for admin is refused.`,
      ],
      confirmLabel: $localize`:@@ci.provisioning.remove-confirm:Remove`,
    });
    if (answer === null) return;
    const key = `${m.issuer}/${m.name}`;
    this.removing.set(key);
    try {
      await this.api.deleteProvisioning(m.issuer, m.name, `"${m.version}"`);
      this.choices.update((list) => list.filter((x) => x !== m));
      this.error.set(null);
      this.notifier.status($localize`:@@ci.provisioning.removed:${name}:pipeline: no longer provisions this installation.`);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.removing.set(null);
    }
  }
}
