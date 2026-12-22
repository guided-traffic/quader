import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { AgentMark } from '../agent-fill';
import { FillField, agentFill, flag, texts, unless } from '../agent-fill-map';
import { Checkbox } from '../ui/checkbox';
import { ApiError } from '../../api/problem';
import { Endpoint, EndpointsApi } from '../../api/endpoints-api';
import { CreateTokenRequest, TokenScope, TokenScopeAccount, TokenWarning, TokensApi } from '../../api/tokens-api';
import { SessionStore } from '../../core/session-store';
import { SelectField, SelectOption, TextField } from './fields';
import { SettlesOnEdit } from '../field-edit';
import { fieldMessage } from '../field-errors';
import { ErrorNotice } from '../error-notice';
import { asApiError } from '../paged-resource';
import { Busy } from '../ui/busy';
import { Loading } from '../ui/loading';

export const TOKEN_ACTIONS = ['read', 'annotate', 'deploy', 'overwrite', 'delete', 'manage'] as const;
type TokenAction = (typeof TOKEN_ACTIONS)[number];

/** The three things a token can be (Q-UI-213): everything on the installation, the owner's repository permissions, or a list. */
export type TokenScopeChoice = 'admin' | 'inherit' | 'restricted';

const DAY = 86_400;

/** The pause after the last keystroke before the scope is checked, as the policy editor's preview waits (R-UI-027). */
export const SCOPE_CHECK_DEBOUNCE_MS = 500;

/** The sentence of a warning of the scope while the token does not exist yet (Q-AUTHZ-459). */
export function tokenScopeWarningText(w: TokenWarning): string {
  switch (w.code) {
    case 'package_patterns_hide_index':
      return $localize`:@@token-form.package-patterns-hide-index:This scope reads a Debian, RPM or Alpine repository by package: APT, dnf and apk would get no index of it through this token and install nothing from it. Let the scope read such a repository whole, without package patterns.`;
    default:
      return w.detail;
  }
}

/** Lifetime choices; the numbers are seconds, `default` leaves the server's default, `0` never expires. */
const PRESET_SECONDS: Readonly<Record<string, number>> = {
  d7: 7 * DAY,
  d30: 30 * DAY,
  d90: 90 * DAY,
  d365: 365 * DAY,
};

/** The non-secret part of the form, for a draft kept across re-authentication (R-UI-042). */
export interface TokenDraft {
  /** The name of a technical token (R-AUTH-045); empty for every other form. */
  readonly name?: string;
  /** The public key of an Ollama key (mode `ollama`); empty for every other form. Not secret. */
  readonly publicKey?: string;
  readonly description: string;
  readonly lifetime: string;
  readonly customDate: string;
  readonly scope: TokenScopeChoice;
  readonly repositories: string;
  readonly packages: string;
  readonly actions: readonly string[];
  readonly endpoints: readonly string[];
}

/**
 * What the form creates (R-UI-181): a personal token (`token`, a required description), a technical token of a service account
 * (`technical`: its name first, required, then an optional description), a new secret of a technical token (`secret`: neither,
 * the name is the token's and stays), or an Ollama key (`ollama`, R-UI-284: the server's public key first, then a required
 * description).
 */
export type TokenFormMode = 'token' | 'technical' | 'secret' | 'ollama';

/**
 * The request the form emits: a create of a token, with the name of a technical token in the mode `technical` and the public key of
 * an Ollama server in the mode `ollama`.
 */
export type TokenFormRequest = CreateTokenRequest & { readonly name?: string; readonly publicKey?: string };

/** The one algorithm Ollama signs with (identity-and-authentication.md R-AUTH-049). */
const OLLAMA_KEY = /^ssh-ed25519\s+AAAAC3NzaC1lZDI1NTE5[A-Za-z0-9+/]+={0,2}(?:\s+(.*))?$/;

/**
 * What is wrong with the line pasted as an Ollama server's public key, or null for a line of `ssh-ed25519 AAAA… [comment]`
 * (R-UI-284): a key of another algorithm is refused at the field, before the request, as the server would refuse it.
 */
export function ollamaKeyProblem(line: string): string | null {
  const text = line.trim();
  if (text === '') return $localize`:@@ollama-key.err.empty:Paste the line of the Ollama server's id_ed25519.pub.`;
  if (OLLAMA_KEY.test(text)) return null;
  const algorithm = text.split(/\s+/)[0] ?? '';
  if (/^(ssh-|ecdsa-|sk-)/.test(algorithm)) {
    return $localize`:@@ollama-key.err.algorithm:This is a key of the type ${algorithm}:algorithm:. Ollama signs with its ed25519 key: paste the line of id_ed25519.pub.`;
  }
  return $localize`:@@ollama-key.err.form:Paste the whole line of id_ed25519.pub, which starts with ssh-ed25519 AAAA.`;
}

/** The comment of a public key's line, which often names the server's user and host; '' for none or a line that is no key. */
export function ollamaKeyComment(line: string): string {
  return OLLAMA_KEY.exec(line.trim())?.[1]?.trim() ?? '';
}

/**
 * The create form of a personal token or of a technical token of a service account (R-UI-029, R-UI-026, R-UI-181): description,
 * lifetime (presets, a custom date, or "never" where the owner may have a non-expiring token) and
 * scope (administrator rights for a caller who is one, the owner's repository permissions, or repositories and
 * actions; grammar of R-AUTH-024, Q-UI-213). It
 * validates what it can before the request and shows server field errors next to the fields. The
 * idempotency key is the parent's, generated when the form opens. Where the caller may read the
 * endpoints (`endpoints:read`), the form offers the binding of the token to endpoints
 * (`scope.endpoints`, R-EP-011, Q-UI-91) that accept its type; none chosen leaves the token unbound. While a restricted scope names
 * repositories and package patterns, the form asks the server what a create would warn of (`POST /authz/validate-token-scope`,
 * Q-AUTHZ-459) and shows it under the scope before the token exists.
 */
@Component({
  selector: 'quader-token-form',
  imports: [AgentMark, Busy, Checkbox, ErrorNotice, Loading, SelectField, SettlesOnEdit, TextField],
  template: `
    <form data-agent-form="createToken createServiceAccountTechnicalToken createProjectServiceAccountTechnicalToken createRepositoryServiceAccountTechnicalToken" class="form" (submit)="submit($event)" novalidate [quaderSettles]="failure()">
      @if (mode() === 'technical') {
        <quader-text-field
          width="name"
          i18n-label="@@token-form.name"
          label="Name"
          name="name"
          [(value)]="name"
          [required]="true"
          [error]="check('name')" [refusal]="failure()" pointer="/name"
          i18n-hint="@@token-form.name-hint"
          hint="The system that uses this token, for example nightly-mirror. It cannot be changed."
        />
        <quader-agent-mark [on]="marks.has('name')" />
        <quader-text-field
          width="name"
          i18n-label="@@token-form.description-optional"
          label="Description (optional)"
          name="description"
          [(value)]="description"
          [error]="check('description')" [refusal]="failure()" pointer="/description"
        />
        <quader-agent-mark [on]="marks.has('description')" />
      } @else if (mode() === 'ollama') {
        <!-- The server's public key, then what it is for, filled with the key's comment (R-UI-284). Nothing of it is secret. -->
        <quader-text-field
          width="full"
          i18n-label="@@ollama-key.field.key"
          label="Public key"
          name="publicKey"
          [value]="publicKey()"
          (valueChange)="setPublicKey($event)"
          [required]="true"
          [error]="check('publicKey')" [refusal]="failure()" pointer="/publicKey"
          [hint]="ollamaKeyHint"
        />
        <quader-text-field
          width="name"
          i18n-label="@@token-form.description"
          label="Description"
          name="description"
          [(value)]="description"
          [required]="true"
          [error]="check('description')" [refusal]="failure()" pointer="/description"
          i18n-hint="@@ollama-key.field.description-hint"
          hint="The server the key belongs to, for example gpu-01. The key's comment fills it."
        />
      } @else if (mode() === 'token') {
        <quader-text-field
          width="name"
          i18n-label="@@token-form.description"
          label="Description"
          name="description"
          [(value)]="description"
          [required]="true"
          [error]="check('description')" [refusal]="failure()" pointer="/description"
          i18n-hint="@@token-form.description-hint"
          hint="What the token is for, for example the machine or the job."
        />
        <quader-agent-mark [on]="marks.has('description')" />
      }
      <quader-select-field
        i18n-label="@@token-form.lifetime"
        label="Lifetime"
        name="lifetime"
        [options]="lifetimeOptions()"
        [(value)]="lifetime"
        [error]="check('lifetime')" [refusal]="failure()" pointer="/ttlSeconds"
      />
      <quader-agent-mark [on]="marks.has('ttlSeconds')" />
      @if (lifetimeCapped()) {
        <p class="hint" i18n="@@token-form.life.capped">
          The installation caps the lifetime of service-account tokens. A longer lifetime is refused.
        </p>
      }
      @if (lifetime() === 'custom') {
        <quader-text-field
          width="bytes"
          i18n-label="@@token-form.expires"
          label="Expires on (UTC)"
          name="expires"
          type="date"
          [(value)]="customDate"
          [required]="true"
          [error]="check('customDate')" [refusal]="failure()" pointer="/expiresAt"
        />
        <quader-agent-mark [on]="marks.any('expiresAt', 'ttlSeconds')" />
      }

      <fieldset class="scope">
        <legend i18n="@@token-form.scope">Scope</legend>
        @if (offerAdmin()) {
          <label class="radio">
            <input type="radio" name="scope" [checked]="scopeChoice() === 'admin'" (change)="scopeChoice.set('admin')" />
            <span i18n="@@token-form.scope-admin">Administrator: everything on this installation</span>
          </label>
        }
        <label class="radio">
          <input type="radio" name="scope" [checked]="scopeChoice() === 'inherit'" (change)="scopeChoice.set('inherit')" />
          <span i18n="@@token-form.scope-all">All repository permissions of the owner, without administration</span>
        </label>
        <label class="radio">
          <input type="radio" name="scope" [checked]="restricted()" (change)="scopeChoice.set('restricted')" />
          <span i18n="@@token-form.scope-restricted">Only the repositories and actions below</span>
        </label>
        <quader-agent-mark [on]="marks.any('scope.admin', 'scope.inherit')" />
        @if (restricted()) {
          <quader-text-field
            width="full"
            i18n-label="@@token-form.repositories"
            label="Repositories"
            name="repositories"
            type="textarea"
            [(value)]="repositories"
            [required]="true"
            [error]="check('repositories')" [refusal]="failure()" pointer="/scope/repositories"
            i18n-hint="@@token-form.repositories-hint"
            hint="One project/key or pattern per line, for example web/npm-internal or web/npm-team-*; or a class such as @any-local."
          />
          <quader-text-field
            width="full"
            i18n-label="@@token-form.packages"
            label="Package patterns (optional)"
            name="packages"
            type="textarea"
            [(value)]="packages"
            i18n-hint="@@token-form.packages-hint"
            hint="One pattern per line, for example @team-a/*. Empty means every package."
          />
          <fieldset class="actions" data-pointer="/scope/actions">
            <legend i18n="@@token-form.actions">Actions</legend>
            @for (a of actionList; track a) {
              <quader-checkbox [checked]="actions().includes(a)" (checkedChange)="toggle(a, $event)">{{ a }}</quader-checkbox>
            }
            @if (fieldError('/scope/actions', 'actions'); as text) {
              <p class="field-error">{{ text }}</p>
            }
          </fieldset>
          <quader-agent-mark [on]="marks.has('scope.repositories')" />
          <!-- What a create would warn of, asked while the scope is filled in (Q-AUTHZ-459, R-AUTHZ-045). -->
          <div class="scope-check" role="status">
            @if (checkingScope()) {
              <quader-loading [inline]="true" [status]="false" i18n="@@token-form.scope-checking">Checking the scope.</quader-loading>
            } @else {
              @for (w of scopeWarnings(); track w.pointer) {
                <p class="note">
                  <span class="material-icons" aria-hidden="true">warning</span>
                  <span>{{ scopeWarningText(w) }}</span>
                </p>
              }
            }
          </div>
        }
      </fieldset>

      @if (endpointsFailure(); as e) {
        <!-- Without the endpoints the token could not be bound to one: the failure says so and reads them again (R-UI-216). -->
        <quader-error-notice [error]="e" (retry)="readEndpoints()" />
      }
      @if (endpointNames().length > 0) {
        <fieldset class="endpoints">
          <legend i18n="@@token-form.endpoints">Endpoints</legend>
          <p class="hint" i18n="@@token-form.endpoints-hint">
            Valid only on the endpoints you tick. Tick none and the token is accepted wherever its type is
            accepted. A further endpoint accepts only service-account tokens bound to it.
          </p>
          @for (e of endpointNames(); track e) {
            <quader-checkbox [checked]="endpoints().includes(e)" (checkedChange)="toggleEndpoint(e, $event)">{{ e }}</quader-checkbox>
          }
          <quader-agent-mark [on]="marks.has('scope.endpoints')" />
        </fieldset>
      }

      <div class="row">
        <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()">{{ submitLabel() }}</button>
        <button class="btn btn-tertiary" type="button" (click)="cancelled.emit()" i18n="@@token-form.cancel">
          Cancel
        </button>
      </div>
    </form>
  `,
  styles: `
    .form {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      max-inline-size: 36rem;
    }
    fieldset {
      margin: 0 0 var(--quader-space-3);
      padding: var(--quader-space-2) var(--quader-space-3);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-m);
      inline-size: 100%;
      box-sizing: border-box;
    }
    /* The heading stands in the frame's line: 4 px part the two, and its words start where the group's fields do. */
    legend {
      margin-inline-start: calc(-1 * var(--quader-space-1));
      padding-inline: var(--quader-space-1);
    }
    .hint {
      flex-basis: 100%;
      margin: 0;
      color: var(--quader-text-muted);
      font: var(--quader-type-body-small);
    }
    .actions,
    .endpoints {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-1) var(--quader-space-3);
    }
    /* The radio stands on the middle of its label's first line, also when a narrow screen wraps the label (R-UI-175). */
    .radio {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      min-block-size: 24px;
      margin-block-end: var(--quader-space-1);
    }
    .row {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
    .note {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin: var(--quader-space-2) 0 0;
    }
    .note .material-icons {
      flex: none;
      color: var(--quader-status-warn);
    }
    .field-error {
      flex-basis: 100%;
      margin: 0;
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
  `,
})
export class TokenForm {
  /** Offers "Never expires" (service-account tokens may be non-expiring, R-AUTH-026). */
  readonly allowNonExpiring = input(false);
  /**
   * The lifetime is capped by the installation's maximum for service-account tokens, as for the tokens a
   * project Owner issues (R-AUTHZ-026): the form says so and the server refuses a longer one.
   */
  readonly lifetimeCapped = input(false);
  /** The type of the token this form creates; it decides which endpoints can be offered. */
  readonly tokenType = input<'pat' | 'sat' | 'olk'>('pat');
  /** What the form creates: a personal token, a technical token with its name, or a new secret of one (R-UI-181). */
  readonly mode = input<TokenFormMode>('token');
  /** Offers administrator rights: only for the personal token of a caller who holds the administrator role (Q-UI-213). */
  readonly offerAdmin = input(false);
  readonly submitLabel = input.required<string>();
  readonly busy = input(false);
  /** The last failed submit; its field errors appear next to the fields. */
  readonly failure = input<ApiError | null>(null);
  /** A draft restored after re-authentication. */
  readonly restore = input<TokenDraft | null>(null);
  /**
   * The service account whose technical token the form issues; null for a token of the caller. The scope's warnings count the
   * repositories the token's owner may read (Q-AUTHZ-461).
   */
  readonly account = input<TokenScopeAccount | null>(null);

  readonly submitted = output<TokenFormRequest>();
  readonly cancelled = output<void>();
  /** The current non-secret form content, for the draft kept across re-authentication. */
  readonly draft = output<TokenDraft>();

  private readonly endpointsApi = inject(EndpointsApi);
  private readonly tokensApi = inject(TokensApi);
  private readonly session = inject(SessionStore);

  protected readonly actionList = TOKEN_ACTIONS;
  protected readonly name = signal('');
  protected readonly description = signal('');
  /** The Ollama server's public key line (mode `ollama`). */
  protected readonly publicKey = signal('');
  /** The description the key's comment filled in last: a description the user wrote is never replaced. */
  private filledDescription = '';
  protected readonly ollamaKeyHint = $localize`:@@ollama-key.field.key-hint:The line of the Ollama server's key: ~/.ollama/id_ed25519.pub on macOS, /usr/share/ollama/.ollama/id_ed25519.pub for the Linux service, ${'C:\\Users\\<username>\\.ollama\\id_ed25519.pub'}:windows: on Windows.`;
  protected readonly lifetime = signal('default');
  protected readonly customDate = signal('');
  protected readonly scopeChoice = signal<TokenScopeChoice>('inherit');
  protected readonly restricted = computed(() => this.scopeChoice() === 'restricted');
  protected readonly repositories = signal('');
  protected readonly packages = signal('');
  protected readonly actions = signal<readonly TokenAction[]>(['read']);
  private readonly endpointList = signal<readonly Endpoint[]>([]);
  /**
   * The configured endpoints the token can be bound to: those whose accepted token types include
   * the type of this form. A token bound to any other would work nowhere (R-EP-011); the server
   * refuses it with 422 invalid_scope. Empty when the caller cannot read the endpoints.
   */
  protected readonly endpointNames = computed(() =>
    this.endpointList()
      .filter((e) => !e.inert && e.configuration?.auth.tokenTypes.includes(this.tokenType()))
      .map((e) => e.name),
  );
  protected readonly endpoints = signal<readonly string[]>([]);
  /** The failed read of the endpoints, kept until a read answers (R-UI-216). */
  protected readonly endpointsFailure = signal<ApiError | null>(null);

  /** Reads the endpoints a token can be bound to; the server still checks every name it is given. */
  protected readEndpoints(): void {
    this.endpointsApi.list().then(
      (list) => {
        this.endpointsFailure.set(null);
        this.endpointList.set(list);
      },
      (e: unknown) => this.endpointsFailure.set(asApiError(e)),
    );
  }
  /** The form's own checks of the values, by field; shown from the first attempt to submit on, live, as the values change. */
  private readonly checks = computed<Readonly<Record<string, string>>>(() => {
    const errors: Record<string, string> = {};
    const description = this.description().trim();
    const name = this.name().trim();
    if ((this.mode() === 'token' || this.mode() === 'ollama') && !description) {
      errors['description'] = $localize`:@@token-form.err.description:Enter a description.`;
    }
    const keyProblem = this.mode() === 'ollama' ? ollamaKeyProblem(this.publicKey()) : null;
    if (keyProblem !== null) errors['publicKey'] = keyProblem;
    if (this.mode() === 'technical' && !/^[a-z0-9][a-z0-9-]{0,62}$/.test(name)) {
      errors['name'] = $localize`:@@token-form.err.name:Enter the name of the system: lower-case letters, digits and -, for example nightly-mirror.`;
    }
    const lifetime = this.lifetime();
    if (lifetime === 'custom' && !/^\d{4}-\d{2}-\d{2}$/.test(this.customDate())) {
      errors['customDate'] = $localize`:@@token-form.err.date:Pick the expiry date.`;
    }
    const repositories = lines(this.repositories());
    if (this.restricted()) {
      if (repositories.length === 0) {
        errors['repositories'] = $localize`:@@token-form.err.repositories:Name at least one repository.`;
      }
      if (this.actions().length === 0) {
        errors['actions'] = $localize`:@@token-form.err.actions:Choose at least one action.`;
      }
    }
    return errors;
  });
  private readonly attempted = signal(false);
  private readonly localErrors = computed<Readonly<Record<string, string>>>(() => (this.attempted() ? this.checks() : {}));

  /** The warnings the server answers for the scope as it is filled in; a create answers the same (Q-AUTHZ-459). */
  protected readonly scopeWarnings = signal<readonly TokenWarning[]>([]);
  protected readonly checkingScope = signal(false);
  protected readonly scopeWarningText = tokenScopeWarningText;
  private scopeCheckGeneration = 0;

  /**
   * The scope worth asking about: a restricted one whose element names repositories and package patterns, the only kind a warning
   * is about. An Ollama key is left out: its server reads models only.
   */
  private readonly scopeToCheck = computed<TokenScope | null>(() => {
    if (this.mode() === 'ollama' || !this.restricted()) return null;
    const repositories = lines(this.repositories());
    const include = lines(this.packages());
    if (repositories.length === 0 || include.length === 0) return null;
    return { repositories: [{ repositories, packages: { include }, actions: [...this.actions()] }] };
  });

  /** Asks the server about the scope; an answer to an older question or a failure leaves no warning. */
  private async checkScope(scope: TokenScope): Promise<void> {
    const generation = ++this.scopeCheckGeneration;
    this.checkingScope.set(true);
    try {
      const { warnings } = await this.tokensApi.validateScope(scope, untracked(this.account));
      if (generation === this.scopeCheckGeneration) this.scopeWarnings.set(warnings);
    } catch {
      if (generation === this.scopeCheckGeneration) this.scopeWarnings.set([]);
    } finally {
      if (generation === this.scopeCheckGeneration) this.checkingScope.set(false);
    }
  }

  /**
   * The assistant's fill (R-AGENT-011), of whichever create the form's place submits: the scope first, which decides the fields that
   * show, then the name, the description and the lifetime. The person creates the token; its value is shown to the person alone.
   */
  protected readonly marks = agentFill(
    ['createToken', 'createServiceAccountTechnicalToken', 'createProjectServiceAccountTechnicalToken', 'createRepositoryServiceAccountTechnicalToken'],
    {
      'scope.admin': this.scopeFlag('admin'),
      'scope.inherit': this.scopeFlag('inherit'),
      'scope.repositories': this.grantField(),
      'scope.endpoints': unless(
        () => (this.endpointNames().length > 0 ? null : 'No endpoint the caller may read accepts this kind of token.'),
        texts(this.endpoints),
      ),
      name: unless(() => (this.mode() === 'technical' ? null : 'Only a technical token has a name of its own.'), this.name),
      description: unless(() => (this.mode() === 'secret' ? 'A new secret keeps the token\'s description.' : null), this.description),
      ttlSeconds: this.lifetimeField(),
      expiresAt: this.expiryField(),
    },
    {
      values: () => ({ ...(this.mode() === 'technical' ? { name: this.name() } : {}), description: this.description() }),
      missing: (m) =>
        m === 'selfRotatable' ? 'The form creates tokens that do not rotate themselves.' : `The form has no field for ${m}.`,
    },
  );

  /** `scope.admin` or `scope.inherit`: true chooses it, false the scope of the owner's repository permissions. */
  private scopeFlag(choice: 'admin' | 'inherit'): FillField {
    const f = flag(signal(false));
    return {
      read: () => this.scopeChoice() === choice || (choice === 'inherit' && this.scopeChoice() === 'admin'),
      write: (v) => {
        const refused = f.write(v);
        if (refused !== null) return refused;
        if (choice === 'admin' && v === true && !this.offerAdmin()) return 'Only an administrator gives a token the administrator\'s rights.';
        if (v === true) this.scopeChoice.set(choice);
        else if (this.scopeChoice() === choice) this.scopeChoice.set('inherit');
        return null;
      },
    };
  }

  /** `scope.repositories`: one grant, its repositories, its package patterns and its actions. */
  private grantField(): FillField {
    return {
      read: () => (this.restricted() ? [{ repositories: lines(this.repositories()), actions: [...this.actions()] }] : null),
      write: (v) => {
        const grant = Array.isArray(v) && v.length === 1 ? (v[0] as Record<string, unknown>) : null;
        const repositories = grant?.['repositories'];
        const actions = grant?.['actions'];
        const include = (grant?.['packages'] as Record<string, unknown> | undefined)?.['include'] ?? [];
        const strings = (x: unknown): x is string[] => Array.isArray(x) && x.every((e) => typeof e === 'string');
        if (!strings(repositories) || !strings(actions) || !strings(include) || !actions.every((a) => TOKEN_ACTIONS.includes(a as TokenAction))) {
          return `one grant: repositories (texts), packages.include (texts) and actions (of ${TOKEN_ACTIONS.join(', ')})`;
        }
        this.scopeChoice.set('restricted');
        this.repositories.set(repositories.join('\n'));
        this.packages.set(include.join('\n'));
        this.actions.set(actions as TokenAction[]);
        return null;
      },
    };
  }

  /** `ttlSeconds`: a preset where it is one, 0 for never where the owner may have that, otherwise the day it ends. */
  private lifetimeField(): FillField {
    return {
      read: () => (this.lifetime() === 'never' ? 0 : (PRESET_SECONDS[this.lifetime()] ?? null)),
      write: (v) => {
        if (typeof v !== 'number' || !Number.isInteger(v) || v < 0) return 'a whole number of seconds, 0 for a token that never expires';
        if (v === 0) {
          if (!this.allowNonExpiring()) return 'This token must expire: the owner may not have a token without an end.';
          this.lifetime.set('never');
          return null;
        }
        const preset = Object.entries(PRESET_SECONDS).find(([, seconds]) => seconds === v)?.[0];
        if (preset) this.lifetime.set(preset);
        else {
          this.lifetime.set('custom');
          this.customDate.set(new Date(Date.now() + v * 1000).toISOString().slice(0, 10));
        }
        return null;
      },
    };
  }

  /** `expiresAt`: the day of the custom date, which ends at 23:59:59 UTC. */
  private expiryField(): FillField {
    return {
      read: () => (this.lifetime() === 'custom' && this.customDate() ? `${this.customDate()}T23:59:59Z` : null),
      write: (v) => {
        if (typeof v !== 'string' || !/^\d{4}-\d{2}-\d{2}/.test(v)) return 'a date-time such as 2027-06-30T23:59:59Z; the token ends at the end of that day (UTC)';
        this.lifetime.set('custom');
        this.customDate.set(v.slice(0, 10));
        return null;
      },
    };
  }

  protected readonly lifetimeOptions = computed<readonly SelectOption[]>(() => [
    { value: 'default', label: $localize`:@@token-form.life.default:Server default` },
    { value: 'd7', label: $localize`:@@token-form.life.d7:7\u00a0days` },
    { value: 'd30', label: $localize`:@@token-form.life.d30:30\u00a0days` },
    { value: 'd90', label: $localize`:@@token-form.life.d90:90\u00a0days` },
    { value: 'd365', label: $localize`:@@token-form.life.d365:1\u00a0year` },
    { value: 'custom', label: $localize`:@@token-form.life.custom:Custom date` },
    ...(this.allowNonExpiring()
      ? [{ value: 'never', label: $localize`:@@token-form.life.never:Never expires` }]
      : []),
  ]);

  constructor() {
    if (this.session.has('endpoints:read')) this.readEndpoints();
    // The scope's warnings, asked again a moment after it changes (Q-AUTHZ-459).
    effect((onCleanup) => {
      const scope = this.scopeToCheck();
      if (scope === null) {
        untracked(() => {
          this.scopeCheckGeneration++;
          this.scopeWarnings.set([]);
          this.checkingScope.set(false);
        });
        return;
      }
      const timer = setTimeout(() => void this.checkScope(scope), SCOPE_CHECK_DEBOUNCE_MS);
      onCleanup(() => clearTimeout(timer));
    });
    effect(() => {
      const d = this.restore();
      if (!d) return;
      untracked(() => {
        this.name.set(d.name ?? '');
        this.publicKey.set(d.publicKey ?? '');
        this.description.set(d.description);
        this.lifetime.set(d.lifetime);
        this.customDate.set(d.customDate);
        this.scopeChoice.set(d.scope === 'admin' && !this.offerAdmin() ? 'inherit' : d.scope);
        this.repositories.set(d.repositories);
        this.packages.set(d.packages);
        this.endpoints.set(d.endpoints ?? []);
        this.actions.set(d.actions.filter((a): a is TokenAction => TOKEN_ACTIONS.includes(a as TokenAction)));
      });
    });
  }

  /** The text for a server field error at `pointer` or a local one under `key`. */
  /**
   * The form's own check of a field, which its shared field shows beside the answer's refusal at its pointer (Q-UI-2562). A key that is
   * active for a user already is refused at its field (R-UI-284): the answer names nobody, so the sentence stands until the key changes.
   */
  protected check(key: string): string | null {
    const local = this.localErrors()[key];
    if (local) return local;
    const f = this.failure();
    if (key === 'publicKey' && f?.status === 409 && !f.settled('/publicKey')) {
      return $localize`:@@ollama-key.err.taken:This key is registered already. A server's key belongs to one user; remove it there first.`;
    }
    return null;
  }

  /** The check or the answer's refusal of the actions, under their boxes (`[quaderSettles]` clears the refusal on a change). */
  protected fieldError(pointer: string, key: string): string | null {
    const server = this.failure()?.fieldErrors.get(pointer);
    return this.check(key) ?? (server ? fieldMessage(server) : null);
  }

  /** Takes the pasted key; its comment fills the description while the user has written none of their own (R-UI-284). */
  protected setPublicKey(line: string): void {
    this.publicKey.set(line);
    const comment = ollamaKeyComment(line);
    if (comment === '' || (this.description() !== '' && this.description() !== this.filledDescription)) return;
    this.description.set(comment);
    this.filledDescription = comment;
  }

  protected toggle(action: TokenAction, on: boolean): void {
    this.actions.update((list) => (on ? [...new Set([...list, action])] : list.filter((a) => a !== action)));
  }

  protected toggleEndpoint(name: string, on: boolean): void {
    this.endpoints.update((list) => (on ? [...new Set([...list, name])] : list.filter((n) => n !== name)));
  }

  /** Emits the current content as a draft; the parent keeps it when re-authentication interrupts. */
  currentDraft(): TokenDraft {
    return {
      name: this.name(),
      publicKey: this.publicKey(),
      description: this.description(),
      lifetime: this.lifetime(),
      customDate: this.customDate(),
      scope: this.scopeChoice(),
      repositories: this.repositories(),
      packages: this.packages(),
      actions: this.actions(),
      endpoints: this.endpoints(),
    };
  }

  protected submit(event: Event): void {
    event.preventDefault();
    this.draft.emit(this.currentDraft());
    this.attempted.set(true);
    if (Object.keys(this.checks()).length > 0) return;
    const description = this.description().trim();
    const name = this.name().trim();
    const lifetime = this.lifetime();
    const repositories = lines(this.repositories());

    const request: {
      name?: string;
      publicKey?: string;
      description: string;
      selfRotatable: boolean;
      ttlSeconds?: number;
      expiresAt?: string;
      scope?: CreateTokenRequest['scope'];
    } = { description, selfRotatable: false };
    if (this.mode() === 'technical') request.name = name;
    if (this.mode() === 'ollama') request.publicKey = this.publicKey().trim();
    if (lifetime === 'never') request.ttlSeconds = 0;
    else if (lifetime === 'custom') request.expiresAt = `${this.customDate()}T23:59:59Z`;
    else if (lifetime in PRESET_SECONDS) request.ttlSeconds = PRESET_SECONDS[lifetime];
    if (this.restricted()) {
      const include = lines(this.packages());
      request.scope = {
        repositories: [
          {
            repositories,
            ...(include.length > 0 ? { packages: { include } } : {}),
            actions: [...this.actions()],
          },
        ],
      };
    } else if (this.scopeChoice() === 'admin' && this.offerAdmin()) {
      // With inherit, so that the token also acts on the owner's own account (R-AUTH-024).
      request.scope = { inherit: true, admin: true };
    } else {
      request.scope = { inherit: true };
    }
    if (this.endpoints().length > 0) request.scope = { ...request.scope, endpoints: [...this.endpoints()] };
    this.submitted.emit(request);
  }
}

function lines(text: string): string[] {
  return text
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l !== '');
}
