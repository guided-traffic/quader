import { Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { PolicyApi } from '../../api/authz-api';
import { CiApi, CiGrants, CiIssuer, CiMapping, CiMappingInput } from '../../api/ci-api';
import { collectAll } from '../../api/pagination';
import { ApiError, FieldProblem } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { TextField } from '../../shared/access/fields';
import { Needs } from '../../shared/access/needs';
import { AgentForms, AgentMark, lacks, openWhen } from '../../shared/agent-fill';
import { agentFill } from '../../shared/agent-fill-map';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { ProblemWords, fieldErrorAt, fieldMessage } from '../../shared/field-errors';
import { SettlesOnEdit } from '../../shared/field-edit';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';
import { NamePicker } from './name-picker';

/** The repositories a first every-job mapping reads: the project of the upstream repositories (R-CI-039, the owner's words). */
export const EVERY_JOB_DEFAULT_REPOSITORIES = 'upstream/*';

/**
 * The body of the every-job mapping (R-CI-039) from the plain form: the repositories it reads, as the first inline grant over every
 * package (or the paths that grant already names), and the policies. What the API set beyond the form (its groups, further inline
 * grants, the description, the lifetime, the options) is kept as stored, so a save from the screen changes only what it shows.
 */
export function everyJobInput(current: CiMapping | null, repositories: readonly string[], policies: readonly string[]): CiMappingInput {
  const stored = current?.grants.inline ?? [];
  const first = stored[0];
  const target = first?.paths ? { paths: first.paths } : { packages: first?.packages ?? { include: ['**'] } };
  const inline = repositories.length > 0 ? [{ repositories: [...repositories], ...target, actions: ['read' as const] }, ...stored.slice(1)] : stored.slice(1);
  return {
    name: 'every-job',
    priority: current?.priority ?? 1,
    enabled: current?.enabled ?? true,
    description: current?.description ?? '',
    maxTtlSeconds: current?.maxTtlSeconds ?? null,
    match: { everyJob: true },
    grants: { policies: [...policies], groups: [...(current?.grants.groups ?? [])], inline },
    ...(current ? { options: current.options } : {}),
  };
}

/** One repository (or pattern) every job reads, with the packages or paths it is narrowed to where the API narrowed it. */
export interface EveryJobRepository {
  readonly repository: string;
  /** "only the packages …", "except the paths …", or "" where the grant reads all of it. */
  readonly narrowed: string;
}

/** What every job reads, in words (R-CI-039): the repositories one per line, the policies and the groups by name. */
export interface EveryJobReads {
  readonly repositories: readonly EveryJobRepository[];
  readonly policies: readonly string[];
  readonly groups: readonly string[];
}

/**
 * The grants of the every-job mapping as the screen says them: every repository of its inline grants once, the policies and the groups
 * by name. A grant over every package (`**`) is the plain case and says nothing more; one the API narrowed says to what, so the
 * screen never claims more than the mapping gives. Every grant is read only, which the section says once.
 */
export function everyJobReads(g: CiGrants): EveryJobReads {
  const repositories: EveryJobRepository[] = [];
  for (const grant of g.inline ?? []) {
    const packages = grant.paths === undefined;
    const set = packages ? grant.packages : grant.paths;
    // An include list that is empty or holds `**` admits all of the repository (R-AUTHZ-005): the plain case says nothing more.
    const include = set?.include ?? [];
    const only = include.length > 0 && !include.includes('**') ? include.join(', ') : '';
    const except = (set?.exclude ?? []).join(', ');
    const parts: string[] = [];
    if (only) {
      parts.push(
        packages
          ? $localize`:@@ci.every-job.only-packages:only the packages ${only}:list:`
          : $localize`:@@ci.every-job.only-paths:only the paths ${only}:list:`,
      );
    }
    if (except) {
      parts.push(
        packages
          ? $localize`:@@ci.every-job.except-packages:except the packages ${except}:list:`
          : $localize`:@@ci.every-job.except-paths:except the paths ${except}:list:`,
      );
    }
    const narrowed = parts.join(', ');
    for (const repository of grant.repositories) {
      if (!repositories.some((r) => r.repository === repository && r.narrowed === narrowed)) repositories.push({ repository, narrowed });
    }
  }
  return { repositories, policies: [...(g.policies ?? [])], groups: [...(g.groups ?? [])] };
}

/**
 * Whether the form says the refused member at one of its fields (R-UI-044, Q-UI-2564): the repositories, the policies, and the grant
 * refused as a whole, `/grants` itself, at the policies. A member it does not edit, such as a group the API set, is not.
 */
export function everyJobSaysAtField(pointer: string): boolean {
  return pointer === '/grants' || ['/grants/inline', '/grants/policies'].some((f) => pointer === f || pointer.startsWith(`${f}/`));
}

/**
 * The failure the form shows as a notice: none where the answer refused members it says at its fields, also once corrected
 * (`refusedFields`, as `noticeBeside`); else the failure.
 */
export function everyJobNotice(error: ApiError | null): ApiError | null {
  const refused = error ? [...error.refusedFields.keys()] : [];
  return refused.length > 0 && refused.every(everyJobSaysAtField) ? null : error;
}

/**
 * The form's own words of a refusal (Q-UI-2563): a grant refused as empty (`empty_grant`) names what this form offers, repositories and
 * policies, where the code's sentence names a group and an inline grant too, which the mapping editor offers and this form does not.
 */
export function everyJobWords(problem: FieldProblem): string {
  if (problem.reason === 'refused' && problem.problem === 'empty_grant') {
    return $localize`:@@ci.every-job.empty-grant:Every job would read nothing. Name a repository or a policy.`;
  }
  return fieldMessage(problem);
}

/** The lines of a textarea: one repository or pattern per line, blank lines dropped. */
function lines(text: string): string[] {
  return text
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l !== '');
}

/**
 * What every job of an issuer reads (R-UI-035, R-CI-039): the owner's "jeder valide Gitlab-Job auf Instanz XY berechtigt ist unsere
 * Upstream Repos zu lesen, ohne dann jedem Repo dieses Recht erneut einzuräumen". One state above the issuer's mappings: off, "only
 * jobs that a mapping matches"; on, the repositories and policies every job reads and the sentence that a private issuer's token reads every
 * internal repository too. Offered only on an issuer that is not public; on a public one it says why and points to the mappings below,
 * where one pins one group. The editor asks for repositories and policies only: every job reads, nothing more, and needs no condition.
 */
@Component({
  selector: 'quader-ci-every-job',
  imports: [AgentMark, Busy, Loading, ErrorNotice, Needs, NamePicker, SettlesOnEdit, TextField],
  template: `
    <section class="every-job" aria-labelledby="ci-every-job">
      <h2 id="ci-every-job" i18n="@@ci.every-job.heading">Every job of this issuer</h2>
      @if (issuer().publicIssuer) {
        <p class="muted" data-testid="every-job-public" i18n="@@ci.every-job.public">
          This issuer is public: here “every job” would be every job of every account at this CI service. Give the jobs of one group,
          organisation or workspace read access with a mapping below that pins its ID.
        </p>
      } @else if (loadError(); as e) {
        <quader-error-notice [error]="e" (retry)="load()" />
      } @else if (!loaded()) {
        <quader-loading i18n="@@ci.every-job.loading">Loading what every job reads.</quader-loading>
      } @else if (editing()) {
        <!-- A grant refused as a whole (/grants, empty_grant) leaves on an edit of either part: the form's pointer is the nearest of every
             control in it, and each field settles its own member besides (Q-UI-2578). -->
        <form
          data-agent-form="putCiEveryJob"
          class="editor"
          (submit)="$event.preventDefault(); save()"
          novalidate
          [quaderSettles]="saveError()"
          data-pointer="/grants"
        >
          <p class="muted" i18n="@@ci.every-job.editor-lead">Every valid job of this issuer receives a token that reads these repositories and what these policies grant.</p>
          <quader-text-field
            width="full"
            type="textarea"
            name="every-job-repositories"
            i18n-label="@@ci.every-job.repositories"
            label="Repositories"
            [value]="repositories()"
            (valueChange)="repositories.set($event)"
            i18n-hint="@@ci.every-job.repositories-hint"
            hint="One repository or pattern per line, for example upstream/*."
            [refusal]="saveError()"
            [words]="words"
            pointer="/grants/inline"
          />
          <quader-ci-name-picker
            i18n-label="@@ci.every-job.policies"
            label="Policies"
            i18n-addLabel="@@ci.every-job.policies-add"
            addLabel="Add a policy"
            [options]="policyOptions()"
            [loading]="policiesLoading() ? loadingPolicies : null"
            [value]="policies()"
            (valueChange)="policies.set($event)"
            [refusal]="saveError()"
            [words]="words"
            pointer="/grants/policies"
            [error]="fieldError('/grants')"
          />
          <quader-agent-mark [on]="marks.has('grants')" />
          <p class="muted" i18n="@@ci.every-job.read-only">Every job only reads: it is never granted to publish, overwrite or delete.</p>
          @if (notice(); as e) {
            <quader-error-notice [error]="e" />
          }
          <div class="row-actions">
            <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@ci.every-job.save">Save</button>
            <button class="btn btn-default" type="button" [disabled]="busy()" (click)="cancel()" i18n="@@ci.every-job.cancel">Cancel</button>
          </div>
        </form>
      } @else if (current(); as m) {
        <p data-testid="every-job-on">
          <span class="material-icons inline" aria-hidden="true">groups</span>
          <ng-container i18n="@@ci.every-job.on">Every valid job of this issuer receives a token that reads:</ng-container>
          @if (!m.enabled) {
            <span class="badge"><span class="material-icons" aria-hidden="true">block</span><ng-container i18n="@@ci.every-job.disabled">Disabled</ng-container></span>
          }
        </p>
        <dl class="facts reads" data-testid="every-job-reads">
          @if (reads().repositories.length > 0) {
            <dt i18n="@@ci.every-job.reads-repositories">Repositories</dt>
            <dd>
              <ul class="plain">
                @for (r of reads().repositories; track r.repository + r.narrowed) {
                  <li><code translate="no">{{ r.repository }}</code>@if (r.narrowed) {<span class="muted">, {{ r.narrowed }}</span>}</li>
                }
              </ul>
            </dd>
          }
          @if (reads().policies.length > 0) {
            <dt i18n="@@ci.every-job.reads-policies">Policies</dt>
            <dd>
              <ul class="plain" translate="no">
                @for (p of reads().policies; track p) {
                  <li>{{ p }}</li>
                }
              </ul>
            </dd>
          }
          @if (reads().groups.length > 0) {
            <dt i18n="@@ci.every-job.reads-groups">Groups</dt>
            <dd>
              <ul class="plain" translate="no">
                @for (group of reads().groups; track group) {
                  <li>{{ group }}</li>
                }
              </ul>
            </dd>
          }
        </dl>
        <p class="muted" i18n="@@ci.every-job.internal">
          Like every token of your organization's own CI, it also reads every repository whose visibility is internal, and a job of a
          project created later reads the same.
        </p>
        @if (actionError(); as e) {
          <quader-error-notice [error]="e" />
        }
        <div class="row-actions">
          <button class="btn btn-default" type="button" [disabled]="!writable()" aria-describedby="needs-ci-every-job" (click)="edit()" i18n="@@ci.every-job.edit">Edit</button>
          <button class="btn btn-danger" type="button" [disabled]="!writable() || busy()" [quaderBusy]="busy()" aria-describedby="needs-ci-every-job" (click)="remove()" i18n="@@ci.every-job.stop">Stop</button>
        </div>
        <quader-needs id="needs-ci-every-job" capability="ci:write" />
      } @else {
        <p class="muted" data-testid="every-job-off" i18n="@@ci.every-job.off">Only jobs that a mapping matches receive a token.</p>
        <button class="btn btn-default" type="button" [disabled]="!writable()" aria-describedby="needs-ci-every-job" (click)="edit()" i18n="@@ci.every-job.start">Let every job read</button>
        <quader-needs id="needs-ci-every-job" capability="ci:write" />
      }
    </section>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .every-job {
      margin-block-end: var(--quader-space-5);
    }
    .editor {
      max-inline-size: var(--quader-settings-measure);
    }
    .reads {
      margin-block: 0 var(--quader-space-3);
      overflow-wrap: anywhere;
    }
    .plain {
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .row-actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
  `,
})
export class EveryJob {
  /** The issuer; its `publicIssuer` decides whether every job may read at all. */
  readonly issuer = input.required<CiIssuer>();

  private readonly api = inject(CiApi);
  private readonly policiesApi = inject(PolicyApi);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);

  protected readonly current = signal<CiMapping | null>(null);
  private readonly etag = signal<string | null>(null);
  protected readonly loaded = signal(false);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly saveError = signal<ApiError | null>(null);
  protected readonly notice = computed(() => everyJobNotice(this.saveError()));
  protected readonly actionError = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  protected readonly editing = signal(false);
  protected readonly repositories = signal('');
  protected readonly policies = signal<readonly string[]>([]);
  protected readonly policyOptions = signal<readonly string[] | null>(null);
  protected readonly policiesLoading = signal(false);
  protected readonly loadingPolicies = $localize`:@@ci.every-job.policies-loading:Loading policies…`;
  protected readonly words: ProblemWords = everyJobWords;

  protected readonly writable = computed(() => this.session.has('ci:write'));
  protected readonly reads = computed(() => everyJobReads(this.current()?.grants ?? {}));

  /**
   * The assistant's fill (R-AGENT-011, R-AGENT-014): what every job reads is the grants' first inline grant's repositories and the
   * policies; the fill opens the editor as **Edit** does and sets those two. Every other part of the mapping stays as stored.
   */
  protected readonly marks = agentFill(
    'putCiEveryJob',
    { grants: { read: () => this.body().grants, write: (v) => this.fillGrants(v) } },
    {
      values: () => this.body(),
      missing: (member) => `The form sets what every job reads (grants) only; ${member} stays as stored.`,
    },
  );

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.registerOpener(
      'deleteCiEveryJob',
      openWhen(
        () => this.remove(),
        () => {
          if (this.issuer().publicIssuer || !this.current()) return 'Every job of this issuer reads nothing: there is nothing to stop.';
          return this.writable() ? null : lacks('ci:write');
        },
      ),
      destroyed,
    );
    effect(() => {
      const i = this.issuer();
      untracked(() => {
        if (!i.publicIssuer) void this.load();
      });
    });
  }

  private body(): CiMappingInput {
    return everyJobInput(this.current(), lines(this.repositories()), this.policies());
  }

  /** The grants a fill sets: repositories that every job reads and policies; groups, actions and further grants are not the screen's. */
  private fillGrants(v: unknown): string | null {
    if (this.issuer().publicIssuer) return 'no value: the issuer is public, so every job may read nothing; a mapping that pins one group does';
    if (!this.writable()) return 'no value: changing what every job reads needs ci:write';
    if (!this.loaded()) return 'no value before what every job reads has loaded';
    const g = v as { inline?: unknown; policies?: unknown; groups?: unknown } | null;
    const shape = 'an object of inline (one grant: repositories, a list of texts, with the actions ["read"]) and policies (a list of names)';
    if (typeof g !== 'object' || g === null || Array.isArray(g) || Object.keys(g).some((k) => k !== 'inline' && k !== 'policies')) return shape;
    const inline = g.inline ?? [];
    if (!Array.isArray(inline) || inline.length > 1) return shape;
    const first = inline[0] as { repositories?: unknown; actions?: unknown } | undefined;
    if (first && (!isTexts(first.repositories) || (first.actions !== undefined && JSON.stringify(first.actions) !== '["read"]'))) return shape;
    if (g.policies !== undefined && !isTexts(g.policies)) return shape;
    if (!this.editing()) this.edit();
    if (g.inline !== undefined) this.repositories.set(((first?.repositories as string[] | undefined) ?? []).join('\n'));
    if (g.policies !== undefined) this.policies.set([...(g.policies as string[])]);
    return null;
  }

  protected fieldError(pointer: string): string | null {
    return fieldErrorAt(this.saveError(), pointer, everyJobWords);
  }

  protected async load(): Promise<void> {
    try {
      const found = await this.api.getEveryJob(this.issuer().name);
      this.current.set(found?.value ?? null);
      this.etag.set(found?.etag ?? null);
      this.loadError.set(null);
      this.loaded.set(true);
    } catch (e) {
      this.loadError.set(asApiError(e));
    }
  }

  protected edit(): void {
    const m = this.current();
    this.repositories.set(m ? (m.grants.inline?.[0]?.repositories ?? []).join('\n') : EVERY_JOB_DEFAULT_REPOSITORIES);
    this.policies.set(m?.grants.policies ?? []);
    this.saveError.set(null);
    this.actionError.set(null);
    this.editing.set(true);
    void this.loadPolicies();
  }

  protected cancel(): void {
    this.editing.set(false);
    this.saveError.set(null);
  }

  private async loadPolicies(): Promise<void> {
    if (this.policyOptions() !== null) return;
    this.policiesLoading.set(true);
    try {
      this.policyOptions.set((await collectAll(this.policiesApi.list({ sort: 'name' }))).map((p) => p.name));
    } catch {
      // Without the list the picker takes typed names; the save names an unknown one (unknown_policy).
      this.policyOptions.set(null);
    } finally {
      this.policiesLoading.set(false);
    }
  }

  protected async save(): Promise<void> {
    const created = this.current() === null;
    this.busy.set(true);
    try {
      const saved = await this.api.putEveryJob(this.issuer().name, everyJobInput(this.current(), lines(this.repositories()), this.policies()), this.etag());
      this.current.set(saved.value);
      this.etag.set(saved.etag);
      this.editing.set(false);
      this.saveError.set(null);
      this.notifier.status(
        created
          ? $localize`:@@ci.every-job.created:Every job of the issuer reads now.`
          : $localize`:@@ci.every-job.saved:What every job reads is saved.`,
      );
    } catch (e) {
      this.saveError.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove(): Promise<void> {
    const name = this.issuer().name;
    const answer = await this.confirmer.ask({
      agentForm: 'deleteCiEveryJob',
      title: $localize`:@@ci.every-job.stop-title:Stop letting every job of ${name}:name: read?`,
      lines: [
        $localize`:@@ci.every-job.stop-text:The tokens already issued lose what it gave them at once. From then on only jobs that a mapping matches receive a token.`,
      ],
      confirmLabel: $localize`:@@ci.every-job.stop-confirm:Stop`,
    });
    if (answer === null) return;
    this.busy.set(true);
    try {
      await this.api.deleteEveryJob(name, this.etag() ?? '');
      this.current.set(null);
      this.etag.set(null);
      this.actionError.set(null);
      this.notifier.status($localize`:@@ci.every-job.stopped:Only jobs that a mapping matches receive a token now.`);
    } catch (e) {
      this.actionError.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}

function isTexts(v: unknown): v is string[] {
  return Array.isArray(v) && v.every((x) => typeof x === 'string');
}
