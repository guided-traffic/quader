import { Component, LOCALE_ID, computed, effect, inject, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { CiAccountsApi, CiProviderChoice, ConnectedAccount } from '../../api/ci-accounts-api';
import { CiApi, CiIssuer, CiIssuerChoice, CiMapping, CiPickCondition, CiProfile, CiWarning } from '../../api/ci-api';
import { collectAll } from '../../api/pagination';
import { ApiError } from '../../api/problem';
import { RepositoriesApi, refOf } from '../../api/repositories-api';
import { BrowserNavigation } from '../../core/browser-navigation';
import { Notifier } from '../../core/notifier';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { formatDuration } from '../../shared/access/duration';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill, text } from '../../shared/agent-fill-map';
import { providerName } from '../../shared/ci-account-words';
import { CiConnect } from '../../shared/ci-connect';
import { ErrorNotice } from '../../shared/error-notice';
import { problemsAt } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle, QuaderDialog } from '../../shared/ui/dialog';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { ConnectTokenDialog } from '../profile/connected-accounts-dialogs';
import { CiWarnings } from './ci-common';
import { nextPriority } from './ci-model';
import { factsOf } from './ci-profiles';
import { DELEGATION_DEFAULT_TTL } from './delegation-form';
import { PickerData, PipelinePicker, bitbucketWorkspace } from './pipeline-picker';
import { ChoiceWords, choiceWords, provisioningInput, suggestedName } from './provisioning-words';

/**
 * What the dialog opens with: the issuers, the CI systems' profiles and the choices there are, read by the list. With a project the
 * choice is that project's (R-CI-041): the issuers are those available to projects, and `choices` holds every mapping of the
 * project's tier, whose names and priorities the choice shares.
 */
export interface ProvisioningDialogData {
  readonly issuers: readonly (CiIssuer | CiIssuerChoice)[];
  readonly profiles: readonly CiProfile[];
  readonly choices: readonly CiMapping[];
  /** The project the choice administers; null for the installation's choice. */
  readonly project: string | null;
  /** The issuer to start with: the one a connect at its provider came back for, null otherwise. */
  readonly issuer: string | null;
  /** The outcome of that connect (`connected`, `denied`, `failed`): connected opens the picker at once, another is said once. */
  readonly connect: string | null;
}

/** The lines of a text area or a list typed with commas, blanks dropped. */
function entries(text: string): string[] {
  return text
    .split(/[\n,]/)
    .map((l) => l.trim())
    .filter((l) => l !== '');
}

/**
 * **Choose a provisioning pipeline** (R-CI-040, R-UI-035): the CI issuer, the pipeline picked at its provider (R-CI-038, never typed)
 * and what it administers, **All configuration** in the field. Its name, what it also reads (the installation's Terraform
 * repositories), the token's lifetime and a description are behind **More settings** (Q-CI-136, Q-CI-137). A save whose answer
 * carries a warning keeps the dialog open with it (Q-UI-1913); **Done** closes it. For a project (R-CI-041, Q-UI-2088) the dialog has
 * no choice of what it administers: one line says that the pipeline administers the project with the Owner's role while the Owner
 * is one, and what it also reads starts with the project's Terraform repositories.
 */
@Component({
  selector: 'quader-ci-provisioning-dialog',
  imports: [AgentMark, Busy, CiWarnings, DialogClose, DialogTitle, Disclosure, ErrorNotice, Loading, RouterLink, SelectField, TextField],
  template: `
    <h2 quaderDialogTitle data-agent-form="putCiProvisioning putProjectCiProvisioning" i18n="@@ci.provisioning.dialog.title">Choose a provisioning pipeline</h2>
    @if (saved(); as s) {
      <div class="dialog-body">
        <p data-testid="provisioning-saved">{{ savedText(s.words) }}</p>
        <quader-ci-warnings [warnings]="s.warnings" />
      </div>
      <div class="dialog-actions">
        <button class="btn btn-confirm" type="button" (click)="close(true)" i18n="@@ci.provisioning.dialog.done">Done</button>
      </div>
    } @else {
      <form data-agent-form="putCiProvisioning putProjectCiProvisioning" (submit)="save($event)" novalidate>
        <div class="dialog-body">
          @if (otherError(); as e) {
            <quader-error-notice [error]="e" />
          }
          @if (connectNote(); as note) {
            <p class="note-line" role="status"><span class="material-icons" aria-hidden="true">warning</span><span>{{ note }}</span></p>
          }
          @if (issuers.length === 0) {
            <p data-testid="provisioning-no-issuer">
              @if (project) {
                <ng-container i18n="@@ci.provisioning.dialog.no-project-issuer"
                  >A pipeline is chosen among the jobs of a CI issuer, and no CI system is available to projects yet. Ask an administrator of Quader.</ng-container
                >
              } @else {
                <ng-container i18n="@@ci.provisioning.dialog.no-issuer">A pipeline is chosen among the jobs of a CI issuer, and there is none yet.</ng-container
                >&ngsp;<a routerLink="/admin/ci/new" (click)="close(false)" i18n="@@ci.provisioning.dialog.new-issuer">New issuer</a>
              }
            </p>
          } @else {
            <quader-select-field
              i18n-label="@@ci.provisioning.dialog.issuer"
              label="CI issuer"
              name="issuer"
              [options]="issuerOptions()"
              [value]="issuerName()"
              (valueChange)="chooseIssuer($event)"
            />
            <quader-agent-mark [on]="marks.has('issuer')" />
            @if (issuer(); as i) {
              <div class="field">
                <span class="field-label" id="provisioning-pipeline-label" i18n="@@ci.provisioning.dialog.pipeline">Pipeline</span>
                @if (browseError(); as e) {
                  <quader-error-notice [error]="e" (retry)="loadBrowse()" />
                } @else if (!browsing() && !browse()) {
                  <p class="muted" data-testid="provisioning-no-picker">
                    @if (project) {
                      <ng-container i18n="@@ci.provisioning.dialog.no-project-picker"
                        >This issuer has no pipeline picker, and a provisioning pipeline is picked, never typed. An administrator of Quader names its provider connection.</ng-container
                      >
                    } @else {
                      <ng-container i18n="@@ci.provisioning.dialog.no-picker"
                        >This issuer has no pipeline picker, and a provisioning pipeline is picked, never typed. Name its provider connection in the issuer's settings.</ng-container
                      >&ngsp;<a [routerLink]="['/admin/ci', i.name]" [queryParams]="{ tab: 'settings' }" (click)="close(false)" i18n="@@ci.provisioning.dialog.issuer-settings"
                        >Settings of the issuer</a
                      >
                    }
                  </p>
                } @else {
                  @if (words(); as w) {
                    <p class="picked" data-testid="provisioning-picked">
                      <span class="material-icons" aria-hidden="true">account_tree</span>
                      <span
                        ><strong translate="no">{{ w.pipeline }}</strong>
                        @if (w.branch) {
                          <span class="muted">
                            · <ng-container i18n="@@ci.provisioning.branch">branch</ng-container>&ngsp;<span translate="no">{{ w.branch }}</span></span
                          >
                        }
                        @if (w.environment) {
                          <span class="muted">
                            · <ng-container i18n="@@ci.provisioning.environment">environment</ng-container>&ngsp;<span translate="no">{{ w.environment }}</span></span
                          >
                        }
                      </span>
                    </p>
                    @if (noEnvironment()) {
                      <p class="note-line" data-testid="provisioning-dialog-no-environment">
                        <span class="material-icons" aria-hidden="true">warning</span
                        ><span i18n="@@ci.provisioning.no-environment">Every job of this branch provisions. Pin an environment to let only the deployment job do it.</span>
                      </p>
                    }
                  }
                  <div>
                    <button
                      class="btn btn-default"
                      type="button"
                      data-testid="provisioning-pick"
                      aria-labelledby="provisioning-pipeline-label provisioning-pick-label"
                      [disabled]="browsing()"
                      [quaderBusy]="browsing()"
                      (click)="pick()"
                    >
                      <span id="provisioning-pick-label">{{ pickLabel() }}</span>
                    </button>
                  </div>
                  @if (pickError(); as m) {
                    <p class="field-error" role="alert">{{ m }}</p>
                  }
                }
              </div>
            }
          }

          @if (project; as key) {
            <p class="project-line" data-testid="provisioning-project-line">
              <span class="material-icons" aria-hidden="true">admin_panel_settings</span>
              <span i18n="@@ci.provisioning.dialog.project-line"
                >It administers <strong translate="no">{{ key }}</strong> with your role Owner: members, policies, repositories and CI mappings of
                this project, nothing of another project and no setting of the installation. It stops when you are no longer an Owner of it.</span
              >
            </p>
          } @else {
          <fieldset class="plain scope">
            <legend i18n="@@ci.provisioning.dialog.administers">Administers</legend>
            <label class="scope-option">
              <input type="radio" name="provisioning-scope" value="all" [checked]="scope() === 'all'" (change)="scope.set('all')" />
              <span class="scope-title" i18n="@@ci.provisioning.all">All configuration</span>
              <span class="hint" i18n="@@ci.provisioning.dialog.all-hint">Projects, repositories, members, policies, CI mappings and the settings of the installation.</span>
            </label>
            <label class="scope-option">
              <input type="radio" name="provisioning-scope" value="projects" [checked]="scope() === 'projects'" (change)="scope.set('projects')" />
              <span class="scope-title" i18n="@@ci.provisioning.dialog.only">Only these projects</span>
              <span class="hint" i18n="@@ci.provisioning.dialog.only-hint">It creates only a project whose key matches, and changes no setting of the installation.</span>
            </label>
          </fieldset>
          <div class="collapse-region" [class.open]="scope() === 'projects'">
            <div>
              <quader-text-field
                width="full"
                type="textarea"
                name="provisioning-projects"
                i18n-label="@@ci.provisioning.dialog.projects"
                label="Projects"
                [(value)]="projects"
                i18n-hint="@@ci.provisioning.dialog.projects-hint"
                hint="One project key or pattern per line, for example web or team-*."
                [refusal]="error()"
                pointer="/provisioning"
              />
            </div>
          </div>
          <quader-agent-mark [on]="marks.has('provisioning')" />
          }

          <quader-disclosure [inline]="true" i18n-heading="@@ci.provisioning.dialog.more" heading="More settings" [(expanded)]="more">
            <quader-text-field
              width="name"
              name="provisioning-name"
              i18n-label="@@ci.provisioning.dialog.name"
              label="Name"
              [value]="name()"
              (valueChange)="setName($event)"
              [hint]="nameHint()"
              [error]="nameError()"
              [refusal]="error()"
              pointer="/name"
            />
            <quader-agent-mark [on]="marks.has('name')" />
            @if (readsLoading()) {
              <quader-loading i18n="@@ci.provisioning.dialog.reads-loading">Loading the Terraform repositories.</quader-loading>
            } @else {
              <quader-text-field
                width="full"
                type="textarea"
                name="provisioning-reads"
                i18n-label="@@ci.provisioning.dialog.reads"
                label="Also reads (optional)"
                [(value)]="reads"
                i18n-hint="@@ci.provisioning.dialog.reads-hint"
                hint="One repository or pattern per line, such as the Terraform repository the job takes the provider from."
                [refusal]="error()"
                pointer="/grants"
              />
              <quader-agent-mark [on]="marks.has('grants')" />
            }
            <quader-text-field
              width="duration"
              type="number"
              name="provisioning-ttl"
              i18n-label="@@ci.provisioning.dialog.ttl"
              label="Maximum token lifetime (seconds)"
              [(value)]="ttl"
              [hint]="ttlHint()"
              [refusal]="error()"
              pointer="/maxTtlSeconds"
            />
            <quader-agent-mark [on]="marks.has('maxTtlSeconds')" />
            <quader-text-field
              width="name"
              type="textarea"
              name="provisioning-description"
              i18n-label="@@ci.provisioning.dialog.description"
              label="Description (optional)"
              [(value)]="description"
              [refusal]="error()"
              pointer="/description"
            />
            <quader-agent-mark [on]="marks.has('description')" />
          </quader-disclosure>
        </div>
        <div class="dialog-actions">
          <button class="btn btn-tertiary" type="button" quaderDialogClose i18n="@@ci.provisioning.dialog.cancel">Cancel</button>
          <button class="btn btn-confirm" type="submit" [disabled]="!picked() || busy()" [quaderBusy]="busy()" i18n="@@ci.provisioning.dialog.save">Choose</button>
        </div>
      </form>
    }
  `,
  styles: `
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      margin-block-end: var(--quader-space-4);
    }
    .field-label,
    legend {
      font-weight: 600;
    }
    .picked,
    .note-line,
    .project-line {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin: 0;
      overflow-wrap: anywhere;
    }
    .project-line {
      margin-block-end: var(--quader-space-4);
    }
    .picked .material-icons,
    .project-line .material-icons {
      flex: none;
      color: var(--quader-text-muted);
    }
    .note-line .material-icons {
      flex: none;
      color: var(--quader-status-warn);
    }
    .muted {
      color: var(--quader-text-muted);
    }
    .field-error {
      margin: 0;
      color: var(--quader-status-danger, var(--quader-on-surface));
    }
    .scope {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      margin: 0 0 var(--quader-space-3);
      padding: 0;
      border: 0;
    }
    legend {
      margin-block-end: var(--quader-space-2);
    }
    .scope-option {
      display: grid;
      grid-template-columns: auto 1fr;
      column-gap: var(--quader-space-2);
      padding: var(--quader-space-3);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-l);
    }
    .scope-option .hint {
      grid-column: 2;
      margin: 0;
      color: var(--quader-text-muted);
    }
    .scope-title {
      font-weight: 600;
    }
  `,
})
export class ProvisioningDialog {
  protected readonly data = inject<ProvisioningDialogData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<boolean, ProvisioningDialog>>(DialogRef);
  private readonly api = inject(CiApi);
  private readonly accountsApi = inject(CiAccountsApi);
  private readonly repositories = inject(RepositoriesApi);
  private readonly dialog = inject(QuaderDialog);
  private readonly navigation = inject(BrowserNavigation);
  private readonly connecting = inject(CiConnect);
  private readonly notifier = inject(Notifier);
  private readonly locale = inject(LOCALE_ID);

  /** The project the choice administers (R-CI-041); null for the installation's. */
  protected readonly project = this.data.project;
  /**
   * Every issuer: a choice of a disabled one is made before the issuer is enabled, and its jobs exchange from then on. A project's are
   * those available to projects, enabled each.
   */
  protected readonly issuers = this.data.issuers;
  /** One issuer is chosen for the reader; of several, none is (a short list's select starts at "Choose …"). */
  protected readonly issuerName = signal(
    this.data.issuer && this.issuers.some((i) => i.name === this.data.issuer) ? this.data.issuer : this.issuers.length === 1 ? this.issuers[0]!.name : '',
  );
  protected readonly issuer = computed(() => this.issuers.find((i) => i.name === this.issuerName()) ?? null);
  private readonly facts = computed(() => factsOf(this.data.profiles, this.issuer()));
  protected readonly issuerOptions = computed<readonly SelectOption[]>(() => [
    ...(this.issuers.length === 1 ? [] : [{ value: '', label: $localize`:@@ci.provisioning.dialog.choose-issuer:Choose an issuer…` }]),
    ...this.issuers.map((i) => ({
      value: i.name,
      label: !('enabled' in i) || i.enabled ? i.name : $localize`:@@ci.provisioning.dialog.issuer-disabled:${i.name}:issuer: (disabled)`,
    })),
  ]);

  /** The provider connection the issuer's picker browses with and the reader's accounts there; null where it has none. */
  protected readonly browse = signal<{ readonly provider: CiProviderChoice; readonly accounts: readonly ConnectedAccount[] } | null>(null);
  protected readonly browsing = signal(false);
  protected readonly browseError = signal<ApiError | null>(null);
  protected readonly pickLabel = computed(() => {
    const kind = this.browse()?.provider.kind ?? this.issuer()?.kind;
    return $localize`:@@ci.provisioning.dialog.pick:Pick from ${providerName(kind)}:provider:…`;
  });
  protected readonly picked = signal<CiPickCondition | null>(null);
  protected readonly pickError = signal<string | null>(null);
  protected readonly words = computed(() => {
    const p = this.picked();
    if (!p) return null;
    return choiceWords({ name: '', match: p.match, labels: p.labels }, this.facts());
  });
  /** Only where the CI system names an environment (Q-CI-125). */
  protected readonly noEnvironment = computed(() => this.facts().environment !== null && this.words()?.environment === null);

  protected readonly scope = signal<'all' | 'projects'>('all');
  protected readonly projects = signal('');
  protected readonly more = signal(false);
  protected readonly name = signal('');
  /** The reader typed the name: a new pick no longer replaces it. */
  private nameTyped = false;
  protected readonly reads = signal('');
  protected readonly readsLoading = signal(true);
  private readonly readsLoaded: Promise<void>;
  protected readonly ttl = signal(String(DELEGATION_DEFAULT_TTL));
  protected readonly description = signal('');

  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  protected readonly saved = signal<{ readonly words: ChoiceWords; readonly warnings: readonly CiWarning[] } | null>(null);
  protected readonly connectNote = signal<string | null>(null);
  private pickAfterBrowse = false;

  /**
   * The assistant's fill (R-AGENT-011, R-AGENT-014): the issuer, what the pipeline administers, and the fields behind **More settings**,
   * which the fill opens. The pipeline itself is picked at the provider and never typed: its condition and labels are refused.
   */
  protected readonly marks = agentFill(
    this.data.project ? 'putProjectCiProvisioning' : 'putCiProvisioning',
    {
      issuer: {
        read: () => this.issuerName(),
        write: (v) => {
          const names = this.issuers.map((i) => i.name);
          if (typeof v !== 'string' || !names.includes(v)) return names.length > 0 ? `one of the issuers ${names.join(', ')}` : 'no value: there is no issuer to choose';
          if (v !== this.issuerName()) this.chooseIssuer(v);
          return null;
        },
      },
      provisioning: {
        read: () => this.provisioning(),
        write: (v) => this.fillProvisioning(v),
      },
      name: {
        read: () => this.name(),
        write: (v) => {
          if (typeof v !== 'string' || v.length > 64) return 'a text of at most 64 characters';
          this.more.set(true);
          this.setName(v);
          return null;
        },
      },
      grants: { read: () => this.grants(), write: (v) => this.fillGrants(v) },
      maxTtlSeconds: {
        read: () => this.maxTtl(),
        write: (v) => {
          if (v !== null && (typeof v !== 'number' || !Number.isInteger(v) || v < 1)) return 'a whole number of seconds from 1, or null for the limits of the issuer and of the installation';
          this.more.set(true);
          this.ttl.set(v === null ? '' : String(v));
          return null;
        },
      },
      description: text(this.description, { max: 1024, open: () => this.more.set(true) }),
    },
    {
      values: () => ({
        ...(this.issuerName() ? { issuer: this.issuerName() } : {}),
        name: this.name().trim(),
        description: this.description().trim(),
        ...(this.picked() ? { match: this.picked()!.match, labels: { ...this.picked()!.labels } } : {}),
        grants: this.grants(),
        maxTtlSeconds: this.maxTtl(),
        provisioning: this.provisioning(),
      }),
      missing: (member) =>
        member === 'match' || member === 'labels'
          ? 'The pipeline is picked at the CI provider with the dialog\'s pick button, never typed: tell the user to press it.'
          : `The dialog sets ${member} itself.`,
    },
  );

  protected readonly nameHint = computed(() => {
    const name = this.name() || '<name>';
    const issuer = this.issuerName() || '<issuer>';
    return this.project
      ? $localize`:@@ci.provisioning.dialog.project-name-hint:The audit log names the pipeline ci:${issuer}:issuer:/${this.project}:project:/${name}:name:.`
      : $localize`:@@ci.provisioning.dialog.name-hint:The audit log names the pipeline ci:${issuer}:issuer:/provisioning:${name}:name:.`;
  });
  protected readonly ttlHint = computed(() => {
    const ttl = Number.parseInt(this.ttl(), 10);
    return Number.isFinite(ttl) && ttl > 0
      ? $localize`:@@ci.provisioning.dialog.ttl-hint:${formatDuration(ttl, this.locale)}:lifetime:, within the limits of the issuer and of the installation.`
      : $localize`:@@ci.provisioning.dialog.ttl-empty:Empty: the limits of the issuer and of the installation.`;
  });
  /**
   * A name another choice of the issuer has: its `PUT` without `If-Match` answers 428, which the field says in words; in a project a
   * mapping of the name answers 409.
   */
  protected readonly nameError = computed(() => {
    const e = this.error();
    if (e?.status === 428) return $localize`:@@ci.provisioning.dialog.name-taken:The issuer has a provisioning pipeline of this name. Choose another name.`;
    if (e?.status === 409 && this.project) return $localize`:@@ci.provisioning.dialog.name-mapping:The project has a mapping of this name. Choose another name.`;
    return null;
  });
  /** A refusal no field shows: of the condition (its pin), of the issuer, or of the whole write. */
  protected readonly otherError = computed(() => {
    const e = this.error();
    if (!e || e.status === 428 || (e.status === 409 && this.project)) return null;
    const shown = ['/provisioning', '/name', '/grants', '/maxTtlSeconds', '/description'];
    const pointers = [...e.refusedFields.keys()];
    return pointers.length > 0 && pointers.every((p) => shown.some((s) => p === s || p.startsWith(`${s}/`))) ? null : e;
  });

  constructor() {
    if (this.data.connect === 'connected') this.pickAfterBrowse = true;
    else if (this.data.connect === 'denied') {
      this.connectNote.set($localize`:@@ci.provisioning.dialog.connect-denied:The provider was not allowed to connect your account, so nothing can be picked.`);
    } else if (this.data.connect) {
      this.connectNote.set($localize`:@@ci.provisioning.dialog.connect-failed:Your account could not be connected, so nothing can be picked. Try again.`);
    }
    effect(() => {
      this.issuerName();
      untracked(() => {
        // Another issuer's failure is not this one's: cleared here, while a Retry keeps its notice until the read answers.
        this.browseError.set(null);
        void this.loadBrowse();
      });
    });
    this.readsLoaded = this.loadReads();
  }

  private provisioning(): { projects: 'all' | string[] } {
    return { projects: this.project ? [this.project] : this.scope() === 'all' ? 'all' : entries(this.projects()) };
  }
  private grants(): CiMapping['grants'] {
    const reads = entries(this.reads());
    return reads.length > 0 ? { inline: [{ repositories: reads, packages: { include: ['**'] }, actions: ['read'] }] } : {};
  }
  private maxTtl(): number | null {
    const ttl = Number.parseInt(this.ttl(), 10);
    return Number.isFinite(ttl) && ttl > 0 ? ttl : null;
  }

  /** What the pipeline administers: all configuration, or the projects whose keys match; a project's dialog administers that project. */
  private fillProvisioning(v: unknown): string | null {
    if (this.project) return `no value: the pipeline administers the project ${this.project} and nothing else`;
    const projects = (v as { projects?: unknown } | null)?.projects;
    if (projects === 'all') this.scope.set('all');
    else if (Array.isArray(projects) && projects.length > 0 && projects.every((p) => typeof p === 'string')) {
      this.scope.set('projects');
      this.projects.set(projects.join('\n'));
    } else return 'an object of projects: "all", or a list of project keys or patterns';
    return null;
  }

  /** What the token also reads: one inline grant that reads repositories; nothing else is the dialog's. */
  private fillGrants(v: unknown): string | null {
    const shape = 'an object of inline: one grant of repositories (a list of texts) with the actions ["read"], or {} for nothing more';
    if (this.readsLoading()) return 'no value before the Terraform repositories it reads by default have loaded';
    const g = v as { inline?: unknown } | null;
    if (typeof g !== 'object' || g === null || Array.isArray(g) || Object.keys(g).some((k) => k !== 'inline')) return shape;
    const inline = g.inline ?? [];
    if (!Array.isArray(inline) || inline.length > 1) return shape;
    const first = inline[0] as { repositories?: unknown; actions?: unknown } | undefined;
    const repositories = first?.repositories ?? [];
    if (!Array.isArray(repositories) || !repositories.every((r) => typeof r === 'string')) return shape;
    if (first?.actions !== undefined && JSON.stringify(first.actions) !== '["read"]') return shape;
    this.more.set(true);
    this.reads.set(repositories.join('\n'));
    return null;
  }


  protected chooseIssuer(name: string): void {
    this.issuerName.set(name);
    this.picked.set(null);
    this.pickError.set(null);
    this.error.set(null);
  }

  protected setName(name: string): void {
    this.nameTyped = true;
    this.name.set(name);
  }

  /** The picker's connection of the issuer and the reader's accounts there (R-CI-038); none where the issuer names none. */
  protected async loadBrowse(): Promise<void> {
    const issuer = this.issuer();
    this.browse.set(null);
    if (!issuer?.browseProvider) return;
    this.browsing.set(true);
    try {
      const [offer, own] = await Promise.all([this.accountsApi.offer(), this.accountsApi.own()]);
      if (this.issuer() !== issuer) return;
      this.browseError.set(null);
      const provider = offer.items.find((p) => p.name === issuer.browseProvider);
      this.browse.set(provider ? { provider, accounts: own.filter((a) => a.provider === provider.name) } : null);
    } catch (e) {
      this.browseError.set(asApiError(e));
    } finally {
      this.browsing.set(false);
    }
    if (this.pickAfterBrowse && this.browse()) {
      this.pickAfterBrowse = false;
      void this.pick();
    }
  }

  /**
   * The installation's Terraform repositories, the choice's reads to start with (R-CI-040); a project's choice starts with the
   * project's, by their keys, as a grant of the project's tier names them (R-CI-041). A failure leaves the field empty.
   */
  private async loadReads(): Promise<void> {
    try {
      const project = this.project;
      const found = await collectAll(this.repositories.list(project ? { format: 'terraform', project } : { format: 'terraform' }));
      this.reads.set(found.map((r) => (project ? r.key : refOf(r))).join('\n'));
    } catch {
      this.reads.set('');
    } finally {
      this.readsLoading.set(false);
    }
  }

  /**
   * **Pick from GitHub…** (R-CI-038): pinned as a write (the protected branch), with the environment where the CI system names one.
   * Without access in this sign-in the account is connected first: through the app the page leaves for the provider and comes back
   * to this dialog (`?choose=<issuer>`); with a pasted token the token dialog asks for it.
   */
  protected async pick(): Promise<void> {
    const b = this.browse();
    const issuer = this.issuer();
    if (!b || !issuer) return;
    let account = b.accounts.find((a) => a.activeUntil !== null) ?? null;
    if (!account) {
      account = await this.connect(b.provider, issuer.name);
      if (!account) return;
    }
    const facts = this.facts();
    const data: PickerData = {
      issuer: issuer.name,
      project: this.project,
      account,
      provider: b.provider,
      only: bitbucketWorkspace(issuer.issuer),
      environments: facts.environment !== null,
      write: true,
      unconfirmed: facts.unconfirmed === 'branch' ? 'branch' : null,
      reconnect: () => {
        picker.close();
        void this.connect(b.provider, issuer.name).then((a) => (a ? this.pick() : undefined));
      },
    };
    const picker = this.dialog.open<PipelinePicker, PickerData, CiPickCondition>(PipelinePicker, { data, maxWidth: '40rem', width: '40rem' });
    const picked = await firstValueFrom(picker.closed);
    if (!picked) return;
    this.picked.set(picked);
    this.pickError.set(null);
    this.error.set(null);
    if (!this.nameTyped) {
      const taken = this.data.choices.filter((c) => c.issuer === issuer.name).map((c) => c.name);
      this.name.set(suggestedName(this.words()!, taken));
    }
  }

  /** Connects an account at the provider: the app's flow leaves the page and returns null; a pasted token returns the account. */
  private async connect(provider: CiProviderChoice, issuer: string): Promise<ConnectedAccount | null> {
    if (provider.startUrl) {
      const here = new URL(this.navigation.current(), 'https://quader.invalid');
      here.search = '';
      here.searchParams.set('choose', issuer);
      this.browsing.set(true);
      await this.connecting.start(provider, here.pathname + here.search);
      this.browsing.set(false);
      return null;
    }
    const ref = this.dialog.open<ConnectTokenDialog, CiProviderChoice, ConnectedAccount>(ConnectTokenDialog, { data: provider });
    const connected = await firstValueFrom(ref.closed);
    if (connected) this.browse.update((b) => (b ? { ...b, accounts: [...b.accounts, connected] } : b));
    return connected ?? null;
  }

  protected savedText(w: ChoiceWords): string {
    return this.project
      ? $localize`:@@ci.provisioning.dialog.project-saved:The project ${this.project}:project: is now administered by ${w.pipeline}:pipeline:.`
      : $localize`:@@ci.provisioning.dialog.saved:${w.pipeline}:pipeline: provisions this installation now.`;
  }

  protected close(saved: boolean): void {
    this.ref.close(saved);
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    const issuer = this.issuer();
    const picked = this.picked();
    if (!issuer || !picked || this.busy()) {
      if (issuer && !picked) this.pickError.set($localize`:@@ci.provisioning.dialog.pick-first:Pick the pipeline first.`);
      return;
    }
    this.busy.set(true);
    try {
      // What the token also reads is behind More settings and filled in as the dialog opens: a save waits for it.
      await this.readsLoaded;
      const ttl = Number.parseInt(this.ttl(), 10);
      const name = this.name().trim();
      const input = provisioningInput({
        name,
        priority: nextPriority(this.data.choices.filter((c) => c.issuer === issuer.name)),
        picked,
        projects: this.project ? [this.project] : this.scope() === 'all' ? 'all' : entries(this.projects()),
        reads: entries(this.reads()),
        maxTtlSeconds: Number.isFinite(ttl) && ttl > 0 ? ttl : null,
        description: this.description().trim(),
      });
      const saved = this.project
        ? await this.api.putProjectProvisioning(this.project, issuer.name, name, input, null)
        : await this.api.putProvisioning(issuer.name, name, input, null);
      const words = this.words()!;
      const warnings = saved.value.warnings ?? [];
      if (warnings.length > 0) {
        this.saved.set({ words, warnings });
        return;
      }
      this.notifier.status(this.savedText(words));
      this.ref.close(true);
    } catch (e) {
      const err = asApiError(e);
      this.error.set(err);
      // A refusal of a member behind More settings opens it, so the reader sees where.
      if (err.status === 428 || (err.status === 409 && this.project) || ['/name', '/grants', '/maxTtlSeconds', '/description'].some((p) => problemsAt(err.fieldErrors, p).length > 0)) this.more.set(true);
    } finally {
      this.busy.set(false);
    }
  }
}
