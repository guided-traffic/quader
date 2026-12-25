import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { OutboundProxiesApi, OutboundProxyScope } from '../../api/outbound-proxies-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { TextField } from '../../shared/access/fields';
import { Confirm } from '../../shared/confirm-dialog';
import { DraftStore } from '../../shared/drafts';
import { ErrorNotice } from '../../shared/error-notice';
import { ErrorSummary, SummaryItem, fieldMessage } from '../../shared/field-errors';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { Help } from '../../shared/ui/help';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { scopeWord } from './outbound-proxies-page';
import {
  DraftProblem,
  KeptProxyDraft,
  ProxyDraft,
  SCOPES,
  bypassOf,
  draftOf,
  draftProblems,
  emptyDraft,
  inputOf,
  keptOf,
  passwordAskedAgain,
  patchOf,
  restoredFrom,
  sameDraft,
} from './outbound-proxy-model';
import { AgentForms, AgentMark, lacks, openWhen } from '../../shared/agent-fill';
import { FillField, agentFill, guarded } from '../../shared/agent-fill-map';

/**
 * The editor of a named outbound proxy (repositories-and-proxy.md R-REPO-037, Q-UI-2081), a page of Settings › Outbound proxies: its name
 * (fixed once created), its address, the user and the password of `Proxy-Authorization` (write-only: a stored one is kept unless a new
 * one is typed or its removal is ticked), the scopes it is the default for, and, in **Details**, the hosts reached without it. A stored
 * proxy names the remote repositories that use it. A reader without `settings:write` sees it read only. **Delete** asks first; a proxy a
 * remote repository names is refused with the repositories named (`409 proxy_in_use`), shown whole. A save needs a recent sign-in: the
 * entries wait as a draft of the page without the password, which is asked for again (Q-API-1400).
 */
@Component({
  selector: 'quader-outbound-proxy-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AgentMark, Busy, Disclosure, ErrorNotice, ErrorSummary, Help, Loading, PageHeader, RouterLink, TextField],
  template: `
    <quader-page-header [heading]="title()" [name]="!creating()">
      @if (!creating() && canWrite() && loaded()) {
        <ng-container actions>
          <button class="btn btn-danger" type="button" data-testid="proxy-delete" [disabled]="busy()" [quaderBusy]="busy()" (click)="remove()" i18n="@@proxy.delete">
            Delete
          </button>
        </ng-container>
      }
    </quader-page-header>
    @if (loadFailure(); as f) {
      <quader-error-notice [error]="f" (retry)="loadFailure.retry()" />
    } @else if (!ready()) {
      <quader-loading size="page" i18n="@@proxy.loading">Loading the outbound proxy.</quader-loading>
    } @else {
      @let d = draft();
      <form data-agent-form="createOutboundProxy updateOutboundProxy" class="proxy-editor" (submit)="save($event)" novalidate>
        <quader-error-summary [items]="summary()" [error]="saveFailure()" />
        @if (saveFailure(); as f) {
          @if (f.refusedFields.size === 0) {
            <quader-error-notice [error]="f" />
          }
        }
        @if (actFailure(); as f) {
          <quader-error-notice [error]="f" />
        }
        <fieldset class="plain" [disabled]="!canWrite()">
          @if (creating()) {
            <div id="proxy-name">
              <quader-text-field
                [label]="nameLabel"
                [hint]="nameHint"
                width="name"
                name="name"
                [required]="true"
                [value]="d.name"
                (valueChange)="set({ name: $event })"
                [error]="ownProblem('name')" [refusal]="saveFailure()" pointer="/name"
              />
              <quader-agent-mark [on]="marks.has('name')" />
            </div>
          }
          <div id="proxy-url">
            <quader-text-field
              [label]="urlLabel"
              [hint]="urlHint"
              width="full"
              name="proxyUrl"
              [required]="true"
              [value]="d.url"
              (valueChange)="set({ url: $event })"
              [error]="ownProblem('url')" [refusal]="saveFailure()" pointer="/proxyUrl"
            />
            <quader-agent-mark [on]="marks.has('proxyUrl')" />
          </div>
          <div id="proxy-username">
            <quader-text-field
              [label]="usernameLabel"
              [help]="usernameHelp"
              width="name"
              name="username"
              [value]="d.username"
              (valueChange)="set({ username: $event })"
              [error]="ownProblem('username')" [refusal]="saveFailure()" pointer="/username"
            />
            <quader-agent-mark [on]="marks.has('username')" />
          </div>
          <div id="proxy-password">
            <quader-text-field
              [label]="passwordLabel"
              type="password"
              width="name"
              name="password"
              autocomplete="new-password"
              [secret]="true"
              [hint]="passwordHint()"
              [value]="d.password"
              (valueChange)="set({ password: $event })"
              [error]="ownProblem('password')" [refusal]="saveFailure()" pointer="/password"
            />
            @if (passwordLost() && d.password === '') {
              <p class="hint warn-line" data-testid="proxy-password-lost">
                <span class="material-icons inline warn" aria-hidden="true">warning</span
                ><span i18n="@@proxy.password.lost">The password you typed was not kept while you signed in again: type it again.</span>
              </p>
            } @else if (askedAgain()) {
              <p class="hint warn-line" data-testid="proxy-password-again">
                <span class="material-icons inline warn" aria-hidden="true">warning</span
                ><span i18n="@@proxy.password.again">The stored password was given for another address: type it again, or remove it.</span>
              </p>
            }
            @if (d.passwordStored !== 'none' && d.password === '') {
              <label class="check-row">
                <input type="checkbox" [checked]="d.clearPassword" (change)="set({ clearPassword: $any($event.target).checked })" />
                <span i18n="@@proxy.password.clear">Remove the stored password</span>
              </label>
            }
          </div>

          <fieldset class="editor-section" id="proxy-defaults">
            <legend class="section-legend"
              ><span class="help-anchor" i18n="@@proxy.defaults">Default for</span><quader-help [text]="defaultsHelp" [about]="defaultsName"
            /></legend>
            @for (s of scopes; track s) {
              <label class="check-row">
                <input type="checkbox" [attr.data-scope]="s" [checked]="d.defaults.includes(s)" (change)="toggleScope(s, $any($event.target).checked)" />
                <span>{{ scope(s) }}</span>
              </label>
              <p class="hint scope-hint">{{ scopeHint(s) }}</p>
            }
            @if (problemText('defaults'); as e) {
              <p class="field-error">{{ e }}</p>
            }
            <quader-agent-mark [on]="marks.has('defaultScopes')" />
          </fieldset>

          <quader-disclosure class="proxy-details" i18n-heading="@@proxy.details" heading="Details" [level]="2" [(expanded)]="detailsOpen">
            <div id="proxy-bypass">
              <quader-text-field
                [label]="bypassLabel"
                [hint]="bypassHint"
                [help]="bypassHelp"
                type="textarea"
                width="full"
                [grow]="true"
                [minRows]="2"
                name="bypassHosts"
                [value]="d.bypass"
                (valueChange)="set({ bypass: $event })"
                [error]="ownProblem('bypass')" [refusal]="saveFailure()" pointer="/bypassHosts"
              />
              <quader-agent-mark [on]="marks.has('bypassHosts')" />
            </div>
          </quader-disclosure>
        </fieldset>

        @if (!creating()) {
          <section class="editor-section" aria-labelledby="proxy-used-by">
            <h2 class="section-legend" id="proxy-used-by" i18n="@@proxy.used-by">Used by</h2>
            @if (repositories().length === 0) {
              <p class="hint" i18n="@@proxy.used-by.none">No remote repository names this proxy.</p>
            } @else {
              <ul class="plain used-by" data-testid="proxy-used-by">
                @for (r of repositories(); track r) {
                  <li><a [routerLink]="repositoryLink(r)" translate="no">{{ r }}</a></li>
                }
              </ul>
            }
          </section>
        }

        @if (canWrite()) {
          <div class="form-actions">
            <button class="btn btn-confirm" type="submit" data-testid="proxy-save" [disabled]="busy()" [quaderBusy]="busy()">
              @if (creating()) {
                <ng-container i18n="@@proxy.create">Create outbound proxy</ng-container>
              } @else {
                <ng-container i18n="@@proxy.save">Save changes</ng-container>
              }
            </button>
            <a class="btn btn-tertiary" routerLink="/admin/settings/outbound-proxies" i18n="@@proxy.cancel">Cancel</a>
          </div>
        }
      </form>
    }
  `,
  styles: `
    .proxy-editor {
      max-inline-size: var(--quader-settings-measure);
    }
    fieldset.plain {
      margin: 0;
      padding: 0;
      border: 0;
      min-inline-size: 0;
    }
    .editor-section {
      margin: var(--quader-space-5) 0;
      padding: 0;
      border: 0;
      min-inline-size: 0;
    }
    .section-legend {
      margin-block-end: var(--quader-space-2);
      font-size: 1rem;
      font-weight: 600;
    }
    .check-row {
      display: flex;
      align-items: center;
      gap: var(--quader-space-2);
    }
    .scope-hint {
      margin: 0 0 var(--quader-space-2);
      padding-inline-start: calc(1rem + var(--quader-space-2));
    }
    .warn-line {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin: 0 0 var(--quader-space-2);
    }
    ul.used-by {
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .field-error {
      margin: 0 0 var(--quader-space-2);
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
    .form-actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-5);
    }
  `,
})
export class OutboundProxyEditor implements HasUnsavedChanges {
  private readonly api = inject(OutboundProxiesApi);
  private readonly session = inject(SessionStore);
  private readonly router = inject(Router);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);
  private readonly drafts = inject(DraftStore);

  /** Route parameter: the proxy's name; absent for a new proxy. */
  readonly name = input<string | undefined>();

  protected readonly creating = computed(() => this.name() === undefined);
  protected readonly canWrite = computed(() => this.session.has('settings:write'));
  protected readonly title = computed(() => this.name() ?? $localize`:@@proxy.new-title:New outbound proxy`);

  protected readonly load = resource({
    params: () => this.name(),
    loader: ({ params }) => this.api.get(params),
  });
  protected readonly loadFailure = failureOf(this.load);
  protected readonly loaded = computed(() => valueOf(this.load) !== undefined);
  protected readonly ready = computed(() => this.creating() || this.loaded());
  protected readonly repositories = computed(() => valueOf(this.load)?.proxy.repositories ?? []);

  private readonly base = signal<ProxyDraft>(emptyDraft());
  private etag = '';
  protected readonly draft = signal<ProxyDraft>(emptyDraft());
  protected readonly busy = signal(false);
  protected readonly tried = signal(false);
  protected readonly detailsOpen = signal(false);
  /** The restored draft had a password, which no draft keeps (R-UI-043): it is typed again. */
  protected readonly passwordLost = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);
  protected readonly actFailure = signal<ApiError | null>(null);
  protected readonly scopes = SCOPES;

  constructor() {
    inject(AgentForms).registerOpener(
      'deleteOutboundProxy',
      openWhen(
        () => this.remove(),
        () => (this.creating() ? 'A proxy that is not saved yet has nothing to delete.' : this.canWrite() ? null : lacks('settings:write')),
      ),
      inject(DestroyRef),
    );
    effect(() => {
      const l = valueOf(this.load);
      if (!l && !this.creating()) return;
      untracked(() => {
        if (l) {
          this.base.set(draftOf(l.proxy));
          this.etag = l.etag;
          this.draft.set(this.base());
        }
        this.restoreDraft();
        // A proxy that bypasses hosts shows them: the details are not hidden from whoever reads what the proxy does.
        if (this.draft().bypass !== '') this.detailsOpen.set(true);
      });
    });
    // A server error at the bypass patterns opens the details that hold them.
    effect(() => {
      if (this.saveFailure()?.fieldErrors.has('/bypassHosts') || this.problems().some((p) => p.field === 'bypass')) {
        untracked(() => this.detailsOpen.set(true));
      }
    });
  }

  /**
   * The assistant's fill of the new proxy or of the stored one's changes (R-AGENT-011, R-AGENT-014), by the request's members; the
   * password is the user's to type. The form is known once the route's name is bound; the marks go with the save.
   */
  protected readonly marks = agentFill(
    () => (this.creating() ? 'createOutboundProxy' : 'updateOutboundProxy'),
    {
      name: guarded(this.draftText('name'), () => (this.creating() ? null : "no value for a stored proxy: the name is the proxy's key and stays")),
      proxyUrl: this.draftText('url'),
      username: this.draftText('username'),
      bypassHosts: {
        read: () => bypassOf(this.draft()),
        write: (v) => {
          if (!Array.isArray(v) || !v.every((h) => typeof h === 'string')) return 'a list of host patterns';
          this.detailsOpen.set(true);
          this.set({ bypass: v.join('\n') });
          return null;
        },
      },
      defaultScopes: {
        read: () => this.draft().defaults,
        write: (v) => {
          if (!Array.isArray(v) || !v.every((x) => (SCOPES as readonly unknown[]).includes(x))) return `a list of ${SCOPES.join(', ')}`;
          this.set({ defaults: SCOPES.filter((x) => v.includes(x)) });
          return null;
        },
      },
    },
    {
      // The password is never among the values the model reads.
      values: () => Object.fromEntries(Object.entries(inputOf(this.draft())).filter(([k]) => k !== 'password')),
      closed: () => {
        if (!this.canWrite()) return lacks('settings:write');
        return this.ready() ? null : 'The page has not read the proxy yet.';
      },
    },
  );

  /** The entries kept over a sign-in the save asked for fill the form again (R-UI-042); the baseline stays the stored proxy. */
  private restoreDraft(): void {
    if (!this.canWrite()) return;
    const kept = this.drafts.take<KeptProxyDraft>();
    if (!kept) return;
    this.draft.set(restoredFrom(this.base(), kept));
    this.passwordLost.set(kept.passwordTyped);
    this.notifier.status($localize`:@@proxy.draft-restored:Your entries were restored. Save the proxy again.`);
  }

  private draftText(key: 'name' | 'url' | 'username'): FillField {
    return {
      read: () => this.draft()[key].trim(),
      write: (v) => {
        if (typeof v !== 'string') return 'a text';
        this.set({ [key]: v });
        return null;
      },
    };
  }

  protected readonly askedAgain = computed(() => passwordAskedAgain(this.base(), this.draft()));
  protected readonly problems = computed<readonly DraftProblem[]>(() => (this.tried() ? draftProblems(this.draft(), this.creating()) : []));
  /** The server's field problems by the form's field, the first of each. */
  private readonly serverProblems = computed(() => {
    const out = new Map<Field, { readonly message: string; readonly pointer: string }>();
    for (const [pointer, problem] of this.saveFailure()?.fieldErrors ?? []) {
      const field = FIELD_OF[pointer.split('/')[1] ?? ''] ?? 'url';
      if (!out.has(field)) out.set(field, { message: fieldMessage(problem), pointer });
    }
    return out;
  });
  /** The answer's lines carry their pointer: a change at the field settles the refusal, and the line leaves (Q-UI-2558). */
  protected readonly summary = computed<readonly SummaryItem[]>(() => [
    ...this.problems().map((p) => ({ label: this.fieldLabel(p.field), message: problemWords(p), targetId: `proxy-${p.field}` })),
    ...[...this.serverProblems()].map(([field, p]) => ({ label: this.fieldLabel(field), message: p.message, targetId: `proxy-${field}`, pointer: p.pointer })),
  ]);

  protected readonly nameLabel = $localize`:@@proxy.name:Name`;
  protected readonly nameHint = $localize`:@@proxy.name-hint:Lower-case letters, digits, dots, hyphens and underscores, at most 64.`;
  protected readonly urlLabel = $localize`:@@proxy.url:Address`;
  protected readonly urlHint = $localize`:@@proxy.url-hint:The proxy's scheme, host and port, such as http://egress.example.com:3128.`;
  protected readonly usernameLabel = $localize`:@@proxy.username:Username`;
  protected readonly usernameHelp = $localize`:@@proxy.username-help:Sent to the proxy alone, with the password, as Proxy-Authorization; an upstream never sees it. Empty for a proxy that asks for none.`;
  protected readonly passwordLabel = $localize`:@@proxy.password:Password`;
  protected readonly defaultsName = $localize`:@@proxy.defaults:Default for`;
  protected readonly defaultsHelp = $localize`:@@proxy.defaults-help:What uses this proxy without naming it. Each can have one default; a remote repository can name another proxy, or none, in its upstream details.`;
  protected readonly bypassLabel = $localize`:@@proxy.bypass:Hosts reached without the proxy`;
  protected readonly bypassHint = $localize`:@@proxy.bypass-hint:One host or pattern per line, such as *.internal.example.com.`;
  protected readonly bypassHelp = $localize`:@@proxy.bypass-help:A host that matches is connected to directly. Quader's rules of which addresses it may reach apply either way.`;

  protected readonly passwordHint = computed(() => {
    switch (this.draft().passwordStored) {
      case 'sealed':
        return $localize`:@@proxy.password.stored:A password is stored. Type a new one to replace it.`;
      case 'reference':
        return $localize`:@@proxy.password.reference:The password is read from a file of the installation. Type one to store it instead.`;
      default:
        return '';
    }
  });

  protected scope(s: OutboundProxyScope): string {
    return scopeWord(s);
  }

  protected scopeHint(s: OutboundProxyScope): string {
    return s === 'repositories'
      ? $localize`:@@proxy.scope.repositories-hint:Remote repositories whose outbound proxy is the installation default.`
      : $localize`:@@proxy.scope.system-hint:What else Quader fetches from the internet: vulnerability data, sign-in keys of identity providers and CI systems.`;
  }

  /** The form's own problem of a field, once a save was tried; its shared field shows the answer's at its pointer before it (Q-UI-2562). */
  protected ownProblem(field: Field): string | null {
    const p = this.problems().find((x) => x.field === field);
    return p ? problemWords(p) : null;
  }

  protected problemText(field: Field): string | null {
    return this.ownProblem(field) ?? this.serverProblems().get(field)?.message ?? null;
  }

  private fieldLabel(field: Field): string {
    switch (field) {
      case 'name':
        return this.nameLabel;
      case 'url':
        return this.urlLabel;
      case 'username':
        return this.usernameLabel;
      case 'password':
        return this.passwordLabel;
      case 'defaults':
        return this.defaultsName;
      case 'bypass':
        return this.bypassLabel;
    }
  }

  protected set(change: Partial<ProxyDraft>): void {
    this.draft.update((d) => ({ ...d, ...change }));
  }

  protected toggleScope(s: OutboundProxyScope, on: boolean): void {
    this.draft.update((d) => ({ ...d, defaults: SCOPES.filter((x) => (x === s ? on : d.defaults.includes(x))) }));
  }

  protected repositoryLink(r: string): string[] {
    const slash = r.indexOf('/');
    return ['/projects', r.slice(0, slash), 'repositories', r.slice(slash + 1), 'settings'];
  }

  hasUnsavedChanges(): boolean {
    return this.canWrite() && !this.busy() && !sameDraft(this.base(), this.draft());
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    this.tried.set(true);
    if (this.problems().length > 0 || this.busy()) return;
    this.busy.set(true);
    this.saveFailure.set(null);
    this.actFailure.set(null);
    try {
      const name = this.name();
      const saved =
        name === undefined
          ? await this.api.create(inputOf(this.draft()))
          : await this.api.update(name, patchOf(this.base(), this.draft()), this.etag);
      const d = draftOf(saved.proxy);
      this.base.set(d);
      this.etag = saved.etag;
      this.draft.set(d);
      this.tried.set(false);
      this.marks.clear();
      this.notifier.status($localize`:@@proxy.saved:Outbound proxy ${saved.proxy.name}:name: saved.`);
      await this.router.navigate(['/admin/settings/outbound-proxies']);
    } catch (e) {
      const error = asApiError(e);
      this.saveFailure.set(error);
      if (error.code === 'reauthentication_required') this.drafts.keep(keptOf(this.draft()));
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove(): Promise<void> {
    const name = this.name();
    if (name === undefined) return;
    const ok = await this.confirm.ask({
      agentForm: 'deleteOutboundProxy',
      title: $localize`:@@proxy.delete.title:Delete the outbound proxy ${name}:name:?`,
      lines: [$localize`:@@proxy.delete.text:What used it as its default connects directly, or through the proxy of the environment where one is configured.`],
      confirmLabel: $localize`:@@proxy.delete.action:Delete outbound proxy`,
    });
    if (!ok) return;
    this.busy.set(true);
    this.actFailure.set(null);
    try {
      await this.api.remove(name, this.etag);
      this.base.set(this.draft());
      this.notifier.status($localize`:@@proxy.deleted:Outbound proxy ${name}:name: deleted.`);
      await this.router.navigate(['/admin/settings/outbound-proxies']);
    } catch (e) {
      this.actFailure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}

/** A field of the form: the problems of the draft's and those the server names. */
type Field = DraftProblem['field'] | 'password' | 'defaults';

/** The form's field of a member the server names in a pointer. */
const FIELD_OF: Readonly<Record<string, Field>> = {
  name: 'name',
  proxyUrl: 'url',
  username: 'username',
  password: 'password',
  bypassHosts: 'bypass',
  defaultScopes: 'defaults',
};

function problemWords(p: DraftProblem): string {
  switch (p.kind) {
    case 'name':
      return $localize`:@@proxy.problem.name:Enter a name of lower-case letters, digits, dots, hyphens and underscores, at most 64.`;
    case 'url':
      return $localize`:@@proxy.problem.url:Enter an http:// or https:// address with a host and a port.`;
    case 'url-port':
      return $localize`:@@proxy.problem.url-port:Enter the proxy's port, such as :3128.`;
    case 'username':
      return $localize`:@@proxy.problem.username:A username has no colon and no line break.`;
    case 'bypass-many':
      return $localize`:@@proxy.problem.bypass-many:At most 256\u00a0hosts.`;
  }
}
