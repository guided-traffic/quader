import { Component, DestroyRef, LOCALE_ID, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CiApi, CiClaimGroupOutcome, CiEvaluateResult, CiIssuerChoice, CiLeafResult, CiMapping, CiProfile } from '../../api/ci-api';
import { SessionStore } from '../../core/session-store';
import { mayExplain } from '../permissions/explain-entry';
import { explainRoute } from '../permissions/explanation-words';
import { ApiError } from '../../api/problem';
import { formatDuration } from '../../shared/access/duration';
import { SelectField, SelectOption } from '../../shared/access/fields';
import { asApiError } from '../../shared/paged-resource';
import { CiWarnings, DelegationScope, ciRoutes, claimGroupReasonText } from './ci-common';
import { claimsSatisfying, newId, parseClaimsInput, summarizeGrants, tierLabel } from './ci-model';
import { IssuerProfileInput, profileOf, sampleClaimsOf } from './ci-profiles';
import { ErrorNotice } from '../../shared/error-notice';
import { TechnicalDetails } from '../../shared/technical-details';
import { PageHeader } from '../../shared/ui/page-header';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';

const pretty = (v: unknown): string => JSON.stringify(v, null, 2);

/** One candidate of a dry run's trace, as the entry into the explainer needs it. */
type TraceEntry = CiEvaluateResult['trace'][number];

/**
 * The principal reference of a mapping of the trace (R-CI-009, Q-AUTHZ-214): `ci:<issuer>/<name>` in the system and the every-job tier,
 * `ci:<issuer>/<project>/<name>` in a project's, `ci:<issuer>/delegation:<id>/<name>` in a delegation's.
 */
export function mappingRef(issuer: string, entry: Pick<TraceEntry, 'tier' | 'mapping'>): string {
  const segment = entry.tier.startsWith('project:') ? entry.tier.slice('project:'.length) : entry.tier.startsWith('delegation:') ? entry.tier : '';
  return `ci:${issuer}/${segment ? `${segment}/` : ''}${entry.mapping}`;
}

/**
 * The repository the explainer is first asked about for a dry run (Q-UI-1816): the first literal repository of the resulting inline
 * grants, a project tier's bare key with its project; null where every selector is a pattern or a class, which the reader names there.
 */
export function explainRepositoryOf(result: Pick<CiEvaluateResult, 'grants'>, tier: string): string | null {
  const project = tier.startsWith('project:') ? tier.slice('project:'.length) : null;
  for (const g of result.grants?.inline ?? []) {
    for (const sel of g.repositories) {
      if (sel.startsWith('@') || /[*?[\]{}]/.test(sel)) continue;
      const parts = sel.split('/');
      if (parts.length === 2 && parts[0] && parts[1]) return sel;
      if (parts.length === 1 && project) return `${project}/${sel}`;
    }
  }
  return null;
}

/** One top-level claim in the form view: the value keeps the JSON type it had; `text` is what the field shows. */
interface ClaimRow {
  readonly id: number;
  readonly key: string;
  readonly value: unknown;
  readonly text: string;
}

const textOf = (v: unknown): string => (typeof v === 'string' ? v : JSON.stringify(v));

/** A typed text becomes the value of the type the claim had; a string stays a string, and anything that does not parse as that type is text. */
function valueFor(previous: unknown, text: string): unknown {
  if (typeof previous === 'string' || previous === undefined) return text;
  try {
    const parsed: unknown = JSON.parse(text);
    return typeof parsed === typeof previous || (parsed !== null && typeof previous === 'object' && typeof parsed === 'object') ? parsed : text;
  } catch {
    return text;
  }
}

/**
 * Why the exchange would fail, in the screen's words (R-CI-019, R-UI-214), by the reason of R-CI-008 the dry run answers. The dry
 * run's English detail and the reason itself are folded under Technical details.
 */
export function ciFailureText(failure: string): string {
  switch (failure) {
    case 'no_matching_mapping':
      return $localize`:@@ci.failure.no-mapping:No mapping of the issuer matches these claims.`;
    case 'fork_pipeline_refused':
      return $localize`:@@ci.failure.fork:The pipeline runs code of a fork, and no pipeline of a fork gets a token, whatever the mappings say.`;
    case 'grant_render_failed':
      return $localize`:@@ci.failure.render:A template of the grants could not be filled from these claims.`;
    case 'scope_malformed':
      return $localize`:@@ci.failure.scope-malformed:The scope cannot be read.`;
    case 'scope_not_granted':
      return $localize`:@@ci.failure.scope-not-granted:The scope asks for more than the matching mappings grant.`;
    case 'required_claim_missing':
      return $localize`:@@ci.failure.claim-missing:A claim the issuer requires is missing.`;
    case 'token_expired':
      return $localize`:@@ci.failure.expired:The token has expired at the time given.`;
    case 'token_not_yet_valid':
    case 'issued_in_future':
      return $localize`:@@ci.failure.not-yet-valid:The token is not valid yet at the time given.`;
    case 'subject_token_expires_too_soon':
      return $localize`:@@ci.failure.expires-soon:The token expires too soon for the shortest lifetime of a CI token.`;
    case 'ttl_below_minimum':
      return $localize`:@@ci.failure.ttl:The lifetime asked for is below the shortest a CI token may have.`;
    default:
      return $localize`:@@ci.failure.other:The exchange would be refused.`;
  }
}

/**
 * The claim tester (R-UI-036, R-CI-019): paste the claims of a job as JSON, or a compact ID token, and
 * see which mapping would match and why not the others. A pasted token is decoded here, header and
 * payload only and without any signature check, and at once replaced by its pretty-printed claims: the
 * token is dropped and never kept, and the request carries the claims alone. If the token's `exp` lies
 * in the future the screen says it is still a credential. The claims live in this component's signals;
 * nothing is written to browser storage and everything is gone when the route is left. With a project
 * the dry run covers the project's tier only (Q-CI-26), with a delegation that delegation's tier only (R-CI-023), whose delegate
 * reads the issuer's facts from the delegation. The names a matched mapping's `groupsFromClaim` rendered are rows of their own, each with
 * the group it adds or why it adds none (R-CI-024, Q-CI-108); the dry run finds no triggering user and no service account and says so.
 */
@Component({
  selector: 'quader-ci-claim-tester',
  imports: [Busy, DataTable, PageHeader, ErrorNotice, CiWarnings, RouterLink, SelectField, TechnicalDetails],
  template: `
    <quader-page-header heading="Claim tester" i18n-heading="@@ci.test.heading" />
    <p class="subject dot-separated" translate="no">
      @if (project(); as key) {
        <span>{{ key }}</span>
      }
      <span>{{ issuerName() }}</span>
      @if (delegation()) {
        <span translate="yes" i18n="@@ci.test.subject-delegation">Delegation</span>
      }
    </p>
    <p i18n="@@ci.test.hint">
      Check which mapping a job would match. This is a dry run: it issues no token and records nothing. Only the claims are sent to the server, never a token.
    </p>

    @if (project() && !issuer()) {
      <quader-select-field i18n-label="@@ci.test.issuer" label="Issuer" name="issuer" [options]="issuerOptions()" [loading]="issuersLoading() ? loadingIssuers : null" [value]="issuerChoice()" (valueChange)="issuerChoice.set($event)" />
    }
    @if (loadError(); as e) {
      <quader-error-notice [error]="e" (retry)="prepare()" />
    }

    <section class="card" aria-labelledby="ci-t-input">
      <h2 id="ci-t-input" i18n="@@ci.test.input">Claims</h2>
      <div class="view-switch segmented" role="group" aria-label="View" i18n-aria-label="@@ci.test.view">
        <button type="button" class="btn btn-default switch" [attr.aria-pressed]="view() === 'json'" (click)="showJson()" i18n="@@ci.test.view-json">JSON</button>
        <button type="button" class="btn btn-default switch" [attr.aria-pressed]="view() === 'form'" (click)="showForm()" i18n="@@ci.test.view-form">Form</button>
      </div>
      @if (view() === 'json') {
        <label class="block-label" for="ci-t-claims" i18n="@@ci.test.label">Claims as JSON, or paste an ID token</label>
        <textarea
          id="ci-t-claims"
          class="claims-input"
          rows="16"
          spellcheck="false"
          autocomplete="off"
          [value]="text()"
          [attr.aria-invalid]="inputError() ? 'true' : null"
          [attr.aria-describedby]="describedBy()"
          (input)="edit($any($event.target).value)"
        ></textarea>
      } @else {
        <p class="muted" id="ci-t-form-hint" i18n="@@ci.test.form-hint">
          The top-level claims, one per row. A value keeps the type it has (a number stays a number, an object stays an object); a new claim is text.
        </p>
        <div class="claim-rows" role="group" aria-labelledby="ci-t-input" aria-describedby="ci-t-form-hint">
          @for (row of rows(); track row.id; let i = $index) {
            <div class="claim-row">
              <div class="claim-field">
                <input class="claim-input" type="text" [name]="'claim-key-' + row.id" [value]="row.key" spellcheck="false" autocomplete="off" [attr.aria-label]="keyLabel(i)" (input)="setKey(row.id, $any($event.target).value)" />
              </div>
              <div class="claim-field">
                <input class="claim-input" type="text" [name]="'claim-value-' + row.id" [value]="row.text" spellcheck="false" autocomplete="off" [attr.aria-label]="valueLabel(i)" (input)="setValue(row.id, $any($event.target).value)" />
              </div>
              <button class="btn btn-tertiary" type="button" [attr.aria-label]="removeLabel(i)" (click)="removeRow(row.id)" i18n="@@ci.test.remove-claim">Remove</button>
            </div>
          }
        </div>
        <button class="btn btn-default" type="button" (click)="addRow()" i18n="@@ci.test.add-claim">Add claim</button>
      }
      @if (inputError(); as message) {
        <p class="field-error" id="ci-t-error">{{ message }}</p>
      }
      @if (fromToken()) {
        <p class="hint" role="status" id="ci-t-token-note">
          <!-- Nothing to act on: no icon, as ⓘ is the help sign alone (Q-UI-1628). -->
          <span i18n="@@ci.test.token-decoded">The pasted token was decoded in your browser and discarded. Only its claims are used, and the signature was not checked.</span>
        </p>
      }
      @if (stillValid()) {
        <p class="hint warn" role="alert" id="ci-t-token-valid">
          <span class="material-icons" aria-hidden="true">warning</span>
          <span i18n="@@ci.test.token-valid">The token's expiry lies in the future, so it is still a valid credential until then. It is not kept here, but remove it from wherever you copied it from, and revoke the job if it was not a test.</span>
        </p>
      }
      <div class="row-actions">
        <button class="btn btn-confirm" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="evaluate()" i18n="@@ci.test.evaluate">Evaluate</button>
        <button class="btn btn-default" type="button" (click)="insertSample()" i18n="@@ci.test.sample-claims">Insert sample claims</button>
      </div>
    </section>

    @if (error(); as e) {
      <quader-error-notice [error]="e" />
    }

    @if (result(); as r) {
      <section class="card" aria-labelledby="ci-t-result" aria-live="polite">
        <h2 id="ci-t-result" i18n="@@ci.test.result">Result</h2>
        @if (r.selected.length === 0) {
          <p class="verdict bad" role="status">
            <span class="material-icons" aria-hidden="true">cancel</span>
            <strong i18n="@@ci.test.no-match">No mapping matches; the exchange would fail.</strong>
          </p>
        } @else if (r.failure) {
          <p class="verdict bad" role="status">
            <span class="material-icons" aria-hidden="true">cancel</span>
            <strong i18n="@@ci.test.would-fail">A mapping matches, but the exchange would still fail.</strong>
          </p>
        } @else {
          <p class="verdict ok" role="status">
            <span class="material-icons" aria-hidden="true">check_circle</span>
            <strong i18n="@@ci.test.match">Matched:</strong>&ngsp;<span translate="no">{{ r.selected.join(', ') }}</span>
          </p>
        }
        @if (r.failure; as failure) {
          <p data-testid="ci-test-failure">{{ failureText(failure) }}</p>
          <quader-technical-details [text]="r.detail ?? null" [code]="failure" />
        }

        <h3 i18n="@@ci.test.candidates">Mappings looked at</h3>
        @for (entry of r.trace; track entry.tier + '/' + entry.mapping) {
          <div class="candidate" [class.picked]="entry.mapping === mapping()">
            <p class="candidate-head">
              <strong translate="no">{{ entry.mapping }}</strong>
              <span class="muted">{{ tier(entry.tier) }}</span>
              @if (entry.matched) {
                <span class="ok"><span class="material-icons" aria-hidden="true">check_circle</span> <ng-container i18n="@@ci.test.matched">Matched</ng-container></span>
                @if (!entry.contributes) {
                  <span class="warn"><span class="material-icons" aria-hidden="true">warning</span> <ng-container i18n="@@ci.test.not-contributing">but gives nothing: another project's pipeline is refused by this mapping</ng-container></span>
                }
              } @else {
                <span class="bad"><span class="material-icons" aria-hidden="true">cancel</span> <ng-container i18n="@@ci.test.not-matched">Did not match</ng-container></span>
              }
              @if (entry.mapping === mapping()) {
                <span class="badge" i18n="@@ci.test.selected-mapping">The mapping you came from</span>
              }
              @if (explainOf(r, entry); as e) {
                <!-- What the mapping's grants give, in the explainer (Q-UI-1816): the mapping as principal, not the token of the dry run. -->
                <a class="btn btn-default btn-sm explain" [routerLink]="e.commands" [queryParams]="e.queryParams" data-testid="ci-test-explain" i18n="@@explain.access"
                  >Explain access</a
                >
              }
            </p>
            <!-- The failed condition stands in the table below; the selection's English sentence for it is a technical detail. -->
            @if (entry.detail && !entry.matched) {
              <quader-technical-details [text]="entry.detail" />
            }
            @if ((entry.leaves ?? []).length > 0) {
              <!-- The list's table: its rows stack at a phone's width instead of scrolling sideways (R-UI-174, R-UI-215); every mapping's
                   conditions share their column lines (R-UI-277). -->
              <quader-data-table [caption]="leavesCaption(entry.mapping)" [columns]="leafColumns" [empty]="false" group="ci-test-conditions">
                @for (l of entry.leaves; track l.pointer) {
                  <tr [class.failed]="!l.passed">
                    <th scope="row" translate="no"><code>{{ l.claim }}</code> {{ l.operator }}</th>
                    <!-- A list of values, or a pattern, wraps (R-UI-171): it is no single identifier. -->
                    <td translate="no" class="wrap">{{ l.expected.join(', ') }}</td>
                    <td translate="no" class="wrap">{{ actual(l) }}</td>
                    <td>
                      @if (l.passed) {
                        <span class="ok"><span class="material-icons" aria-hidden="true">check_circle</span> <ng-container i18n="@@ci.test.pass">Passed</ng-container></span>
                      } @else {
                        <span class="bad"><span class="material-icons" aria-hidden="true">cancel</span> <ng-container i18n="@@ci.test.fail">Failed</ng-container></span>
                      }
                    </td>
                  </tr>
                }
              </quader-data-table>
            }
          </div>
        }

        @if (r.grants; as g) {
          <h3 i18n="@@ci.test.grants">Resulting grants</h3>
          <p class="muted" i18n="@@ci.test.grants-hint">Templates are resolved with the claims above.</p>
          <ul class="grant-list" translate="no">
            @for (line of grantLines(g); track $index) {
              <li>{{ line }}</li>
            }
          </ul>
          @if (g.triggeringUser || (g.serviceAccounts ?? []).length > 0) {
            <p class="muted" data-testid="ci-test-not-resolved" i18n="@@ci.test.not-resolved">
              The dry run finds neither the person who started the job nor the service accounts: they are read when a real token is issued and used.
            </p>
          }
        }
        @if (r.claimGroups.length > 0) {
          <!-- The names the claim gave, each with the group it adds or why it adds none (R-CI-024, Q-CI-108). -->
          <h3 i18n="@@ci.test.claim-groups">Groups from the claim</h3>
          <div class="scroll" data-testid="ci-test-claim-groups">
            <table class="data claim-groups">
              <caption class="visually-hidden" i18n="@@ci.test.claim-groups">Groups from the claim</caption>
              <thead>
                <tr>
                  <th scope="col" i18n="@@ci.test.col.claim-name">Name</th>
                  <th scope="col" i18n="@@ci.test.col.result">Result</th>
                </tr>
              </thead>
              <tbody>
                @for (c of r.claimGroups; track c.name) {
                  <tr [class.failed]="!c.groupId">
                    <th scope="row" translate="no" class="wrap-name">{{ c.name }}</th>
                    <td>
                      @if (c.groupId) {
                        <span class="ok"><span class="material-icons" aria-hidden="true">check_circle</span> <ng-container i18n="@@ci.test.claim-group-added">Adds the group</ng-container></span>
                      } @else {
                        <span class="bad"><span class="material-icons" aria-hidden="true">cancel</span> <ng-container i18n="@@ci.test.claim-group-ignored">Ignored</ng-container></span>&ngsp;<span class="reason">{{ reason(c) }}</span>
                      }
                    </td>
                  </tr>
                }
              </tbody>
            </table>
          </div>
        }
        @if (r.selected.length > 0 && !r.failure) {
          <h3 i18n="@@ci.test.token">The token that would be issued</h3>
          <dl class="facts">
            <dt i18n="@@ci.test.token-type">Type</dt>
            <dd><code translate="no">qdr_cit_…</code> <ng-container i18n="@@ci.test.token-type-text">(CI token)</ng-container></dd>
            <dt i18n="@@ci.test.token-scope">Scope</dt>
            <dd translate="no">{{ r.scope || '–' }}</dd>
            <dt i18n="@@ci.test.token-lifetime">Lifetime</dt>
            <dd>{{ r.ttlSeconds ? lifetime(r.ttlSeconds) : '–' }}</dd>
          </dl>
        }
        <quader-ci-warnings [warnings]="r.warnings ?? []" heading="Warnings of the dry run" i18n-heading="@@ci.test.warnings" />
      </section>
    }
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .block-label {
      display: block;
      margin-block: var(--quader-space-2) var(--quader-space-1);
      font: var(--quader-type-label-large);
    }
    .claims-input {
      box-sizing: border-box;
      inline-size: 100%;
      padding: var(--quader-space-2);
      border: 1px solid var(--quader-border-strong);
      border-radius: var(--quader-radius-s);
      background: var(--quader-surface-raised);
      color: var(--quader-on-surface);
      font-family: var(--quader-font-mono);
      font-size: 0.8125rem;
    }
    .view-switch {
      margin-block-end: var(--quader-space-2);
    }
    .claim-rows {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      margin-block-end: var(--quader-space-2);
    }
    .claim-row {
      display: grid;
      grid-template-columns: minmax(8rem, 1fr) minmax(8rem, 2fr) auto;
      gap: var(--quader-space-2);
      align-items: center;
    }
    .claim-field {
      display: block;
    }
    .claim-input {
      box-sizing: border-box;
      inline-size: 100%;
      padding: var(--quader-space-2);
      border: 1px solid var(--quader-border-strong);
      border-radius: var(--quader-radius-s);
      background: var(--quader-surface-raised);
      color: var(--quader-on-surface);
      font-family: var(--quader-font-mono);
      font-size: 0.8125rem;
    }
    .hint {
      display: flex;
      gap: var(--quader-space-2);
      align-items: flex-start;
      margin-block: var(--quader-space-2);
      padding: var(--quader-space-2) var(--quader-space-3);
      border: 1px solid var(--quader-border-strong);
      border-radius: var(--quader-radius-s);
    }
    .hint.warn {
      border-color: var(--quader-status-warn);
    }
    /* The icon stands on the middle of the verdict's first line (R-UI-175): a verdict that wraps at a phone's width keeps it there. */
    /* Two columns that share the width: a name and a reason wrap inside it, so the table fits a phone's width (R-UI-215). */
    .claim-groups {
      table-layout: fixed;
      inline-size: 100%;
    }
    .claim-groups tbody th {
      white-space: normal;
      overflow-wrap: anywhere;
    }
    .verdict {
      display: flex;
      gap: var(--quader-space-2);
      align-items: flex-start;
      font: var(--quader-type-title-medium);
    }
    h3 {
      margin: var(--quader-space-4) 0 var(--quader-space-2);
      font: var(--quader-type-title-small);
    }
    .candidate {
      margin-block: var(--quader-space-2);
      padding: var(--quader-space-2) var(--quader-space-3);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-m);
    }
    .candidate.picked {
      border-color: var(--quader-accent);
    }
    .candidate-head {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-3);
      align-items: center;
      margin: 0;
    }
    .candidate-head .explain {
      margin-inline-start: auto;
    }
    tr.failed th,
    tr.failed td {
      background: color-mix(in srgb, var(--quader-status-bad) 8%, transparent);
    }
    .grant-list {
      margin: 0;
      padding-inline-start: var(--quader-space-4);
    }
  `,
})
export class ClaimTester {
  /** Route parameter `:issuer`, or the query parameter of a project's tester. */
  readonly issuer = input<string | undefined>();
  /** Route parameter `:project`: the project whose tier is tested. */
  readonly project = input<string | null>(null);
  /** Query parameter `mapping`: the mapping the tester was opened from; its candidate is marked and the claims start out matching it. */
  readonly mapping = input<string | undefined>();
  /** Query parameter `delegation`: the delegation whose tier is tested (R-CI-023). */
  readonly delegation = input<string | null>(null);
  /** Route data `delegate`: the tester is the delegate's own, under `/ci` (Q-UI-1860). */
  readonly delegate = input(false);
  private readonly scope = computed<DelegationScope | null>(() => {
    const id = this.delegation();
    return id ? { id, delegate: this.delegate() } : null;
  });

  private readonly api = inject(CiApi);
  private readonly locale = inject(LOCALE_ID);
  private readonly session = inject(SessionStore);

  protected readonly issuerChoice = signal('');
  protected readonly issuerName = computed(() => this.issuer() || this.issuerChoice());
  protected readonly issuerOptions = signal<readonly SelectOption[]>([]);
  /** The issuer select is held while the project's issuers load (Q-UI-334). */
  protected readonly issuersLoading = signal(true);
  protected readonly loadingIssuers = $localize`:@@ci.test.issuers-loading:Loading issuers…`;
  private choices: readonly CiIssuerChoice[] = [];
  private issuerUrl = '';
  private audience = '';
  /** The CI system of the chosen issuer, whose token the sample is (R-CI-031). */
  private issuerProfile: IssuerProfileInput | null = null;
  private profiles: readonly CiProfile[] = [];

  /** Which view edits the claims; the JSON text is the one source and the form view writes into it on every change. */
  protected readonly view = signal<'json' | 'form'>('json');
  protected readonly rows = signal<readonly ClaimRow[]>([]);

  /** The claims text. It is a signal of this component only: no store, no browser storage (R-UI-036). */
  protected readonly text = signal('');
  protected readonly fromToken = signal(false);
  protected readonly stillValid = signal(false);
  protected readonly inputError = signal<string | null>(null);
  protected readonly result = signal<CiEvaluateResult | null>(null);
  protected readonly error = signal<ApiError | null>(null);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly busy = signal(false);

  protected readonly tier = tierLabel;
  protected readonly failureText = ciFailureText;
  protected readonly describedBy = computed(() =>
    [this.inputError() ? 'ci-t-error' : null, this.fromToken() ? 'ci-t-token-note' : null].filter(Boolean).join(' ') || null,
  );

  constructor() {
    const ref = inject(DestroyRef);
    // The claims are gone when the route is left (R-UI-036).
    ref.onDestroy(() => {
      this.text.set('');
      this.result.set(null);
    });
    effect(() => {
      this.issuer();
      this.project();
      this.mapping();
      this.delegation();
      this.issuerChoice();
      untracked(() => void this.prepare());
    });
  }

  protected back(): string[] {
    return this.mapping() && this.issuerName()
      ? ciRoutes.mapping(this.project(), this.issuerName(), this.mapping()!, this.scope())
      : ciRoutes.overview(this.project(), this.issuerName() || null, this.scope());
  }

  protected backQuery(): Record<string, string> | null {
    return this.mapping() ? ciRoutes.mappingQuery(this.project(), this.issuerName(), this.scope()) : null;
  }

  /** Reads what the sample needs (the issuer's URL and audience) and, when a mapping is named, the mapping, so the claims start out matching it. */
  protected async prepare(): Promise<void> {
    const project = this.project();
    try {
      this.profiles = await this.api.profiles().catch(() => []);
      if (project) {
        try {
          this.choices = await this.api.projectIssuers(project);
        } finally {
          this.issuersLoading.set(false);
        }
        this.issuerOptions.set([
          { value: '', label: $localize`:@@ci.test.issuer-choose:Choose an issuer` },
          ...this.choices.map((c) => ({ value: c.name, label: c.name })),
        ]);
        const chosen = this.choices.find((c) => c.name === this.issuerName());
        this.issuerUrl = chosen?.issuer ?? '';
        this.issuerProfile = chosen ?? null;
        this.audience = document.location.origin;
      } else if (this.issuer() && this.delegation()) {
        // A delegate reads no issuer: its delegation carries what the sample needs (R-CI-023).
        const d = (await this.api.getDelegation(this.issuer()!, this.delegation()!)).value;
        this.issuerUrl = d.issuerProfile.issuer;
        this.issuerProfile = d.issuerProfile;
        this.audience = document.location.origin;
      } else if (this.issuer()) {
        const i = (await this.api.getIssuer(this.issuer()!)).value;
        this.issuerUrl = i.issuer;
        this.issuerProfile = i;
        this.audience = i.allowedAudiences[0] ?? '';
      }
      if (this.mapping() && this.issuerName() && this.text() === '') {
        const m: CiMapping = (await this.api.getMapping(this.issuerName(), this.mapping()!, project, this.delegation())).value;
        this.text.set(pretty(claimsSatisfying(this.sample(), m.match)));
        if (this.view() === 'form') this.showForm();
      }
      // The failure stays until the answer, so the notice stays in place while it reads again (R-UI-216).
      this.loadError.set(null);
    } catch (e) {
      this.loadError.set(asApiError(e));
    }
  }

  private sample(): Record<string, unknown> {
    const now = Math.floor(Date.now() / 1000);
    const p = this.issuerProfile ? profileOf(this.profiles, this.issuerProfile.kind, this.issuerProfile.recipe) : null;
    return sampleClaimsOf(p, this.issuerUrl, this.audience, now) ?? { iss: this.issuerUrl, aud: this.audience, iat: now, nbf: now, exp: now + 300 };
  }

  protected insertSample(): void {
    this.fromToken.set(false);
    this.stillValid.set(false);
    this.inputError.set(null);
    this.text.set(pretty(this.sample()));
    if (this.view() === 'form') this.showForm();
  }

  /**
   * Every change of the text. A compact token is decoded and replaced by its claims in the same step, so
   * the token itself is never held (R-UI-036); anything else stays as typed.
   */
  protected edit(value: string): void {
    const parsed = parseClaimsInput(value, Math.floor(Date.now() / 1000));
    if (parsed.kind === 'jwt') {
      this.text.set(pretty(parsed.claims));
      this.fromToken.set(true);
      this.stillValid.set(parsed.stillValid);
      this.inputError.set(null);
      return;
    }
    this.text.set(value);
    this.fromToken.set(false);
    this.stillValid.set(false);
    this.inputError.set(null);
  }

  protected showJson(): void {
    this.view.set('json');
  }

  /** Shows the top-level claims as rows; JSON that is not an object stays in the JSON view until it is fixed. */
  protected showForm(): void {
    const parsed = parseClaimsInput(this.text(), Math.floor(Date.now() / 1000));
    if (parsed.kind === 'error') {
      this.inputError.set($localize`:@@ci.test.err.fix-json:Fix the JSON first: the form view shows an object of claims.`);
      return;
    }
    if (parsed.kind === 'jwt') this.edit(this.text());
    this.inputError.set(null);
    this.rows.set(Object.entries(parsed.claims).map(([key, value]) => ({ id: newId(), key, value, text: textOf(value) })));
    this.view.set('form');
  }

  /** Writes the rows into the JSON text, so the two views are always the same claims. */
  private writeRows(rows: readonly ClaimRow[]): void {
    this.rows.set(rows);
    this.fromToken.set(false);
    this.stillValid.set(false);
    this.text.set(pretty(Object.fromEntries(rows.filter((r) => r.key.trim() !== '').map((r) => [r.key.trim(), r.value]))));
  }

  protected setKey(id: number, key: string): void {
    this.writeRows(this.rows().map((r) => (r.id === id ? { ...r, key } : r)));
  }
  protected setValue(id: number, text: string): void {
    this.writeRows(this.rows().map((r) => (r.id === id ? { ...r, text, value: valueFor(r.value, text) } : r)));
  }
  protected addRow(): void {
    this.rows.update((rows) => [...rows, { id: newId(), key: '', value: '', text: '' }]);
  }
  protected removeRow(id: number): void {
    this.writeRows(this.rows().filter((r) => r.id !== id));
  }
  protected keyLabel = (i: number): string => $localize`:@@ci.test.claim-name:Claim name ${i + 1}:number:`;
  protected valueLabel = (i: number): string => $localize`:@@ci.test.claim-value:Claim value ${i + 1}:number:`;
  protected removeLabel = (i: number): string => $localize`:@@ci.test.claim-remove:Remove claim ${i + 1}:number:`;

  private problemText(reason: 'empty' | 'not-json' | 'not-object' | 'bad-token'): string {
    switch (reason) {
      case 'empty':
        return $localize`:@@ci.test.err.empty:Enter the claims as JSON, or paste an ID token.`;
      case 'not-object':
        return $localize`:@@ci.test.err.not-object:The claims must be a JSON object.`;
      case 'bad-token':
        return $localize`:@@ci.test.err.bad-token:This looks like a token, but its header or payload is not valid.`;
      default:
        return $localize`:@@ci.test.err.not-json:This is neither a JSON object nor an ID token.`;
    }
  }

  protected async evaluate(): Promise<void> {
    const parsed = parseClaimsInput(this.text(), Math.floor(Date.now() / 1000));
    if (parsed.kind === 'error') {
      this.inputError.set(this.problemText(parsed.reason));
      return;
    }
    if (!this.issuerName()) {
      this.inputError.set($localize`:@@ci.test.err.issuer:Choose an issuer first.`);
      return;
    }
    this.busy.set(true);
    this.error.set(null);
    this.result.set(null);
    try {
      // The request holds the claims and nothing else: not the token, not its signature.
      this.result.set(await this.api.evaluate(this.issuerName(), { claims: parsed.claims }, this.project(), this.delegation()));
    } catch (e) {
      this.error.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  /**
   * **Explain access** of a matched mapping that contributes (R-UI-036, Q-UI-1816): the explainer with the mapping as principal, its grants
   * as stored and a template's grant conditional, first asked about a repository of the resulting grants. The token of the dry run does not
   * exist and the explainer takes no claims, so what only a job's claims give (the claim's groups, the service accounts, the triggering
   * user's bound) is not explained there. Offered to a reader who may explain (`policies:read` and `identities:read`, Q-AUTHZ-401).
   */
  protected explainOf(r: CiEvaluateResult, entry: TraceEntry): ReturnType<typeof explainRoute> | null {
    if (!entry.matched || !entry.contributes || !this.issuerName() || !mayExplain(this.session)) return null;
    return explainRoute({
      principal: mappingRef(this.issuerName(), entry),
      repository: explainRepositoryOf(r, entry.tier) ?? undefined,
      action: 'read',
    });
  }

  protected grantLines = summarizeGrants;
  protected lifetime = (seconds: number): string => formatDuration(seconds, this.locale);
  protected actual = (l: CiLeafResult): string => (l.absent ? $localize`:@@ci.test.absent:(absent)` : l.actual.join(', '));
  protected reason = (c: CiClaimGroupOutcome): string => (c.reason ? claimGroupReasonText(c.reason) : '');
  protected leavesCaption = (name: string): string => $localize`:@@ci.test.leaves-caption:Conditions of ${name}:name:`;
  /** The columns of a mapping's conditions: the condition takes the room the values leave. */
  protected readonly leafColumns: readonly TableColumn[] = [
    { id: 'condition', label: $localize`:@@ci.test.col.condition:Condition`, prefer: true },
    { id: 'expected', label: $localize`:@@ci.test.col.expected:Expected` },
    { id: 'actual', label: $localize`:@@ci.test.col.actual:Actual` },
    { id: 'result', label: $localize`:@@ci.test.col.result:Result` },
  ];
}
