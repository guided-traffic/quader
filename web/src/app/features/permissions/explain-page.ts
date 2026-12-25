import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { map } from 'rxjs';
import { EXPLAIN_ACTIONS, ExplainApi, ExplainRequest, PermissionExplanation } from '../../api/explain-api';
import { ApiError } from '../../api/problem';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { PrincipalField, PrincipalKind } from '../../shared/ui/principal-field';
import { AccessHolders, HoldersQuestion } from './access-holders';
import { Explanation } from './explanation';
import { ExplainParams, requestOf } from './explanation-words';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill, text } from '../../shared/agent-fill-map';

/** Who a question names: a principal of the directory, a project's CI mapping, a token by its ID, or an anonymous visitor. */
export type ExplainWho = 'principal' | 'mapping' | 'token' | 'anonymous';

/** The kind of a question's subject from its address: a `ci:` reference is a mapping, `anonymous` the visitor, a `token` a token. */
export function whoOf(p: ExplainParams): ExplainWho {
  if (p.token) return 'token';
  if (p.principal === 'anonymous') return 'anonymous';
  if (p.principal?.startsWith('ci:')) return 'mapping';
  return 'principal';
}

const PRINCIPAL_KINDS: readonly PrincipalKind[] = ['user', 'group', 'service_account'];
const MAPPING_KINDS: readonly PrincipalKind[] = ['ci_mapping'];

/**
 * **Explain access** (R-UI-028, `/admin/permissions/explain`): why a person, a group's member, a service account, a project's CI
 * mapping, a token or an anonymous visitor can or cannot take an action on a repository, a package or a path of it. The address carries
 * the question (`?principal=&token=&action=&repository=&package=&path=&endpoint=`, R-UI-003), so the entry points of the admin area link
 * it filled in; a complete question is asked as the page opens. The person is chosen from the search that shows the people it found
 * (R-UI-150), never typed as a reference. The answer is the evaluator's own trace (`POST /api/v1/authz/explain`, R-AUTHZ-024) and
 * does not read again by itself: it answers the question at one moment, **Ask again** asks once more.
 */
@Component({
  selector: 'quader-explain-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AccessHolders, AgentMark, Busy, Disclosure, ErrorNotice, Explanation, Loading, PageHeader, PrincipalField, SelectField, TextField],
  template: `
    <quader-page-header [heading]="heading" [description]="intro" />

    <form data-agent-form="explainPermissions" class="question" (submit)="submit($event)" novalidate data-testid="explain-question">
      <div class="fields">
        <quader-select-field i18n-label="@@explain-page.who" label="Who" name="who" [options]="whoOptions" [value]="who()" (valueChange)="setWho($event)" />
        <quader-agent-mark [on]="marks.has('principal')" />
        @switch (who()) {
          @case ('principal') {
            <quader-principal-field
              i18n-label="@@explain-page.principal"
              label="Person, group or service account"
              name="principal"
              accounts="all"
              [kinds]="principalKinds"
              [value]="principalValue()"
              (valueChange)="principal.set($event[0] ?? '')"
              [error]="missing() === 'who' ? whoMissing : null"
            />
          }
          @case ('mapping') {
            <quader-principal-field
              i18n-label="@@explain-page.mapping"
              label="CI mapping"
              name="mapping"
              [kinds]="mappingKinds"
              [project]="project()"
              [readonly]="project() === null"
              [hint]="project() === null ? mappingHint : ''"
              [value]="principalValue()"
              (valueChange)="principal.set($event[0] ?? '')"
              [error]="missing() === 'who' ? whoMissing : null"
            />
          }
          @case ('token') {
            <quader-text-field
              width="name"
              i18n-label="@@explain-page.token"
              label="Token ID"
              name="token"
              i18n-hint="@@explain-page.token-hint"
              hint="The ID a list of tokens shows, never the token itself."
              [(value)]="token"
              [error]="missing() === 'who' ? whoMissing : null"
            />
            <quader-agent-mark [on]="marks.has('token')" />
          }
        }
      </div>
      <div class="fields">
        <quader-select-field i18n-label="@@explain-page.action" label="Action" name="action" [options]="actionOptions" [(value)]="action" />
        <quader-agent-mark [on]="marks.has('actions')" />
        <quader-text-field
          width="name"
          i18n-label="@@explain-page.repository"
          label="Repository"
          name="repository"
          i18n-hint="@@explain-page.repository-hint"
          hint="Its project and key, such as web/npm-internal."
          [(value)]="repository"
          [error]="missing() === 'repository' ? repositoryMissing : null"
        />
        <quader-agent-mark [on]="marks.has('repository')" />
        <quader-text-field width="name" i18n-label="@@explain-page.package" label="Package (optional)" name="package" [(value)]="packageName" />
        <quader-agent-mark [on]="marks.has('package')" />
      </div>
      <quader-disclosure [inline]="true" i18n-heading="@@explain-page.advanced" heading="Advanced" [(expanded)]="advanced">
        <div class="fields advanced">
          <quader-text-field
            width="full"
            i18n-label="@@explain-page.path"
            label="Path instead of a package"
            name="path"
            [(value)]="path"
          />
          <quader-agent-mark [on]="marks.has('path')" />
          <quader-text-field
            width="name"
            i18n-label="@@explain-page.endpoint"
            label="Limit to an endpoint"
            name="endpoint"
            i18n-help="@@explain-page.endpoint-help"
            help="Apply the exposure rules of this endpoint, as a request through it meets them. Without one, no exposure rule is applied."
            [(value)]="endpoint"
          />
          <quader-agent-mark [on]="marks.has('endpoint')" />
        </div>
      </quader-disclosure>
      <p class="submit">
        <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@explain-page.ask">Explain</button>
      </p>
    </form>

    @if (failure(); as e) {
      <quader-error-notice [error]="e" (retry)="ask()" />
    } @else if (answer(); as a) {
      <section class="answer" aria-labelledby="explain-answer-heading">
        <h2 id="explain-answer-heading" i18n="@@explain-page.answer">Answer</h2>
        <quader-explanation [answer]="a" />
        <p>
          <button class="btn btn-tertiary" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="ask()" i18n="@@why.ask-again">
            Ask again
          </button>
        </p>
      </section>
    } @else if (busy()) {
      <quader-loading i18n="@@explain-page.loading">Asking why.</quader-loading>
    }

    @if (holders(); as h) {
      <!-- Who holds which permission on the coordinate asked about (Q-UI-1815): the page's answer while no one is named, a detail below
           the answer once someone is. -->
      <quader-disclosure
        class="holders"
        i18n-heading="@@holders.heading"
        heading="Who has access"
        [hint]="holdersHint"
        [(expanded)]="holdersOpen"
        data-testid="holders-section"
      >
        <quader-access-holders [question]="h" [action]="params().action ?? 'read'" [endpoint]="params().endpoint" [visible]="holdersOpen()" />
      </quader-disclosure>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .question {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-5);
    }
    .fields {
      display: flex;
      flex-wrap: wrap;
      align-items: flex-start;
      gap: 0 var(--quader-space-4);
    }
    .fields > * {
      flex: 0 1 auto;
      inline-size: auto;
      min-inline-size: 0;
      max-inline-size: 100%;
    }
    .fields quader-principal-field {
      inline-size: auto;
      flex: 0 1 20rem;
    }
    .fields.advanced {
      margin-block-start: var(--quader-space-2);
    }
    .fields.advanced quader-text-field[width='full'] {
      flex: 1 1 24rem;
    }
    .submit {
      margin: var(--quader-space-2) 0 0;
    }
    .answer {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-3);
    }
    .answer h2 {
      margin: 0;
    }
    .answer p {
      margin: 0;
    }
    .holders {
      display: block;
      margin-block-start: var(--quader-space-6);
    }
  `,
})
export class ExplainPage {
  private readonly api = inject(ExplainApi);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);

  protected readonly heading = $localize`:@@explain-page.heading:Explain access`;
  protected readonly intro = $localize`:@@explain-page.intro:Why a person, a group, a service account, a CI mapping or a token can or cannot act on a repository.`;
  protected readonly whoMissing = $localize`:@@explain-page.who-missing:Choose who to explain.`;
  protected readonly repositoryMissing = $localize`:@@explain-page.repository-missing:Name the repository as project/key.`;
  protected readonly mappingHint = $localize`:@@explain-page.mapping-hint:Name the repository first: its project's CI mappings are offered.`;
  protected readonly holdersHint = $localize`:@@holders.hint-heading:Every person, group, service account and CI mapping that holds a permission here, and through what.`;
  protected readonly principalKinds = PRINCIPAL_KINDS;
  protected readonly mappingKinds = MAPPING_KINDS;
  protected readonly whoOptions: readonly SelectOption[] = [
    { value: 'principal', label: $localize`:@@explain-page.who.principal:A person, group or service account` },
    { value: 'mapping', label: $localize`:@@explain-page.who.mapping:A CI mapping` },
    { value: 'token', label: $localize`:@@explain-page.who.token:A token` },
    { value: 'anonymous', label: $localize`:@@explain-page.who.anonymous:An anonymous visitor` },
  ];
  protected readonly actionOptions: readonly SelectOption[] = EXPLAIN_ACTIONS.map((a) => ({ value: a, label: a }));

  /** The question of the address. */
  protected readonly params = toSignal(
    this.route.queryParamMap.pipe(
      map(
        (q): ExplainParams => ({
          principal: q.get('principal') ?? undefined,
          token: q.get('token') ?? undefined,
          repository: q.get('repository') ?? undefined,
          package: q.get('package') ?? undefined,
          path: q.get('path') ?? undefined,
          action: q.get('action') ?? undefined,
          endpoint: q.get('endpoint') ?? undefined,
        }),
      ),
    ),
    { initialValue: {} as ExplainParams },
  );

  protected readonly who = signal<ExplainWho>('principal');
  protected readonly principal = signal('');
  protected readonly token = signal('');
  protected readonly action = signal<string>('read');
  protected readonly repository = signal('');
  protected readonly packageName = signal('');
  protected readonly path = signal('');
  protected readonly endpoint = signal('');
  protected readonly advanced = signal(false);
  /** A question was asked since the subject was chosen: the fields say from then on, as they change, what the question lacks. */
  private readonly attempted = signal(false);
  /** What the question lacks (a subject, or a repository to list who has access to), checked live once a question was asked. */
  protected readonly missing = computed<'who' | 'repository' | null>(() => {
    if (!this.attempted()) return null;
    const p = this.paramsOfFields();
    const repository = !!p.repository && /^[^/]+\/[^/]+$/.test(p.repository);
    // A repository without anyone to explain lists who has access to it (Q-UI-1815); without a repository nothing is asked.
    if (!this.complete(p) && !repository) return 'who';
    return repository ? null : 'repository';
  });
  /** Who has access is open while the address names no one to explain, and folded below an answer (Q-UI-1815). */
  protected readonly holdersOpen = signal(false);
  /** The coordinate of the address whose holders the page lists: a repository named as project/key, and its package or path. */
  protected readonly holders = computed<HoldersQuestion | null>(() => {
    const p = this.params();
    if (!p.repository || !/^[^/]+\/[^/]+$/.test(p.repository)) return null;
    return { repository: p.repository, package: p.package || undefined, path: p.package ? undefined : p.path || undefined };
  });

  protected readonly answer = signal<PermissionExplanation | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  /** The question last asked, for **Ask again**. */
  private asked: ExplainRequest | null = null;

  protected readonly principalValue = computed(() => (this.principal() ? [this.principal()] : []));
  /** The project of the repository named, whose CI mappings the mapping field offers. */
  protected readonly project = computed(() => {
    const r = this.repository().trim();
    const at = r.indexOf('/');
    return at > 0 ? r.slice(0, at) : null;
  });

  /**
   * The assistant's fill of the question (R-AGENT-011): the subject by its reference (the field shows it, as a link of the admin area
   * fills it in) or a token by its ID, the one action, the repository, a package or a path and an endpoint; the person asks it with Explain.
   */
  protected readonly marks = agentFill(
    'explainPermissions',
    {
      principal: {
        read: () => (this.who() === 'anonymous' ? 'anonymous' : this.principal()),
        write: (v) => {
          if (v === 'anonymous') {
            this.setWho('anonymous');
            return null;
          }
          if (typeof v !== 'string' || !/^(user|group|sa|ci):\S/.test(v) || v.length > 300) {
            return 'a reference: user:<name>, group:<name>, sa:<name>, a CI mapping ci:<issuer>/<project>/<name>, or anonymous';
          }
          this.setWho(v.startsWith('ci:') ? 'mapping' : 'principal');
          this.principal.set(v);
          return null;
        },
      },
      token: {
        read: () => (this.who() === 'token' ? this.token() : ''),
        write: (v) => {
          if (typeof v !== 'string' || !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(v)) return "a token's ID, a UUID as a list of tokens shows it";
          this.setWho('token');
          this.token.set(v);
          return null;
        },
      },
      actions: {
        read: () => [this.action()],
        write: (v) => {
          if (!Array.isArray(v) || v.length !== 1 || !(EXPLAIN_ACTIONS as readonly unknown[]).includes(v[0])) return `a list of one action of ${EXPLAIN_ACTIONS.join(', ')}`;
          this.action.set(v[0] as string);
          return null;
        },
      },
      repository: text(this.repository, { max: 97 }),
      package: text(this.packageName, { max: 1024 }),
      path: text(this.path, { max: 2048, open: () => this.advanced.set(true) }),
      endpoint: text(this.endpoint, { max: 63, open: () => this.advanced.set(true) }),
    },
    { values: () => requestOf(this.paramsOfFields()) ?? {} },
  );

  constructor() {
    // The address is the question: the fields take it, and a complete one is asked (an entry point's link, a reload, Back).
    effect(() => {
      const p = this.params();
      untracked(() => {
        this.who.set(whoOf(p));
        this.principal.set(p.principal && p.principal !== 'anonymous' ? p.principal : '');
        this.token.set(p.token ?? '');
        this.action.set(p.action ?? 'read');
        this.repository.set(p.repository ?? '');
        this.packageName.set(p.package ?? '');
        this.path.set(p.path ?? '');
        this.endpoint.set(p.endpoint ?? '');
        if (p.path || p.endpoint) this.advanced.set(true);
        this.holdersOpen.set(!this.complete(p));
        const request = requestOf(p);
        if (request && this.complete(p)) void this.run(request);
        else {
          this.answer.set(null);
          this.failure.set(null);
        }
      });
    });
  }

  protected setWho(value: string): void {
    this.who.set(value as ExplainWho);
    this.principal.set('');
    this.attempted.set(false);
  }

  /** A question names its subject: a principal, a token, or the visitor; the explainer of the admin area never asks for the caller. */
  private complete(p: ExplainParams): boolean {
    return !!(p.principal || p.token);
  }

  /** The fields as the address's question. */
  private paramsOfFields(): ExplainParams {
    const who = this.who();
    return {
      principal: who === 'anonymous' ? 'anonymous' : who === 'token' ? undefined : this.principal() || undefined,
      token: who === 'token' ? this.token().trim() || undefined : undefined,
      action: this.action(),
      repository: this.repository().trim() || undefined,
      package: this.packageName().trim() || undefined,
      path: this.packageName().trim() ? undefined : this.path().trim() || undefined,
      endpoint: this.endpoint().trim() || undefined,
    };
  }

  protected submit(event: Event): void {
    event.preventDefault();
    this.attempted.set(true);
    if (this.missing()) return;
    const p = this.paramsOfFields();
    const queryParams: Record<string, string | null> = {};
    for (const k of ['principal', 'token', 'action', 'repository', 'package', 'path', 'endpoint'] as const) queryParams[k] = p[k] ?? null;
    const same = this.complete(p) && JSON.stringify(requestOf(p)) === JSON.stringify(this.asked);
    // The same question again is asked again; a new one goes into the address, which asks it.
    if (same) void this.ask();
    else void this.router.navigate([], { relativeTo: this.route, queryParams });
  }

  protected async ask(): Promise<void> {
    if (this.asked) await this.run(this.asked);
  }

  private async run(request: ExplainRequest): Promise<void> {
    this.asked = request;
    this.busy.set(true);
    try {
      const answer = await this.api.explain(request);
      if (this.asked === request) {
        this.answer.set(answer);
        this.failure.set(null);
      }
    } catch (e) {
      if (this.asked === request) {
        this.answer.set(null);
        this.failure.set(asApiError(e));
      }
    } finally {
      if (this.asked === request) this.busy.set(false);
    }
  }
}
