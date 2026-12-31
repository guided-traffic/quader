import { Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { CiApi, CiIssuerChoice, CiMapping, CiProfile } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { docHref } from '../../core/help-topics';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { AgentForms, openWhen, rowConfirmation } from '../../shared/agent-fill';
import { Confirm } from '../../shared/confirm-dialog';
import { CodeWindow } from '../../shared/code/code-window';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { QuaderDialog } from '../../shared/ui/dialog';
import { Loading } from '../../shared/ui/loading';
import { TimeAgo } from '../../shared/ui/time-ago';
import { factsOf } from './ci-profiles';
import { NoSnippet } from './no-snippet';
import { ProvisioningDialog, ProvisioningDialogData } from './provisioning-dialog';
import { jobOf, without } from './provisioning-list';
import { choiceWords } from './provisioning-words';

/**
 * **Pipelines that administer the project** (R-CI-041, R-UI-035, Q-UI-2088), a section of the project's CI page, never a step of a
 * creation flow: the pipelines an Owner chose whose CI token acts with that Owner's role in this project when their job asks for
 * `admin`. One row per choice with its pipeline (the repository, the branch, the environment and the issuer), who chose it, and its
 * last exchange, read again while the page is seen (R-UI-213). A choice whose Owner is no longer one says that it administers nothing
 * (Q-CI-141). **Choose a pipeline** is an Owner's (the server refuses anyone else); **Remove** asks first and says that the choice's
 * tokens end. A row's chevron opens the choice's job for its CI system (R-TFP-012) on the project's snippet route. A connect at the
 * provider comes back with `?choose=<issuer>&connect=…`, which opens the dialog again for that issuer.
 */
@Component({
  selector: 'quader-ci-project-provisioning',
  imports: [Busy, CodeWindow, DataTable, ErrorNotice, Loading, NoSnippet, TimeAgo],
  template: `
    <div class="section-head">
      <h2 id="ci-p-provisioning" i18n="@@ci.project-provisioning.heading">Pipelines that administer the project</h2>
      @if (canChoose()) {
        <button
          class="btn btn-default"
          type="button"
          data-testid="project-provisioning-choose"
          [disabled]="opening()"
          [quaderBusy]="opening()"
          (click)="choose(null, null)"
          i18n="@@ci.provisioning.choose"
        >
          Choose a pipeline
        </button>
      }
    </div>
    <p class="hint" data-testid="project-provisioning-may">
      <ng-container i18n="@@ci.project-provisioning.may"
        >Such a pipeline changes members, policies, repositories and CI mappings of this project with the role Owner of the user who chose
        it, while that user is an Owner. It never reaches another project or a setting of the installation.</ng-container
      >&ngsp;<a [href]="manual" target="_blank" rel="noopener" i18n="@@ci.project-provisioning.manual">How a pipeline administers a project</a>
    </p>

    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    <quader-data-table
      [caption]="caption"
      [columns]="columns()"
      [loaded]="loaded()"
      [loading]="loading() && !error()"
      loadingText="Loading the pipelines that administer the project."
      i18n-loadingText="@@ci.project-provisioning.loading"
      [empty]="choices().length === 0"
      i18n-emptyText="@@ci.project-provisioning.empty"
      emptyText="No pipeline administers this project."
    >
      @for (c of rows(); track c.key) {
        <tr>
          <th scope="row">
            <div class="name-cell">
              @if (c.job; as job) {
                <button
                  type="button"
                  class="btn btn-tertiary btn-icon on-line"
                  data-testid="project-provisioning-job-toggle"
                  [attr.aria-expanded]="isOpen(c.key)"
                  [attr.aria-controls]="job.id"
                  [attr.aria-label]="jobLabel(c.words.pipeline)"
                  [title]="jobLabel(c.words.pipeline)"
                  (click)="toggle(c.key, c.mapping.issuer, c.mapping.name, job.kind)"
                >
                  <span class="material-icons expand-chevron" aria-hidden="true">expand_more</span>
                </button>
              }
              <span class="name-text">
                <span class="name" translate="no">{{ c.words.pipeline }}</span>
                @if (!c.mapping.enabled) {
                  &ngsp;<span class="badge"
                    ><span class="material-icons" aria-hidden="true">block</span><ng-container i18n="@@ci.provisioning.disabled">Disabled</ng-container></span
                  >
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
                  <span class="note-line" data-testid="project-provisioning-no-environment"
                    ><span class="material-icons" aria-hidden="true">warning</span
                    ><span i18n="@@ci.project-provisioning.no-environment"
                      >Every job of this branch administers the project. Pin an environment to let only the deployment job do it.</span
                    ></span
                  >
                }
              </span>
            </div>
          </th>
          <td>
            <span translate="no">{{ c.chosenBy || unknownUser }}</span>
            @if (!c.owner) {
              <span class="note-line" data-testid="project-provisioning-not-owner"
                ><span class="material-icons" aria-hidden="true">warning</span
                ><span i18n="@@ci.project-provisioning.not-owner">No longer an Owner: the pipeline administers nothing until an Owner chooses it again.</span></span
              >
            }
          </td>
          <td>
            @if (c.mapping.lastExchangeAt; as at) {
              <quader-time-ago [at]="at" absolute="title" />
            } @else {
              <span class="no-time muted" i18n="@@ci.provisioning.never">Never</span>
            }
          </td>
          @if (canRemove()) {
            <td class="actions">
              <button class="btn btn-tertiary" type="button" [disabled]="removing() === c.key" [quaderBusy]="removing() === c.key" (click)="remove(c.mapping)"
                ><ng-container i18n="@@ci.provisioning.remove">Remove</ng-container><span class="visually-hidden" translate="no">&ngsp;{{ c.words.pipeline }}</span></button
              >
            </td>
          }
        </tr>
        @if (c.job; as job) {
          <tr class="expansion">
            <td [attr.colspan]="columns().length">
              <div [id]="job.id" class="collapse-region" [class.open]="isOpen(c.key)">
                <div>
                  @if (isOpen(c.key)) {
                    <div class="fold" data-testid="project-provisioning-job">
                      <p class="job-line">
                        <ng-container i18n="@@ci.provisioning.job-line"
                          >Add this job to <code translate="no">{{ job.file }}</code> of the repository with the Terraform files, and the
                          state's block from its comment to <span class="with-stop"><code translate="no">backend.tf</code>.</span></ng-container
                        >&ngsp;<a [href]="jobManual" target="_blank" rel="noopener" i18n="@@ci.provisioning.job-manual">What the job does</a>
                      </p>
                      @if (jobError(c.key); as e) {
                        <quader-no-snippet [error]="e" (retry)="readJob(c.key, c.mapping.issuer, c.mapping.name, job.kind)" />
                      } @else if (jobText(c.key); as text) {
                        <quader-code-window [content]="text" language="yaml" [fileName]="job.name" [copyLabel]="copyJob" />
                      } @else {
                        <quader-loading i18n="@@ci.provisioning.job-loading">Loading the pipeline's job.</quader-loading>
                      }
                    </div>
                  }
                </div>
              </div>
            </td>
          </tr>
        }
      }
    </quader-data-table>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .section-head {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: var(--quader-space-2);
    }
    .section-head h2 {
      margin: 0;
      font: var(--quader-type-title-medium);
    }
    .hint {
      margin-block: var(--quader-space-2) var(--quader-space-4);
      max-inline-size: var(--quader-settings-measure);
      color: var(--quader-text-muted);
    }
    .name {
      overflow-wrap: anywhere;
    }
    .name-cell {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    .name-cell > .btn {
      flex: none;
    }
    .name-text {
      min-inline-size: 0;
    }
    tr.expansion > td {
      padding: 0;
      border-block-end: 0;
    }
    .fold {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-3);
      padding: var(--quader-space-2) var(--quader-space-4) var(--quader-space-4);
    }
    .job-line {
      margin: 0;
      max-inline-size: var(--quader-settings-measure);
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
  `,
})
export class ProjectProvisioningList {
  /** The project whose choices the section lists. */
  readonly project = input.required<string>();

  private readonly api = inject(CiApi);
  private readonly dialog = inject(QuaderDialog);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);

  protected readonly choices = signal<readonly CiMapping[]>([]);
  private readonly issuers = signal<readonly CiIssuerChoice[]>([]);
  private readonly profiles = signal<readonly CiProfile[]>([]);
  protected readonly loaded = signal(false);
  protected readonly loading = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  protected readonly removing = signal<string | null>(null);
  protected readonly opening = signal(false);
  private readonly open = signal<ReadonlySet<string>>(new Set());
  private readonly jobs = signal<ReadonlyMap<string, string>>(new Map());
  private readonly jobErrors = signal<ReadonlyMap<string, ApiError>>(new Map());
  protected readonly copyJob = $localize`:@@ci.provisioning.job-copy:Copy the job`;
  protected readonly unknownUser = $localize`:@@ci.project-provisioning.unknown-user:A deleted user`;

  /** Only an Owner of the project chooses (Q-CI-141); an external user writes no mapping (Q-AUTHZ-428). */
  protected readonly canChoose = computed(() => this.session.isOwnerOf(this.project()) && !this.session.isExternal());
  /** An Owner of the project or a holder of ci:write removes a choice. */
  protected readonly canRemove = computed(() => (this.session.isOwnerOf(this.project()) || this.session.has('ci:write')) && !this.session.isExternal());
  protected readonly manual = docHref('administer/provisioning-pipelines', 'a-pipeline-for-one-project');
  protected readonly jobManual = docHref('administer/provisioning-pipelines', 'the-pipelines-job');
  protected readonly caption = $localize`:@@ci.project-provisioning.caption:Pipelines that administer this project`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'pipeline', label: $localize`:@@ci.provisioning.col.pipeline:Pipeline`, width: '14rem', prefer: true },
    {
      id: 'chosen-by',
      label: $localize`:@@ci.project-provisioning.col.chosen-by:Chosen by`,
      width: '10rem',
      help: $localize`:@@ci.project-provisioning.col.chosen-by-help:The pipeline acts with this user's role Owner, and only while the user is an Owner of the project.`,
    },
    { id: 'last', label: $localize`:@@ci.provisioning.col.last:Last exchange` },
    ...(this.canRemove() ? [{ id: 'actions', label: $localize`:@@ci.provisioning.col.actions:Actions`, hideLabel: true }] : []),
  ]);

  protected readonly rows = computed(() =>
    this.choices().map((m, index) => {
      const facts = factsOf(this.profiles(), this.issuers().find((i) => i.name === m.issuer) ?? null);
      const words = choiceWords(m, facts);
      const kind = facts.profile?.snippet ?? null;
      return {
        key: `${m.issuer}/${m.name}`,
        mapping: m,
        // The job where the issuer's CI system has a snippet; the route admits the project's Maintainers and Owners.
        job: kind ? jobOf(kind, index) : null,
        words,
        chosenBy: m.chosenBy?.name ?? '',
        owner: m.chosenBy?.owner ?? true,
        noEnvironment: facts.environment !== null && words.environment === null,
      };
    }),
  );

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.registerOpener('deleteProjectCiProvisioning', () => rowConfirmation('provisioning pipeline'), destroyed);
    forms.registerOpener(
      'putProjectCiProvisioning',
      openWhen(
        () => this.choose(null, null),
        () => (this.canChoose() ? null : 'Only an Owner of the project chooses its provisioning pipelines.'),
      ),
      destroyed,
    );
    effect(() => {
      this.project();
      untracked(() => void this.load().then(() => this.returnFromConnect()));
    });
    // A pipeline's exchange and a change of its Owner's role change a row without the reader's act (R-UI-213).
    live({ reload: () => this.read(), every: () => LIVE_SLOW_MS });
  }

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

  private async read(): Promise<void> {
    const project = this.project();
    const [choices, issuers, profiles] = await Promise.all([
      this.api.listProjectProvisioning(project),
      this.loaded() ? Promise.resolve(this.issuers()) : this.api.projectIssuers(project),
      this.loaded() ? Promise.resolve(this.profiles()) : this.api.profiles().catch(() => [] as readonly CiProfile[]),
    ]);
    this.issuers.set(issuers);
    this.profiles.set(profiles);
    this.choices.set(choices);
    this.loaded.set(true);
  }

  protected isOpen(key: string): boolean {
    return this.open().has(key);
  }
  protected jobText(key: string): string | null {
    return this.jobs().get(key) ?? null;
  }
  protected jobError(key: string): ApiError | null {
    return this.jobErrors().get(key) ?? null;
  }
  protected jobLabel(pipeline: string): string {
    return $localize`:@@ci.provisioning.job-of:Pipeline job of ${pipeline}:pipeline:`;
  }

  protected toggle(key: string, issuer: string, name: string, kind: string): void {
    const opening = !this.open().has(key);
    this.open.update((s) => {
      const next = new Set(s);
      if (!next.delete(key)) next.add(key);
      return next;
    });
    if (opening) void this.readJob(key, issuer, name, kind);
  }

  protected async readJob(key: string, issuer: string, name: string, kind: string): Promise<void> {
    this.jobErrors.update((m) => without(m, key));
    try {
      const text = await this.api.provisioningSnippet(issuer, name, kind, this.project());
      this.jobs.update((m) => new Map(m).set(key, text));
    } catch (e) {
      this.jobs.update((m) => without(m, key));
      this.jobErrors.update((m) => new Map(m).set(key, asApiError(e)));
    }
  }

  private returnFromConnect(): void {
    const q = this.route.snapshot.queryParamMap;
    const issuer = q.get('choose');
    if (!issuer) return;
    void this.router.navigate([], { queryParams: { choose: null, connect: null, provider: null }, queryParamsHandling: 'merge', replaceUrl: true });
    if (this.canChoose()) void this.choose(issuer, q.get('connect'));
  }

  protected async choose(issuer: string | null, connect: string | null): Promise<void> {
    const project = this.project();
    this.opening.set(true);
    let issuers: readonly CiIssuerChoice[];
    let mappings: readonly CiMapping[];
    try {
      // The issuers again, and the project's mappings, whose names and priorities a choice shares in the project's tier.
      [issuers, mappings] = await Promise.all([this.api.projectIssuers(project), this.api.listMappings('', project)]);
      this.issuers.set(issuers);
    } catch (e) {
      this.error.set(asApiError(e));
      return;
    } finally {
      this.opening.set(false);
    }
    const data: ProvisioningDialogData = { issuers, profiles: this.profiles(), choices: [...mappings, ...this.choices()], project, issuer, connect };
    const ref = this.dialog.open<ProvisioningDialog, ProvisioningDialogData, boolean>(ProvisioningDialog, { data, width: '40rem', maxWidth: '40rem' });
    await firstValueFrom(ref.closed);
    await this.read().catch((e: unknown) => this.error.set(asApiError(e)));
  }

  protected async remove(m: CiMapping): Promise<void> {
    const facts = factsOf(this.profiles(), this.issuers().find((i) => i.name === m.issuer) ?? null);
    const name = choiceWords(m, facts).pipeline;
    const project = this.project();
    const answer = await this.confirmer.ask({
      agentForm: 'deleteProjectCiProvisioning',
      title: $localize`:@@ci.project-provisioning.remove-title:Stop ${name}:pipeline: administering ${project}:project:?`,
      lines: [
        $localize`:@@ci.project-provisioning.remove-text:Its tokens end at once, also the token of a job that runs now. What it changed in the project stays.`,
      ],
      confirmLabel: $localize`:@@ci.provisioning.remove-confirm:Remove`,
    });
    if (answer === null) return;
    const key = `${m.issuer}/${m.name}`;
    this.removing.set(key);
    try {
      await this.api.deleteProjectProvisioning(project, m.issuer, m.name, `"${m.version}"`);
      this.choices.update((list) => list.filter((x) => x !== m));
      this.error.set(null);
      this.notifier.status($localize`:@@ci.project-provisioning.removed:The project ${project}:project: is no longer administered by ${name}:pipeline:.`);
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.removing.set(null);
    }
  }
}
