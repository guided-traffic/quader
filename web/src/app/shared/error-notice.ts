import {
  Component,
  DestroyRef,
  ElementRef,
  EventEmitter,
  LOCALE_ID,
  OnInit,
  Output,
  afterNextRender,
  computed,
  effect,
  inject,
  input,
  signal,
  untracked,
} from '@angular/core';
import { ApiError, fieldRule } from '../api/problem';
import { LIVE_FAST_MS, LIVE_MAX_BACKOFF_MS } from '../core/live-refresh';
import { Notifier } from '../core/notifier';
import { PageVisibility } from '../core/page-visibility';
import { SessionEnd } from '../core/session-end';
import { CopyButton } from './copy-button';
import { FailureGroups } from './failure-groups';
import {
  FAILURE_WORDS,
  callText,
  callsOf,
  cutNote,
  failureReport,
  failureSentence,
  hasTechnicalDetails,
  otherMembers,
  requestIdsOf,
  secondsText,
  serverMessage,
  statusText,
  timeText,
  timesText,
} from './failure-report';
import { TechnicalDetails } from './technical-details';

/** A write may be offered again by the person (never by itself) after these: no answer, or a gateway's or a starting server's. */
const RETRY_WRITE = new Set([0, 502, 503, 504]);

/**
 * The refusals of what was asked, which the same request gets again however often it is sent: a request that is malformed or names
 * nothing the operation applies to (400, `invalid_path`, `not_applicable`), a method or a media type the operation does not take (405,
 * 406, 415), a request too large or too long (413, 414), a field problem (422). A 403, a 404 or a 409 may change with what another
 * person does meanwhile, and stay offered again.
 */
const REFUSED_AS_ASKED = new Set([400, 405, 406, 413, 414, 415, 422]);

/** The server refused the request as it was asked (`REFUSED_AS_ASKED`): no Retry is offered for it, read or write (Q-UI-2409). */
export function refusedAsAsked(error: ApiError): boolean {
  return error.answer.fault === null && !error.answer.unreadable && REFUSED_AS_ASKED.has(error.status);
}

/** The person may offer the failed call again: a read, or a write that got no answer or a gateway's; never a refusal as asked. */
function offeredAgain(error: ApiError): boolean {
  if (refusedAsAsked(error)) return false;
  return error.isRead || error.answer.fault !== null || RETRY_WRITE.has(error.status);
}

/**
 * A failure that may pass by itself: no answer, a server's or a gateway's failure, a timeout, a rate limit, an answer that could
 * not be read. A refusal of the request (403, 404, 422) does not pass by reading again, and a failure of the page's own code repeats.
 */
export function passes(error: ApiError): boolean {
  if (error.answer.fault !== null && !error.answer.unreadable) return false;
  const s = error.status;
  return s === 0 || s >= 500 || s === 408 || s === 429 || error.answer.unreadable;
}

/**
 * The wait before a notice reads its view again by itself (R-UI-216, Q-UI-1184): 3 s after the first failure of the call, twice as
 * long after each further one, up to 5 minutes (the back-off of R-UI-213), and never less than the answer's `Retry-After`.
 */
export function retryWaitMs(error: ApiError): number {
  const backoff = Math.min(LIVE_FAST_MS * 2 ** Math.max(0, error.answer.inRow - 1), LIVE_MAX_BACKOFF_MS);
  return Math.max(backoff, (error.retryAfterSeconds ?? 0) * 1000);
}

/**
 * Renders a failed API call (R-UI-042, R-UI-216): a sentence in the reader's language for every failure, the facts of the answer
 * visible below it (its status, the call, the time, the request ID with Copy, the code, the server's own sentence, Retry-After, a
 * call sent twice, the failures in a row), what can be long folded under **Technical details** (the body of an answer that is no
 * problem document as text, its content type, its headers, the field problems, the problem's other members), **Copy report** for
 * the whole of it as plain text, and **Retry** for every failed read and for a write that got no answer or a gateway's, never for a
 * refusal of the request as it was asked (400, 422 …), which a repeat cannot change.
 *
 * A failed read whose failure may pass reads its view again by itself while the window is seen, after 3 s, 6 s, 12 s … up to 5
 * minutes, and says so; a write is never repeated by itself. Notices of one cause in one place are one notice (`FailureGroups`):
 * the first names every call and retries every view; the others show nothing.
 *
 * A failure that says the caller is signed out shows nothing while the session has ended (R-UI-004): the dialog "Your session has
 * ended" is the one message, and the shell's calm line stands in place of the screen.
 */
@Component({
  selector: 'quader-error-notice',
  imports: [CopyButton, TechnicalDetails],
  host: { '[attr.hidden]': 'follower() || silent() ? "" : null' },
  template: `
    @if (!follower() && !silent()) {
      <div class="notice" data-testid="error-notice">
        <span class="material-icons" aria-hidden="true">error</span>
        <div class="body">
          <!-- The sentence alone is the alert: the facts change at every try (the time, the count), which must not be announced. -->
          <p class="text" role="alert">{{ sentence() }}</p>
          @if (retryNote(); as note) {
            <p class="retry-note">{{ note }}</p>
          }
          <dl class="facts failure-facts">
            <dt>{{ words.status }}</dt>
            <dd>
              @if (status(); as s) {
                <code translate="no">{{ s }}</code>
              } @else {
                {{ words.noAnswer }}
              }
            </dd>
            @if (calls().length > 0) {
              <dt>{{ calls().length > 1 ? words.calls : words.call }}</dt>
              <dd>
                <!-- By place, as the request IDs below: a notice that stays while its view reads again gets the next failure's call and
                     ID, a new string at the same place, which a track by the string itself would destroy and create anew (NG0956). -->
                @for (c of calls(); track $index) {
                  <code class="call" translate="no">{{ c }}</code>
                }
              </dd>
            }
            <dt>{{ words.time }}</dt>
            <dd><time [attr.datetime]="at().toISOString()">{{ time() }}</time></dd>
            @if (requestIds().length > 0) {
              <dt>{{ words.requestId }}</dt>
              <dd>
                <!-- A request ID is no hash, though it has a hash's shape: it stays beside the failure for support (R-UI-042, R-UI-283). -->
                @for (id of requestIds(); track $index) {
                  <span class="request" data-not-hash>
                    <code translate="no">{{ id }}</code>
                    <quader-copy-button [value]="id" [label]="copyIdLabel" [quiet]="true" />
                  </span>
                }
              </dd>
            }
            @if (error().code; as code) {
              <dt>{{ words.code }}</dt>
              <dd><code translate="no">{{ code }}</code></dd>
            }
            @if (serverText(); as text) {
              <dt>{{ words.serverMessage }}</dt>
              <dd lang="en" translate="no">{{ text }}</dd>
            }
            @if (retryAfterText(); as wait) {
              <dt>{{ words.retryAfter }}</dt>
              <dd>{{ wait }}</dd>
            }
            @if (error().afterRetry) {
              <dt>{{ words.attempts }}</dt>
              <dd>{{ words.sentTwice }}</dd>
            }
            @if (error().answer.inRow > 1) {
              <dt>{{ words.inRow }}</dt>
              <dd>{{ inRowText() }}</dd>
            }
          </dl>
          @if (details()) {
            <quader-technical-details>
              <dl class="facts failure-details">
                @if (error().answer.fault; as fault) {
                  <dt>{{ words.fault }}</dt>
                  <dd><code lang="en" translate="no">{{ fault }}</code></dd>
                }
                @if (error().answer.contentType; as type) {
                  <dt>{{ words.contentType }}</dt>
                  <dd><code translate="no">{{ type }}</code></dd>
                }
                @if (error().problem?.type; as type) {
                  <dt>{{ words.type }}</dt>
                  <dd><code translate="no">{{ type }}</code></dd>
                }
                @if (error().problem?.instance; as instance) {
                  <dt>{{ words.instance }}</dt>
                  <dd><code translate="no">{{ instance }}</code></dd>
                }
                @if (fields().length > 0) {
                  <dt>{{ words.fields }}</dt>
                  <dd>
                    <ul class="fields">
                      @for (f of fields(); track $index) {
                        <li>
                          <code translate="no">{{ f.pointer || '/' }}</code>&ngsp;<code translate="no">{{ rule(f) }}</code>
                          @if (f.detail) {
                            &ngsp;<span lang="en" translate="no">{{ f.detail }}</span>
                          }
                        </li>
                      }
                    </ul>
                  </dd>
                }
                @for (m of members(); track m[0]) {
                  <dt>{{ words.members }} · <code translate="no">{{ m[0] }}</code></dt>
                  <dd><code translate="no">{{ m[1] }}</code></dd>
                }
                @if (error().answer.headers.length > 0) {
                  <dt>{{ words.headers }}</dt>
                  <dd>
                    <pre class="raw" translate="no">{{ headerText() }}</pre>
                  </dd>
                }
                @if (error().answer.body; as body) {
                  <dt>{{ words.body }}</dt>
                  <dd>
                    @if (cut(); as note) {
                      <p class="cut">{{ note }}</p>
                    }
                    <!-- The body as text, never as markup: a gateway's error page is shown as it was sent (Q-UI-1186). -->
                    <pre class="raw" translate="no">{{ body }}</pre>
                  </dd>
                }
              </dl>
            </quader-technical-details>
          }
          <div class="actions">
            @if (retryable()) {
              <button class="btn btn-default" type="button" (click)="retryAll()" i18n="@@error.retry">Retry</button>
            }
            <button class="btn btn-default" type="button" (click)="copyReport()">
              <span class="material-icons" aria-hidden="true">content_copy</span>
              <ng-container i18n="@@error.copy-report">Copy report</ng-container>
            </button>
          </div>
        </div>
      </div>
    }
  `,
  styles: `
    .notice {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-3);
      padding: var(--quader-space-3) var(--quader-space-4);
      border: 1px solid var(--quader-error);
      border-radius: var(--quader-radius-m);
      background: var(--quader-error-container);
      color: var(--quader-on-error-container);
    }
    /* The icon stands on the middle of the message's first line (R-UI-175): 24 px on a line of 21 px. */
    .notice > .material-icons {
      margin-block: calc((var(--quader-line) - 24px) / 2);
    }
    .body {
      flex: 1 1 auto;
      min-inline-size: 0;
    }
    p {
      margin: 0;
    }
    .text {
      font-weight: 600;
    }
    .retry-note,
    .cut {
      margin-block-start: var(--quader-space-1);
    }
    .failure-facts {
      margin-block-start: var(--quader-space-2);
    }
    /* A path, a request ID, a header and a body break inside themselves where the line ends: they never push the page sideways
       (R-UI-173), and a body grows the notice instead of scrolling by itself (R-UI-215). */
    code,
    .raw {
      overflow-wrap: anywhere;
    }
    .raw {
      margin: 0;
      white-space: pre-wrap;
      font-size: 0.8125rem;
    }
    .call {
      display: block;
    }
    .request {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    .request code {
      min-inline-size: 0;
    }
    /* The copy button stands on the middle of the request ID's line (R-UI-175). */
    .request quader-copy-button {
      flex: none;
      margin-block: calc((var(--quader-line) - 2rem) / 2);
    }
    .fields {
      margin: 0;
      padding-inline-start: var(--quader-space-4);
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-3);
    }
    quader-technical-details {
      margin-block-start: var(--quader-space-2);
    }
  `,
})
export class ErrorNotice implements OnInit {
  readonly error = input.required<ApiError>();
  /**
   * The sentence in place of the code's, where the screen knows more than the code: the sign-in with a security key, whose refusal
   * `invalid_credentials` may be the key as well as the password (R-AUTH-048). Null says the code's sentence.
   */
  readonly text = input<string | null>(null);
  /**
   * The members of the problem the screen shows in its own form beside the notice (a preview's `failure` as its stages, R-UI-299):
   * they are not repeated as raw members under **Technical details** nor in the report, which gets `report` in their place.
   */
  readonly told = input<readonly string[]>([]);
  /** The text of what the screen shows beside the notice, for **Copy report**, after the facts; null for none. */
  readonly report = input<string | null>(null);
  /**
   * Reads the notice's view again: by the person's **Retry**, and by itself after a failed read that may pass. A decorated output
   * of an `EventEmitter`, whose `observed` tells whether the screen bound it: without a binding there is nothing to read again, and
   * no **Retry** is offered.
   */
  @Output() readonly retry = new EventEmitter<void>();

  private readonly locale = inject(LOCALE_ID);
  private readonly notifier = inject(Notifier);
  private readonly groups = inject(FailureGroups);
  private readonly visibility = inject(PageVisibility);
  private readonly sessionEnd = inject(SessionEnd);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly id = this.groups.newId();
  private readonly group = this.groups.groupOf(this.id);

  protected readonly words = FAILURE_WORDS;
  protected readonly copyIdLabel = $localize`:@@error.copy-request-id:Copy request ID`;
  /** The screen bound `(retry)`: set once the bindings exist. */
  private readonly bound = signal(false);
  /**
   * A read again runs, started by the notice itself or by the person's Retry: the notice stays in place and says so until its view
   * answers or fails again (Q-UI-1197).
   */
  private readonly trying = signal(false);

  /** The read answered that the session has ended, and it has: the session's dialog says so, not a technical error (R-UI-004). */
  protected readonly silent = computed(() => this.error().signedOut && this.sessionEnd.ended());
  /** Another notice of the group stands first: this one shows nothing. */
  protected readonly follower = computed(() => {
    const g = this.group();
    return g.length > 1 && g[0]?.id !== this.id;
  });
  /** The failures this notice reports: the group's, or its own. */
  private readonly errors = computed(() => {
    const g = this.group();
    return g.length > 1 ? g.map((m) => m.error()) : [this.error()];
  });

  /** The group's failures as such: another notice that joins or leaves the page elsewhere changes nothing here. */
  private readonly failures = computed(() => this.errors(), { equal: (a, b) => a.length === b.length && a.every((e, i) => e === b[i]) });

  protected readonly sentence = computed(() => this.text() ?? failureSentence(this.error()));
  protected readonly status = computed(() => statusText(this.error()));
  protected readonly calls = computed(() => callsOf(this.errors()).map(callText));
  protected readonly requestIds = computed(() => requestIdsOf(this.errors()));
  protected readonly at = computed(() => this.errors().reduce((a, e) => (e.answer.at > a ? e.answer.at : a), this.error().answer.at));
  protected readonly time = computed(() => timeText(this.at(), this.locale));
  protected readonly serverText = computed(() => serverMessage(this.error()));
  protected readonly inRowText = computed(() => timesText(this.error().answer.inRow));
  protected readonly retryAfterText = computed(() => {
    const s = this.error().retryAfterSeconds;
    return s === null ? null : secondsText(s);
  });
  protected readonly details = computed(() => hasTechnicalDetails(this.error(), this.told()));
  protected readonly fields = computed(() => this.error().problem?.errors ?? []);
  /** The rule each field problem names, as the server's logs give it. */
  protected readonly rule = fieldRule;
  protected readonly members = computed(() => otherMembers(this.error(), this.told()));
  protected readonly headerText = computed(() => this.error().answer.headers.map(([n, v]) => `${n}: ${v}`).join('\n'));
  protected readonly cut = computed(() => {
    const a = this.error().answer;
    return a.body !== null && a.bodyLength !== null ? cutNote(a.body.length, a.bodyLength, this.locale) : null;
  });

  /** The failures of the group whose views may be read again: every read, a write only after no answer or a gateway's (`offeredAgain`). */
  private readonly retried = computed(() => this.errors().filter(offeredAgain));
  protected readonly retryable = computed(() => {
    if (refusedAsAsked(this.error())) return false;
    const g = this.group();
    return (this.bound() && offeredAgain(this.error())) || g.some((m) => m.id !== this.id && m.retry !== null);
  });
  /** The notice reads its view again by itself: a failed read that may pass, with a view to read (Q-UI-1184). */
  private readonly automatic = computed(() => this.retryable() && this.error().isRead && passes(this.error()));
  protected readonly retryNote = computed(() => {
    if (this.trying()) return $localize`:@@error.trying:Trying again.`;
    if (!this.automatic()) return null;
    return $localize`:@@error.tries-again:This page tries again by itself in ${secondsText(Math.round(retryWaitMs(this.error()) / 1000))}:wait:.`;
  });

  constructor() {
    afterNextRender(() =>
      this.groups.join({ id: this.id, host: this.host, error: this.error, retry: this.bound() ? () => this.retry.emit() : null }),
    );
    inject(DestroyRef).onDestroy(() => this.groups.leave(this.id));
    // A new failure of the group ends the attempt that led to it; so does a view of the group that answered and left it.
    effect(() => {
      this.failures();
      untracked(() => this.trying.set(false));
    });
    // The read again by itself, while the window is seen; at once when it is seen again after it was hidden (R-UI-213).
    effect((onCleanup) => {
      const error = this.error();
      if (!this.automatic() || this.follower()) return;
      if (!this.visibility.visible()) {
        untracked(() => (this.away = true));
        return;
      }
      const wait = untracked(() => (this.away ? 0 : retryWaitMs(error)));
      this.away = false;
      const timer = setTimeout(() => this.retryAll(true), wait);
      onCleanup(() => clearTimeout(timer));
    });
  }

  private away = false;

  ngOnInit(): void {
    this.bound.set(this.retry.observed);
  }

  /** Reads every view of the group again: by the person's Retry, or by itself (`auto`), which repeats reads only. */
  protected retryAll(auto = false): void {
    this.trying.set(true);
    const group = this.group();
    if (group.length === 0) {
      if (this.bound()) this.retry.emit();
      return;
    }
    const due = new Set(this.retried());
    for (const m of group) {
      if (!m.retry || !due.has(m.error()) || (auto && !m.error().isRead)) continue;
      m.retry();
    }
  }

  protected async copyReport(): Promise<void> {
    const facts = failureReport(this.errors(), this.locale, this.retryNote(), this.text(), this.told());
    const told = this.report();
    const report = told ? `${facts}\n\n${told}` : facts;
    try {
      await navigator.clipboard.writeText(report);
      this.notifier.status($localize`:@@copy.done:Copied to the clipboard.`);
    } catch {
      this.notifier.alert($localize`:@@copy.failed:The clipboard is not available. Select the text and copy it.`);
    }
  }
}
