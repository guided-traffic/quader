import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, resource, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { AgentAccessEntry, AgentEndpointTestResult, AgentSettings as AgentSettingsOf, AgentSettingsApi } from '../../api/agent-settings-api';
import { ApiError } from '../../api/problem';
import { AgentStatus } from '../../core/agent-status';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { TextField } from '../../shared/access/fields';
import { ErrorNotice } from '../../shared/error-notice';
import { formatCount } from '../../shared/format-count';
import { ErrorSummary, SummaryItem, fieldMessage } from '../../shared/field-errors';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { Busy } from '../../shared/ui/busy';
import { Checkbox } from '../../shared/ui/checkbox';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { PrincipalChoice, PrincipalField, PrincipalKind } from '../../shared/ui/principal-field';
import {
  ADVANCED_FIELDS,
  ANON_TURNS_MAX,
  ANON_TURNS_MIN,
  AT_ONCE_MAX,
  AT_ONCE_MIN,
  AgentDraft,
  DraftProblem,
  Field,
  RETENTION_MAX,
  RETENTION_MIN,
  SERVICE_MAX,
  TOKENS_MAX,
  TOKENS_MIN,
  TURNS_MAX,
  TURNS_MIN,
  changed,
  draftOf,
  draftProblems,
  keyAskedAgain,
  patchOf,
  sameDraft,
  testOf,
} from './agent-settings-model';
import { AgentForms, AgentMark, AgentMarks, lacks } from '../../shared/agent-fill';
import { FillField, fillFields, guarded } from '../../shared/agent-fill-map';

/** A limit as its field holds it: the whole number typed, or null. */
function whole(text: string): number | null {
  const t = text.trim();
  return t === '' || !Number.isInteger(Number(t)) ? null : Number(t);
}

/**
 * Settings › Assistant (agent.md R-AGENT-001, R-AGENT-002): the model endpoint the assistant of the UI talks to and who may use it. The
 * plain form is the endpoint's address, the model and the key (write-only: a stored one is kept unless a new one is typed or its removal
 * is ticked), with a test that lists the endpoint's models before anything is saved, then **Who may use it** (Q-UI-2223): the box of
 * every signed-in user, on by default; with it off the users and groups of the allow list, shown at once because nobody else gets in;
 * the deny list folded under it while it is empty, a list few installations need; the box of the visitors who are not signed in, which
 * the Helm configuration holds off while the default endpoint admits no anonymous request. **Advanced** holds the name the panel gives
 * the model service (the endpoint's host, a value in its field that follows the endpoint until one is typed), the docs search's address,
 * the daily limits of each user, the usage's retention and the visitors' limits, values in their fields. A holder of `usage:read` finds
 * the link to what each user used. Without an endpoint and a model the assistant is off, and the page says so. A reader without
 * `settings:write` sees it read only.
 */
@Component({
  selector: 'quader-agent-settings',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AgentMark, Busy, Checkbox, Disclosure, ErrorNotice, ErrorSummary, Loading, PageHeader, PrincipalField, RouterLink, TextField],
  template: `
    <quader-page-header [heading]="heading" />
    @if (loadFailure(); as f) {
      <quader-error-notice [error]="f" (retry)="loadFailure.retry()" />
    } @else if (!loaded()) {
      <quader-loading size="page" i18n="@@agent.settings.loading">Loading the assistant's setting.</quader-loading>
    } @else {
      @let d = draft();
      <p class="state" data-testid="agent-state" [class.on]="available()">
        <span class="material-icons inline" aria-hidden="true">{{ available() ? 'check_circle' : 'do_not_disturb_on' }}</span>
        @if (!available()) {
          <span i18n="@@agent.settings.off">The assistant is off: it needs an endpoint and a model.</span>
        } @else if (base()?.signedIn) {
          <span i18n="@@agent.settings.on">The assistant is on for every signed-in user.</span>
        } @else {
          <span i18n="@@agent.settings.on-listed">The assistant is on for the users and groups on its list.</span>
        }
      </p>
      <p class="hint lead" i18n="@@agent.settings.lead">
        The assistant answers in the user interface with a model you run or rent. Quader sends it the conversation and what the user
        may read, and keeps neither.
      </p>
      <form data-agent-form="updateAgentSettings" class="agent-settings" (submit)="save($event)" novalidate>
        <quader-error-summary [items]="summary()" [error]="saveFailure()" />
        @if (saveFailure(); as f) {
          @if (f.fieldErrors.size === 0) {
            <quader-error-notice [error]="f" />
          }
        }
        <fieldset class="plain" [disabled]="!canWrite()">
          <div id="agent-endpoint">
            <quader-text-field
              [label]="endpointLabel"
              [hint]="endpointHint"
              [help]="endpointHelp"
              width="full"
              name="endpointUrl"
              [value]="d.endpoint"
              (valueChange)="set({ endpoint: $event })"
              [error]="problemText('endpoint')"
            />
            <quader-agent-mark [on]="marks.has('endpointUrl')" />
          </div>
          <div id="agent-model">
            <quader-text-field
              [label]="modelLabel"
              [hint]="modelHint"
              width="name"
              name="model"
              [value]="d.model"
              (valueChange)="set({ model: $event })"
              [error]="problemText('model')"
            />
            <quader-agent-mark [on]="marks.has('model')" />
          </div>
          <div id="agent-key">
            <quader-text-field
              [label]="keyLabel"
              [help]="keyHelp"
              type="password"
              width="name"
              name="apiKey"
              autocomplete="new-password"
              [secret]="true"
              [hint]="keyHint()"
              [value]="d.key"
              (valueChange)="set({ key: $event })"
              [error]="problemText('key')"
            />
            @if (askedAgain()) {
              <p class="hint warn-line" data-testid="agent-key-again">
                <span class="material-icons inline warn" aria-hidden="true">warning</span
                ><span i18n="@@agent.settings.key.again">The stored key was given for another host: type it again, or remove it.</span>
              </p>
            }
            @if (canWrite() && d.keyStored !== 'none' && d.key === '') {
              <label class="check-row">
                <input type="checkbox" [checked]="d.clearKey" (change)="set({ clearKey: $any($event.target).checked })" />
                <span i18n="@@agent.settings.key.clear">Remove the stored key</span>
              </label>
            }
          </div>

          @if (canWrite()) {
            <div class="test-line">
              <button
                class="btn btn-default"
                type="button"
                data-testid="agent-test"
                [disabled]="testing() || d.endpoint.trim() === ''"
                [quaderBusy]="testing()"
                (click)="test()"
                i18n="@@agent.settings.test"
              >
                Test connection
              </button>
            </div>
            @if (testFailure(); as f) {
              <quader-error-notice [error]="f" />
            }
            @if (tested(); as t) {
              <p class="test-result" role="status" data-testid="agent-test-result" [class]="'tone-' + tone(t)">
                <span class="material-icons inline" aria-hidden="true">{{ tone(t) === 'ok' ? 'check_circle' : tone(t) === 'warn' ? 'warning' : 'error' }}</span>
                <span>{{ verdictText(t) }}</span>
              </p>
            }
          }

          <fieldset class="access" id="agent-access">
            <legend class="section-legend" i18n="@@agent.settings.access">Who may use it</legend>
            <quader-checkbox [checked]="d.signedIn" [help]="signedInHelp" [about]="signedInLabel" (checkedChange)="set({ signedIn: $event })"
              ><span data-testid="agent-signed-in">{{ signedInLabel }}</span></quader-checkbox
            >
            <quader-agent-mark [on]="marks.has('access.signedIn')" />
            @if (!d.signedIn) {
              <div class="list" id="agent-allow">
                <quader-principal-field
                  [label]="allowLabel"
                  [hint]="allowHint"
                  name="allow"
                  [kinds]="listKinds"
                  [multiple]="true"
                  width="full"
                  [readonly]="!canWrite()"
                  [described]="described()"
                  [exclude]="d.deny"
                  [value]="d.allow"
                  (valueChange)="set({ allow: $event })"
                />
                <quader-agent-mark [on]="marks.has('access.allow')" />
              </div>
            }
            <quader-disclosure class="deny" [heading]="denyHeading()" [level]="3" [(expanded)]="denyOpen">
              <div class="list" id="agent-deny">
                <quader-principal-field
                  [label]="denyLabel"
                  [hint]="denyHint"
                  name="deny"
                  [kinds]="listKinds"
                  [multiple]="true"
                  width="full"
                  [readonly]="!canWrite()"
                  [described]="described()"
                  [exclude]="d.allow"
                  [value]="d.deny"
                  (valueChange)="set({ deny: $event })"
                />
                <quader-agent-mark [on]="marks.has('access.deny')" />
              </div>
            </quader-disclosure>
            <quader-checkbox
              [checked]="d.anonymous"
              [help]="anonymousHelp"
              [about]="anonymousLabel"
              [unavailable]="anonymousUnavailable()"
              (checkedChange)="set({ anonymous: $event })"
              ><span data-testid="agent-anonymous">{{ anonymousLabel }}</span></quader-checkbox
            >
            <quader-agent-mark [on]="marks.has('access.anonymous')" />
          </fieldset>
          @if (canReadUsage()) {
            <p class="usage-link">
              <a routerLink="usage" data-testid="agent-usage-link" i18n="@@agent.settings.usage-link">What each user used</a>
            </p>
          }

          <quader-disclosure class="agent-advanced" i18n-heading="@@agent.settings.advanced" heading="Advanced" [level]="2" [(expanded)]="advancedOpen">
            <div id="agent-service">
              <quader-text-field
                [label]="serviceLabel"
                [hint]="serviceHint"
                [help]="serviceHelp"
                width="name"
                name="serviceName"
                [value]="d.service"
                (valueChange)="set({ service: $event })"
                [error]="problemText('service')"
              />
              <quader-agent-mark [on]="marks.has('serviceName')" />
            </div>
            <div id="agent-docs" (focusin)="fromStart($event)">
              <quader-text-field
                [label]="docsLabel"
                [hint]="docsDeclared() ? '' : docsHint"
                [help]="docsHelp"
                width="full"
                name="docsSearchUrl"
                [unavailable]="docsDeclared() ? docsDeclaredReason : ''"
                [value]="d.docs"
                (valueChange)="set({ docs: $event })"
                [error]="problemText('docs')"
              />
              <quader-agent-mark [on]="marks.has('docsSearchUrl')" />
            </div>
            <div id="agent-turns">
              <quader-text-field
                [label]="turnsLabel"
                [hint]="turnsHint"
                type="number"
                width="number"
                name="turnsPerDay"
                [value]="d.turns"
                (valueChange)="set({ turns: $event })"
                [error]="problemText('turns')"
              />
              <quader-agent-mark [on]="marks.has('limits.turnsPerDay')" />
            </div>
            <div id="agent-tokens">
              <quader-text-field
                [label]="tokensLabel"
                [hint]="tokensHint"
                [help]="tokensHelp"
                type="number"
                width="bytes"
                name="tokensPerDay"
                [value]="d.tokens"
                (valueChange)="set({ tokens: $event })"
                [error]="problemText('tokens')"
              />
              <quader-agent-mark [on]="marks.has('limits.tokensPerDay')" />
            </div>
            <div id="agent-retention">
              <quader-text-field
                [label]="retentionLabel"
                [hint]="retentionHint"
                [help]="retentionHelp"
                type="number"
                width="number"
                name="usageRetentionDays"
                [value]="d.retention"
                (valueChange)="set({ retention: $event })"
                [error]="problemText('retention')"
              />
              <quader-agent-mark [on]="marks.has('limits.usageRetentionDays')" />
            </div>
            <h3 class="section-legend sub" i18n="@@agent.settings.anonymous-limits">Visitors who are not signed in</h3>
            <div id="agent-anonTurns">
              <quader-text-field
                [label]="anonTurnsLabel"
                [hint]="anonTurnsHint"
                [help]="anonTurnsHelp"
                type="number"
                width="number"
                name="turnsPerHour"
                [value]="d.anonTurns"
                (valueChange)="set({ anonTurns: $event })"
                [error]="problemText('anonTurns')"
              />
              <quader-agent-mark [on]="marks.has('limits.anonymous.turnsPerHour')" />
            </div>
            <div id="agent-anonTokens">
              <quader-text-field
                [label]="anonTokensLabel"
                [hint]="tokensHint"
                [help]="anonTokensHelp"
                type="number"
                width="bytes"
                name="anonymousTokensPerDay"
                [value]="d.anonTokens"
                (valueChange)="set({ anonTokens: $event })"
                [error]="problemText('anonTokens')"
              />
              <quader-agent-mark [on]="marks.has('limits.anonymous.tokensPerDay')" />
            </div>
            <div id="agent-anonAtOnce">
              <quader-text-field
                [label]="anonAtOnceLabel"
                [hint]="anonAtOnceHint"
                [help]="anonAtOnceHelp"
                type="number"
                width="number"
                name="turnsAtOnce"
                [value]="d.anonAtOnce"
                (valueChange)="set({ anonAtOnce: $event })"
                [error]="problemText('anonAtOnce')"
              />
              <quader-agent-mark [on]="marks.has('limits.anonymous.turnsAtOnce')" />
            </div>
          </quader-disclosure>
        </fieldset>

        @if (canWrite()) {
          <div class="form-actions">
            <button class="btn btn-confirm" type="submit" data-testid="agent-save" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@agent.settings.save">
              Save changes
            </button>
          </div>
        }
      </form>
    }
  `,
  styles: `
    .agent-settings,
    .lead {
      max-inline-size: var(--quader-settings-measure);
    }
    /* The icon stands on the middle of the first line when the sentence wraps (R-UI-175). */
    .state {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin: 0 0 var(--quader-space-2);
      font-weight: 600;
    }
    .state .material-icons {
      color: var(--quader-text-muted);
    }
    .state.on .material-icons {
      color: var(--quader-status-ok);
    }
    .lead {
      margin: 0 0 var(--quader-space-4);
    }
    fieldset.plain {
      margin: 0;
      padding: 0;
      border: 0;
      min-inline-size: 0;
    }
    .check-row {
      display: flex;
      align-items: center;
      gap: var(--quader-space-2);
      margin-block-end: var(--quader-space-3);
    }
    .warn-line,
    .test-result {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
      margin: 0 0 var(--quader-space-2);
    }
    .test-line {
      margin-block: var(--quader-space-2) var(--quader-space-3);
    }
    .tone-ok .material-icons {
      color: var(--quader-status-ok);
    }
    .tone-warn .material-icons {
      color: var(--quader-status-warn);
    }
    .tone-error .material-icons {
      color: var(--quader-status-bad);
    }
    .agent-advanced {
      margin-block-start: var(--quader-space-4);
    }
    .access {
      margin: var(--quader-space-5) 0 0;
      padding: 0;
      border: 0;
      min-inline-size: 0;
    }
    .section-legend {
      margin: 0 0 var(--quader-space-2);
      padding: 0;
      font-size: 1rem;
      font-weight: 600;
    }
    .section-legend.sub {
      margin-block-start: var(--quader-space-4);
    }
    .access quader-checkbox {
      margin-block: var(--quader-space-2);
    }
    .access .list {
      margin-block: var(--quader-space-2) var(--quader-space-3);
    }
    .usage-link {
      margin: var(--quader-space-3) 0 0;
    }
    .form-actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-5);
    }
  `,
})
export class AgentSettingsPage implements HasUnsavedChanges {
  private readonly api = inject(AgentSettingsApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly agentStatus = inject(AgentStatus);

  protected readonly heading = $localize`:@@agent.settings.title:Assistant`;
  protected readonly canWrite = computed(() => this.session.has('settings:write'));

  protected readonly load = resource({ loader: () => this.api.get() });
  protected readonly loadFailure = failureOf(this.load);
  protected readonly loaded = computed(() => valueOf(this.load) !== undefined);

  protected readonly base = signal<AgentDraft | null>(null);
  private etag = '';
  protected readonly draft = signal<AgentDraft>({
    endpoint: '',
    model: '',
    service: '',
    key: '',
    keyStored: 'none',
    clearKey: false,
    docs: '',
    turns: '',
    tokens: '',
    retention: '',
    signedIn: true,
    anonymous: false,
    allow: [],
    deny: [],
    anonTurns: '',
    anonTokens: '',
    anonAtOnce: '',
  });
  protected readonly available = signal(false);
  protected readonly docsDeclared = signal(false);
  /** The default endpoint admits requests without a credential: the visitors' box can be switched on. */
  protected readonly anonymousAvailable = signal(false);
  /** The names of the listed users and groups as the setting answers them, for their chips. */
  private readonly listed = signal<readonly AgentAccessEntry[]>([]);
  protected readonly denyOpen = signal(false);
  protected readonly busy = signal(false);
  protected readonly tried = signal(false);
  protected readonly testing = signal(false);
  protected readonly tested = signal<AgentEndpointTestResult | null>(null);
  protected readonly testFailure = signal<ApiError | null>(null);
  protected readonly advancedOpen = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);

  constructor() {
    effect(() => {
      const l = valueOf(this.load);
      if (!l) return;
      untracked(() => {
        const d = draftOf(l.settings);
        this.base.set(d);
        this.etag = l.etag;
        this.draft.set(d);
        this.loaded$(l.settings);
      });
    });
    // A problem of a field behind Advanced opens it.
    effect(() => {
      const fields = [...this.serverProblems().keys(), ...this.problems().map((p) => p.field)];
      if (fields.some((f) => ADVANCED_FIELDS.includes(f))) untracked(() => this.advancedOpen.set(true));
    });
    // The assistant fills the draft by the members of the merge patch (R-AGENT-011); the key is the user's to type, and the save sends
    // what changed with the ETag, as for the user's own entries.
    inject(AgentForms).register(
      {
        form: 'updateAgentSettings',
        values: () => {
          const d = this.draft();
          return {
            endpointUrl: d.endpoint.trim(),
            model: d.model.trim(),
            serviceName: d.service.trim(),
            docsSearchUrl: d.docs.trim(),
            access: { signedIn: d.signedIn, anonymous: d.anonymous, allow: d.allow, deny: d.deny },
            limits: {
              turnsPerDay: whole(d.turns),
              tokensPerDay: whole(d.tokens),
              usageRetentionDays: whole(d.retention),
              anonymous: { turnsPerHour: whole(d.anonTurns), tokensPerDay: whole(d.anonTokens), turnsAtOnce: whole(d.anonAtOnce) },
            },
          };
        },
        fill: (values) =>
          fillFields(values, {
            form: 'updateAgentSettings',
            fields: this.agentFields(),
            marks: this.marks,
            closed: () => {
              if (!this.canWrite()) return lacks('settings:write');
              return this.base() ? null : 'The page has not read the settings yet.';
            },
          }),
      },
      inject(DestroyRef),
    );
  }

  /** The fields the assistant filled (R-AGENT-014); they go with the save. */
  protected readonly marks = new AgentMarks();

  /**
   * The draft's fields by the patch's members, in the order a fill sets them: the endpoint first, since the service's name follows it
   * while nobody named it, and the switch for every signed-in user before the list it hides.
   */
  private agentFields(): ReadonlyMap<string, FillField> {
    // Each field sets the draft through `set`, as its input does; `advanced` opens the disclosure it stands in.
    const field = (key: keyof AgentDraft, fits: (v: unknown) => string | null, advanced = false): FillField => ({
      read: () => this.draft()[key],
      write: (v) => {
        const kind = fits(v);
        if (kind !== null) return kind;
        if (advanced) this.advancedOpen.set(true);
        if (key === 'deny') this.denyOpen.set(true);
        this.set({ [key]: v });
        return null;
      },
    });
    const text = (max?: number) => (v: unknown) =>
      typeof v === 'string' && (max === undefined || v.length <= max) ? null : `a text${max ? ` of at most ${max} characters` : ''}`;
    const yes = (v: unknown): string | null => (typeof v === 'boolean' ? null : 'true or false');
    const refs = (v: unknown): string | null =>
      Array.isArray(v) && v.every((r) => typeof r === 'string' && /^(user|group):.+/.test(r)) ? null : 'a list of user:<name> and group:<name>';
    const count = (key: 'turns' | 'tokens' | 'retention' | 'anonTurns' | 'anonTokens' | 'anonAtOnce', min: number, max: number): FillField => ({
      read: () => whole(this.draft()[key]),
      write: (v) => {
        if (typeof v !== 'number' || !Number.isInteger(v) || v < min || v > max) return `a whole number from ${min} to ${max}`;
        this.advancedOpen.set(true);
        this.set({ [key]: String(v) });
        return null;
      },
    });
    return new Map<string, FillField>([
      ['endpointUrl', field('endpoint', text())],
      ['model', field('model', text())],
      ['serviceName', field('service', text(SERVICE_MAX), true)],
      [
        'docsSearchUrl',
        guarded(field('docs', text(), true), () => (this.docsDeclared() ? 'no value here: the Helm configuration sets it (docsSearch.enabled)' : null)),
      ],
      ['access.signedIn', field('signedIn', yes)],
      ['access.anonymous', guarded(field('anonymous', yes), () => this.anonymousUnavailable() || null)],
      [
        'access.allow',
        guarded(field('allow', refs), () =>
          this.draft().signedIn ? 'no value while every signed-in user may use the assistant: set access.signedIn to false with it' : null,
        ),
      ],
      ['access.deny', field('deny', refs)],
      ['limits.turnsPerDay', count('turns', TURNS_MIN, TURNS_MAX)],
      ['limits.tokensPerDay', count('tokens', TOKENS_MIN, TOKENS_MAX)],
      ['limits.usageRetentionDays', count('retention', RETENTION_MIN, RETENTION_MAX)],
      ['limits.anonymous.turnsPerHour', count('anonTurns', ANON_TURNS_MIN, ANON_TURNS_MAX)],
      ['limits.anonymous.tokensPerDay', count('anonTokens', TOKENS_MIN, TOKENS_MAX)],
      ['limits.anonymous.turnsAtOnce', count('anonAtOnce', AT_ONCE_MIN, AT_ONCE_MAX)],
    ]);
  }

  protected readonly askedAgain = computed(() => {
    const b = this.base();
    return b !== null && keyAskedAgain(b, this.draft());
  });
  protected readonly problems = computed<readonly DraftProblem[]>(() => (this.tried() ? draftProblems(this.draft(), this.docsDeclared()) : []));
  /** The server's field problems by the form's field, the first of each. */
  private readonly serverProblems = computed(() => {
    const out = new Map<Field, string>();
    for (const [pointer, problem] of this.saveFailure()?.fieldErrors ?? []) {
      const field = FIELD_OF[pointer.split('/').at(-1) ?? ''] ?? 'endpoint';
      if (!out.has(field)) out.set(field, fieldMessage(problem));
    }
    return out;
  });
  protected readonly summary = computed<readonly SummaryItem[]>(() => [
    ...this.problems().map((p) => ({ label: this.fieldLabel(p.field), message: problemWords(p), targetId: `agent-${p.field}` })),
    ...[...this.serverProblems()].map(([field, message]) => ({ label: this.fieldLabel(field), message, targetId: `agent-${field}` })),
  ]);

  protected readonly endpointLabel = $localize`:@@agent.settings.endpoint:Endpoint`;
  protected readonly endpointHint = $localize`:@@agent.settings.endpoint-hint:The base address of an OpenAI-compatible API, such as https://models.example.com/v1.`;
  protected readonly endpointHelp = $localize`:@@agent.settings.endpoint-help:Plain http only to the machine itself. Empty switches the assistant off and removes the key.`;
  protected readonly modelLabel = $localize`:@@agent.settings.model:Model`;
  protected readonly modelHint = $localize`:@@agent.settings.model-hint:The model's name as the endpoint lists it.`;
  protected readonly keyLabel = $localize`:@@agent.settings.key:API key`;
  protected readonly keyHelp = $localize`:@@agent.settings.key-help:Sent to the endpoint alone, as a bearer token. Quader seals it and never shows it again. Empty for an endpoint that asks for none.`;
  protected readonly serviceLabel = $localize`:@@agent.settings.service:Name of the model service`;
  protected readonly serviceHint = $localize`:@@agent.settings.service-hint:Up to ${SERVICE_MAX}:max:\u00a0characters. The endpoint's host until you name it.`;
  protected readonly serviceHelp = $localize`:@@agent.settings.service-help:The assistant's panel tells everyone who uses it that their questions go to this service.`;
  protected readonly docsLabel = $localize`:@@agent.settings.docs:Documentation search`;
  protected readonly docsHint = $localize`:@@agent.settings.docs-hint:The address of the manual's search service. Empty: the assistant does not search the manual.`;
  protected readonly docsHelp = $localize`:@@agent.settings.docs-help:With it the assistant looks up how Quader works before it answers.`;
  protected readonly docsDeclaredReason = $localize`:@@agent.settings.docs-declared:From the Helm configuration: docsSearch.enabled sets config.agent.docs_search_url.`;
  protected readonly turnsLabel = $localize`:@@agent.settings.turns:Questions per user and day`;
  protected readonly turnsHint = $localize`:@@agent.settings.turns-hint:${formatCount(TURNS_MIN)}:min: to ${formatCount(TURNS_MAX)}:max:.`;
  protected readonly tokensLabel = $localize`:@@agent.settings.tokens:Tokens per user and day`;
  protected readonly tokensHint = $localize`:@@agent.settings.tokens-hint:${formatCount(TOKENS_MIN)}:min: to ${formatCount(TOKENS_MAX)}:max:.`;
  protected readonly tokensHelp = $localize`:@@agent.settings.tokens-help:What the model reads and writes for one user in a day, counted as the endpoint reports it. The day ends at midnight UTC.`;
  protected readonly retentionLabel = $localize`:@@agent.settings.retention:Keep the usage for (days)`;
  protected readonly retentionHint = $localize`:@@agent.settings.retention-hint:${formatCount(RETENTION_MIN)}:min: to ${formatCount(RETENTION_MAX)}:max:.`;
  protected readonly retentionHelp = $localize`:@@agent.settings.retention-help:How long each user's questions and tokens of a day are kept for the usage page. Older days are deleted at night.`;
  protected readonly signedInLabel = $localize`:@@agent.settings.signed-in:Every signed-in user`;
  protected readonly signedInHelp = $localize`:@@agent.settings.signed-in-help:Off, only the users and groups you list may use the assistant.`;
  protected readonly allowLabel = $localize`:@@agent.settings.allow:Only these users and groups`;
  protected readonly allowHint = $localize`:@@agent.settings.allow-hint:A member of a listed group counts as listed.`;
  protected readonly denyLabel = $localize`:@@agent.settings.deny:Users and groups kept out`;
  protected readonly denyHint = $localize`:@@agent.settings.deny-hint:Kept out even when they are on the other list.`;
  protected readonly anonymousLabel = $localize`:@@agent.settings.anonymous:Visitors who are not signed in`;
  protected readonly anonymousHelp = $localize`:@@agent.settings.anonymous-help:They get help with what is public, such as finding a public repository and setting up a client. They read nothing else, and share the limits under Advanced.`;
  private readonly anonymousOffReason = $localize`:@@agent.settings.anonymous-unavailable:From the Helm configuration: endpoints.default.auth.anonymous is off, so no visitor reaches Quader without signing in.`;
  protected readonly anonTurnsLabel = $localize`:@@agent.settings.anon-turns:Questions per address and hour`;
  protected readonly anonTurnsHint = $localize`:@@agent.settings.anon-turns-hint:${formatCount(ANON_TURNS_MIN)}:min: to ${formatCount(ANON_TURNS_MAX)}:max:.`;
  protected readonly anonTurnsHelp = $localize`:@@agent.settings.anon-turns-help:Counted for each client address; a whole network behind one address shares them.`;
  protected readonly anonTokensLabel = $localize`:@@agent.settings.anon-tokens:Tokens per day, all visitors together`;
  protected readonly anonTokensHelp = $localize`:@@agent.settings.anon-tokens-help:One budget every visitor who is not signed in shares. Once it is spent, visitors wait for midnight UTC; signed-in users keep their own.`;
  protected readonly anonAtOnceLabel = $localize`:@@agent.settings.anon-at-once:Visitors answered at once`;
  protected readonly anonAtOnceHint = $localize`:@@agent.settings.anon-at-once-hint:${formatCount(AT_ONCE_MIN)}:min: to ${formatCount(AT_ONCE_MAX)}:max:.`;
  protected readonly anonAtOnceHelp = $localize`:@@agent.settings.anon-at-once-help:How many answers to visitors run at the same time on every server together.`;
  protected readonly listKinds: readonly PrincipalKind[] = ['user', 'group'];

  protected readonly canReadUsage = computed(() => this.session.has('usage:read'));
  /** The visitors' box cannot be switched on while the default endpoint admits no anonymous request; once on, it can be switched off. */
  protected readonly anonymousUnavailable = computed(() =>
    !this.anonymousAvailable() && !this.draft().anonymous && this.canWrite() ? this.anonymousOffReason : '',
  );
  protected readonly described = computed<readonly PrincipalChoice[]>(() =>
    this.listed().map((e) => ({ ref: e.ref, kind: e.kind, name: e.name, displayName: e.displayName })),
  );
  protected readonly denyHeading = computed(() => {
    const n = this.draft().deny.length;
    return n === 0
      ? $localize`:@@agent.settings.deny-heading:Keep users or groups out`
      : $localize`:@@agent.settings.deny-heading-count:Kept out (${formatCount(n)}:count:)`;
  });

  protected readonly keyHint = computed(() => {
    switch (this.draft().keyStored) {
      case 'sealed':
        return this.canWrite()
          ? $localize`:@@agent.settings.key.stored:A key is stored. Type a new one to replace it.`
          : $localize`:@@agent.settings.key.stored-read:A key is stored.`;
      case 'reference':
        return $localize`:@@agent.settings.key.reference:The key is read from a file of the installation. Type one to store it instead.`;
      default:
        return '';
    }
  });

  protected problemText(field: Field): string | null {
    const p = this.problems().find((x) => x.field === field);
    return p ? problemWords(p) : (this.serverProblems().get(field) ?? null);
  }

  private fieldLabel(field: Field): string {
    switch (field) {
      case 'endpoint':
        return this.endpointLabel;
      case 'model':
        return this.modelLabel;
      case 'key':
        return this.keyLabel;
      case 'service':
        return this.serviceLabel;
      case 'docs':
        return this.docsLabel;
      case 'turns':
        return this.turnsLabel;
      case 'tokens':
        return this.tokensLabel;
      case 'retention':
        return this.retentionLabel;
      case 'anonTurns':
        return this.anonTurnsLabel;
      case 'anonTokens':
        return this.anonTokensLabel;
      case 'anonAtOnce':
        return this.anonAtOnceLabel;
      case 'access':
        return this.signedInLabel;
    }
  }

  /** What the page shows of a setting the server answered, beside the draft. */
  private loaded$(settings: AgentSettingsOf): void {
    this.available.set(settings.available);
    this.docsDeclared.set(settings.docsSearchDeclared);
    this.anonymousAvailable.set(settings.access.anonymousAvailable);
    this.listed.set([...settings.access.allow, ...settings.access.deny]);
    if (settings.access.deny.length > 0) this.denyOpen.set(true);
  }

  /**
   * A read-only address shows from its start when it takes the focus: the browser selects the whole value of a focused field and
   * scrolls it to its end, which at 390 px cut the scheme off the address the Helm configuration set.
   */
  protected fromStart(event: FocusEvent): void {
    const el = event.target;
    if (!(el instanceof HTMLInputElement) || !el.readOnly) return;
    const toStart = (): void => {
      el.setSelectionRange(0, 0);
      el.scrollLeft = 0;
    };
    toStart();
    requestAnimationFrame(toStart);
  }

  protected set(change: Partial<AgentDraft>): void {
    this.draft.update((d) => changed(d, change));
  }

  protected tone(t: AgentEndpointTestResult): 'ok' | 'warn' | 'error' {
    if (t.verdict !== 'accepted') return 'error';
    return this.draft().model.trim() === '' || t.modelListed ? 'ok' : 'warn';
  }

  protected verdictText(t: AgentEndpointTestResult): string {
    const n = t.models.length;
    switch (t.verdict) {
      case 'accepted': {
        const listed =
          n === 1
            ? $localize`:@@agent.test.accepted-one:The endpoint answered and lists one model.`
            : $localize`:@@agent.test.accepted:The endpoint answered and lists ${formatCount(n)}:count:\u00a0models.`;
        const missing = this.draft().model.trim() !== '' && !t.modelListed;
        return missing ? `${listed} ${$localize`:@@agent.test.model-missing:The model is not among them.`}` : listed;
      }
      case 'refused':
        return $localize`:@@agent.test.refused:The endpoint refused the key.`;
      case 'upstream_error':
        return $localize`:@@agent.test.error:The endpoint answered with an error (HTTP ${t.httpStatus ?? ''}:status:).`;
      case 'unreachable':
        return $localize`:@@agent.test.unreachable:The endpoint could not be reached.`;
      case 'not_sent':
        return $localize`:@@agent.test.not-sent:No request was sent: the endpoint's address is not one Quader may reach.`;
    }
  }

  hasUnsavedChanges(): boolean {
    const b = this.base();
    return this.canWrite() && !this.busy() && b !== null && !sameDraft(b, this.draft());
  }

  protected async test(): Promise<void> {
    const b = this.base();
    if (b === null || this.testing()) return;
    this.testing.set(true);
    this.tested.set(null);
    this.testFailure.set(null);
    try {
      this.tested.set(await this.api.test(testOf(b, this.draft())));
    } catch (e) {
      this.testFailure.set(asApiError(e));
    } finally {
      this.testing.set(false);
    }
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    const b = this.base();
    this.tried.set(true);
    if (b === null || this.problems().length > 0 || this.busy()) return;
    this.busy.set(true);
    this.saveFailure.set(null);
    try {
      const saved = await this.api.update(patchOf(b, this.draft(), this.docsDeclared()), this.etag);
      const d = draftOf(saved.settings);
      this.base.set(d);
      this.etag = saved.etag;
      this.draft.set(d);
      this.loaded$(saved.settings);
      // The top bar's button follows the setting at once (R-AGENT-013).
      void this.agentStatus.refresh();
      this.tried.set(false);
      this.notifier.status($localize`:@@agent.settings.saved:The assistant's setting is saved.`);
    } catch (e) {
      this.saveFailure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}

/** The form's field of a member the server names in a pointer. */
const FIELD_OF: Readonly<Record<string, Field>> = {
  endpointUrl: 'endpoint',
  model: 'model',
  serviceName: 'service',
  apiKey: 'key',
  docsSearchUrl: 'docs',
  turnsPerDay: 'turns',
  tokensPerDay: 'tokens',
  usageRetentionDays: 'retention',
  turnsPerHour: 'anonTurns',
  turnsAtOnce: 'anonAtOnce',
  signedIn: 'access',
  anonymous: 'access',
  allow: 'access',
  deny: 'access',
};

function problemWords(p: DraftProblem): string {
  switch (p.kind) {
    case 'endpoint':
      return $localize`:@@agent.problem.endpoint:Enter an https:// address, or http:// to the machine itself, without a query.`;
    case 'service':
      return $localize`:@@agent.problem.service:Enter at most ${SERVICE_MAX}:max:\u00a0characters.`;
    case 'docs':
      return $localize`:@@agent.problem.docs:Enter an https:// address, or http:// to the machine itself, without a query.`;
    case 'turns':
      return $localize`:@@agent.problem.turns:Enter a whole number from ${formatCount(TURNS_MIN)}:min: to ${formatCount(TURNS_MAX)}:max:.`;
    case 'tokens':
      return $localize`:@@agent.problem.tokens:Enter a whole number from ${formatCount(TOKENS_MIN)}:min: to ${formatCount(TOKENS_MAX)}:max:.`;
    case 'retention':
      return $localize`:@@agent.problem.retention:Enter a whole number of days from ${formatCount(RETENTION_MIN)}:min: to ${formatCount(RETENTION_MAX)}:max:.`;
    case 'anonTurns':
      return $localize`:@@agent.problem.anon-turns:Enter a whole number from ${formatCount(ANON_TURNS_MIN)}:min: to ${formatCount(ANON_TURNS_MAX)}:max:.`;
    case 'atOnce':
      return $localize`:@@agent.problem.at-once:Enter a whole number from ${formatCount(AT_ONCE_MIN)}:min: to ${formatCount(AT_ONCE_MAX)}:max:.`;
  }
}
