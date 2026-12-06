import { Component, LOCALE_ID, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CliLogin, CliLoginApi, CliLoginApproval } from '../../api/cli-login-api';
import { ApiError } from '../../api/problem';
import { live } from '../../core/live-refresh';
import { SessionStore } from '../../core/session-store';
import { formatDuration } from '../../shared/access/duration';
import { SelectField, SelectOption } from '../../shared/access/fields';
import { scopeSummary } from '../../shared/access/token-table';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { Busy } from '../../shared/ui/busy';
import { Checkbox } from '../../shared/ui/checkbox';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';

/**
 * How often the page reads its login again while it is open and undecided or waiting for its client (R-UI-004: every 2 seconds, so a
 * poll the address binding refused appears within the 4 seconds of R-UI-004's acceptance criterion).
 */
export const CLI_LOGIN_REFRESH_MS = 2_000;

/** The shorter lifetimes the page offers below the one the login offers, in seconds (Q-UI-1793). */
const SHORTER_LIFETIMES: readonly number[] = [7 * 86_400, 86_400, 3_600];

/** What the page shows: its first read, a read that failed, a login that is gone (404), or the login's own state. */
export type CliLoginPhase = 'loading' | 'failed' | 'gone' | CliLogin['status'];

/** The lifetimes an approver may choose: the offered one first, then each shorter preset (Q-UI-1793). */
export function lifetimeOptions(offered: number, locale: string): SelectOption[] {
  return [offered, ...SHORTER_LIFETIMES.filter((s) => s < offered)].map((s) => ({ value: String(s), label: formatDuration(s, locale) }));
}

/**
 * The body of an approval (R-AUTH-034 step 2, R-AUTH-036): only what the approver narrowed, so that a plain **Approve** sends `{}` and
 * the login's own offer stands.
 */
export function approvalOf(login: CliLogin, choice: { lifetime: number; onlyRegistry: boolean; selfRotatable: boolean }): CliLoginApproval {
  const out: { -readonly [K in keyof CliLoginApproval]: CliLoginApproval[K] } = {};
  if (choice.lifetime !== login.token.ttlSeconds) out.ttlSeconds = choice.lifetime;
  if (choice.onlyRegistry && login.token.registryScope) out.scope = login.token.registryScope;
  if (login.token.selfRotatable && !choice.selfRotatable) out.selfRotatable = false;
  return out;
}

/**
 * The approval page of a command-line login (R-UI-004, R-AUTH-034, R-AUTH-036): `/cli-login/{publicId}`, npm's `loginUrl`, and where the
 * device page leads after its code (Q-UI-1790). It says what asks (npm and its registry, or the tool and its code), from where and when,
 * and what the token will be able to do; the warning to approve only a login just started, the prominent one when the browser's address
 * differs from the start's, and the polls the address binding refused with R-AUTH-034's sentence. **Approve** (with the lifetime in its
 * field, "only this registry" for npm, the self-rotation a device asked for, Q-UI-1793) and **Deny** are final. The page reads the login
 * again every 2 seconds while it is undecided or waits for its client (R-UI-213); a login that is gone (expired, never started, decided
 * and collected) is the server's 404 with every fact (R-UI-216). The local administrator holds no tokens: it sees the login and the
 * reason, no decision (Q-UI-1794). A decision that needs a recent sign-in opens the session's dialog (R-UI-004) and shows its answer.
 */
@Component({
  selector: 'quader-cli-login',
  imports: [Busy, Checkbox, ErrorNotice, Loading, PageHeader, RouterLink, SelectField, TimePipe],
  templateUrl: './cli-login.html',
  styleUrl: './cli-login.scss',
})
export class CliLoginPage {
  /** The route's `publicId`: the last segment of npm's `loginUrl`, or the one the device page's verification issued. */
  readonly publicId = input.required<string>();

  private readonly api = inject(CliLoginApi);
  private readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);

  protected readonly login = signal<CliLogin | null>(null);
  /** The failure of the first read, or the 404 that says the login is gone. */
  protected readonly error = signal<ApiError | null>(null);
  /** The failure of a decision, under its buttons. */
  protected readonly decisionError = signal<ApiError | null>(null);
  protected readonly deciding = signal<'approve' | 'deny' | null>(null);

  protected readonly lifetime = signal('');
  protected readonly onlyRegistry = signal(false);
  protected readonly selfRotatable = signal(true);

  protected readonly phase = computed<CliLoginPhase>(() => {
    const e = this.error();
    if (e) return e.status === 404 ? 'gone' : 'failed';
    return this.login()?.status ?? 'loading';
  });
  protected readonly npm = computed(() => this.login()?.kind === 'npm');
  /** The local administrator, who holds no tokens and so approves and denies nothing (Q-AUTH-644). */
  protected readonly breakGlass = computed(() => this.session.whoami()?.principal.kind === 'break_glass');
  /** Whoever decided, when it was not the viewer: "Approved by bob". */
  protected readonly decidedByOther = computed(() => {
    const by = this.login()?.decidedBy;
    return by && by !== this.session.whoami()?.principal.name ? by : null;
  });
  protected readonly lifetimes = computed(() => {
    const l = this.login();
    return l ? lifetimeOptions(l.token.ttlSeconds, this.locale) : [];
  });
  protected readonly lifetimeText = computed(() => {
    const l = this.login();
    return l ? formatDuration(l.token.ttlSeconds, this.locale) : '';
  });
  /** What the token may do, in words: the approver's repository permissions, the registry alone, or what a device asked for. */
  protected readonly accessText = computed(() => {
    const t = this.login()?.token;
    if (!t) return '';
    return t.scope ? scopeSummary(t.scope) : $localize`:@@cli-login.access.all:All your repository permissions, without administration`;
  });

  /** The calm line of a decided login (R-UI-004): what was decided, by whom when it was not the viewer, and what the client does now. */
  protected readonly stateText = computed(() => {
    const l = this.login();
    if (!l || l.status === 'pending') return null;
    const by = this.decidedByOther();
    const npm = l.kind === 'npm';
    switch (l.status) {
      case 'approved':
        return [
          by ? $localize`:@@cli-login.approved.by:Approved by ${by}:name:.` : $localize`:@@cli-login.approved:Approved.`,
          npm
            ? $localize`:@@cli-login.approved.npm:npm collects its token with its next request.`
            : $localize`:@@cli-login.approved.device:The tool collects its token with its next request.`,
        ].join(' ');
      case 'consumed':
        return [
          by ? $localize`:@@cli-login.approved.by:Approved by ${by}:name:.` : '',
          npm
            ? $localize`:@@cli-login.consumed.npm:npm has its token. You can close this tab.`
            : $localize`:@@cli-login.consumed.device:The tool has its token. You can close this tab.`,
        ].join(' ').trim();
      case 'denied':
        return [
          by ? $localize`:@@cli-login.denied.by:Denied by ${by}:name:.` : $localize`:@@cli-login.denied:Denied.`,
          npm ? $localize`:@@cli-login.denied.npm:npm gets no token.` : $localize`:@@cli-login.denied.device:The tool gets no token.`,
        ].join(' ');
    }
  });

  constructor() {
    // A new login (another public ID, or the first) starts from its own offer.
    effect(() => {
      const id = this.publicId();
      untracked(() => void this.load(id));
    });
    live({
      reload: () => this.readAgain(),
      every: () => (this.phase() === 'pending' || this.phase() === 'approved' ? CLI_LOGIN_REFRESH_MS : null),
    });
  }

  protected async load(id = this.publicId()): Promise<void> {
    this.login.set(null);
    this.error.set(null);
    this.decisionError.set(null);
    try {
      const l = await this.api.record(id);
      this.lifetime.set(String(l.token.ttlSeconds));
      this.selfRotatable.set(l.token.selfRotatable);
      this.onlyRegistry.set(false);
      this.login.set(l);
    } catch (e) {
      this.error.set(asApiError(e));
    }
  }

  /** The live read: the record in place; a 404 says the login is gone (it expired while seen), every other failure waits longer. */
  private async readAgain(): Promise<void> {
    try {
      this.login.set(await this.api.record(this.publicId()));
    } catch (e) {
      const err = asApiError(e);
      if (err.status !== 404) throw err;
      this.error.set(err);
    }
  }

  protected async approve(): Promise<void> {
    const l = this.login();
    if (!l) return;
    const body = approvalOf(l, { lifetime: Number(this.lifetime()), onlyRegistry: this.onlyRegistry(), selfRotatable: this.selfRotatable() });
    await this.decide('approve', () => this.api.approve(l.publicId, body));
  }

  protected async deny(): Promise<void> {
    const l = this.login();
    if (l) await this.decide('deny', () => this.api.deny(l.publicId));
  }

  /** Sends a decision; whatever it answers, the record is read again, so a login decided elsewhere (409) shows its state. */
  private async decide(which: 'approve' | 'deny', send: () => Promise<void>): Promise<void> {
    this.deciding.set(which);
    this.decisionError.set(null);
    try {
      await send();
    } catch (e) {
      this.decisionError.set(asApiError(e));
    }
    try {
      await this.readAgain();
    } catch {
      // The next live read tries again.
    } finally {
      this.deciding.set(null);
    }
  }
}
