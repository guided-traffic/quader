import { Component, LOCALE_ID, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CliLogin, CliLoginApi, CliLoginApproval } from '../../api/cli-login-api';
import { ApiError } from '../../api/problem';
import { TokenWarning, TokensApi } from '../../api/tokens-api';
import { BrowserNavigation } from '../../core/browser-navigation';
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
import { AgentMark } from '../../shared/agent-fill';
import { agentFill, flag, guarded } from '../../shared/agent-fill-map';

/**
 * How often the page reads its login again while it is open and undecided or waiting for its client (R-UI-004: every 2 seconds, so a
 * poll the address binding refused appears within the 4 seconds of R-UI-004's acceptance criterion).
 */
export const CLI_LOGIN_REFRESH_MS = 2_000;

/** The shorter lifetimes the page offers below the one the login offers, in seconds (Q-UI-1793). */
const SHORTER_LIFETIMES: readonly number[] = [7 * 86_400, 86_400, 3_600];

/** The sentence of a warning of the scope a tool asks for (Q-AUTHZ-459): the approver cannot narrow it, only deny. */
export function cliLoginScopeWarningText(w: TokenWarning): string {
  switch (w.code) {
    case 'package_patterns_hide_index':
      return $localize`:@@cli-login.package-patterns-hide-index:The access the tool asks for reads a Debian, RPM or Alpine repository by package: APT, dnf and apk would get no index of it through this token and install nothing from it.`;
    default:
      return w.detail;
  }
}

/** What a decided login's line says of its client, per kind: approved (the client collects), consumed (it has its token), denied. */
const CLI_LOGIN_STATE_TEXTS: Record<CliLogin['kind'], { approved: () => string; consumed: () => string; denied: () => string }> = {
  npm: {
    approved: () => $localize`:@@cli-login.approved.npm:npm collects its token with its next request.`,
    consumed: () => $localize`:@@cli-login.consumed.npm:npm has its token. You can close this tab.`,
    denied: () => $localize`:@@cli-login.denied.npm:npm gets no token.`,
  },
  device: {
    approved: () => $localize`:@@cli-login.approved.device:The tool collects its token with its next request.`,
    consumed: () => $localize`:@@cli-login.consumed.device:The tool has its token. You can close this tab.`,
    denied: () => $localize`:@@cli-login.denied.device:The tool gets no token.`,
  },
  terraform: {
    approved: () => $localize`:@@cli-login.approved.terraform:Your browser hands the code to the waiting terraform login or tofu login, which collects its token.`,
    consumed: () => $localize`:@@cli-login.consumed.terraform:terraform login or tofu login has its token. You can close this tab.`,
    denied: () => $localize`:@@cli-login.denied.terraform:No token: stop the waiting terraform login or tofu login with Ctrl+C.`,
  },
};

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
 * Whether an approval's redirect is the loopback address of a Terraform login (Q-AUTH-690): http on localhost, 127.0.0.1 or [::1] with
 * the path /login. The page opens nothing else, whatever the answer names.
 */
export function loopbackRedirect(url: string | undefined): url is string {
  if (!url) return false;
  try {
    const u = new URL(url);
    return u.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(u.hostname) && u.pathname === '/login';
  } catch {
    return false;
  }
}

/**
 * The address family of an address as the API writes it: IPv4 where it holds a dotted quad (an IPv4-mapped IPv6 address is IPv4, as
 * the server counts it), IPv6 where it holds a colon, else empty.
 */
export function addressFamily(address: string | null | undefined): string {
  if (!address) return '';
  if (address.includes('.')) return 'IPv4';
  return address.includes(':') ? 'IPv6' : '';
}

/**
 * The approval page of a command-line login (R-UI-004, R-AUTH-034, R-AUTH-036): `/cli-login/{publicId}`, npm's `loginUrl`, where the
 * device page leads after its code (Q-UI-1790), and where Terraform's authorization request sends the browser (Q-UI-2132). It says what asks (npm and its registry, or the tool and its code), from where and when,
 * and what the token will be able to do; the warning to approve only a login just started, the prominent one when the browser's address
 * differs from the start's, and the polls the address binding refused with R-AUTH-034's sentence. **Approve** (with the lifetime in its
 * field, "only this registry" for npm, the self-rotation a device asked for, Q-UI-1793) and **Deny** are final. An npm login at an address
 * that names no npm repository the viewer can see is told so and only cancelled (Q-AUTH-8180). A Terraform login names
 * the host it logs in to and what its token reads; its approval opens the loopback address the answer names, where terraform login or
 * tofu login takes the code. The page reads the login
 * again every 2 seconds while it is undecided or waits for its client (R-UI-213); a login that is gone (expired, never started, decided
 * and collected) is the server's 404 with every fact (R-UI-216). The local administrator holds no tokens: it sees the login and the
 * reason, no decision (Q-UI-1794). A decision that needs a recent sign-in opens the session's dialog (R-UI-004) and shows its answer.
 */
@Component({
  selector: 'quader-cli-login',
  imports: [AgentMark, Busy, Checkbox, ErrorNotice, Loading, PageHeader, RouterLink, SelectField, TimePipe],
  templateUrl: './cli-login.html',
  styleUrl: './cli-login.scss',
})
export class CliLoginPage {
  /** The route's `publicId`: the last segment of npm's `loginUrl`, or the one the device page's verification issued. */
  readonly publicId = input.required<string>();

  private readonly api = inject(CliLoginApi);
  private readonly session = inject(SessionStore);
  private readonly locale = inject(LOCALE_ID);
  private readonly navigation = inject(BrowserNavigation);
  private readonly tokens = inject(TokensApi);

  protected readonly login = signal<CliLogin | null>(null);
  /** The failure of the first read, or the 404 that says the login is gone. */
  protected readonly error = signal<ApiError | null>(null);
  /** The failure of a decision, under its buttons. */
  protected readonly decisionError = signal<ApiError | null>(null);
  protected readonly deciding = signal<'approve' | 'deny' | null>(null);

  /** What a create with the scope a device asked for would warn of, asked once per scope while the login waits (Q-AUTHZ-459). */
  protected readonly scopeWarnings = signal<readonly TokenWarning[]>([]);
  protected readonly checkingScope = signal(false);
  protected readonly scopeWarningText = cliLoginScopeWarningText;
  /** The scope the warnings were asked for, so that the page's reading again every 2 seconds asks nothing again. */
  private checkedScope = '';

  protected readonly lifetime = signal('');
  protected readonly onlyRegistry = signal(false);
  protected readonly selfRotatable = signal(true);

  protected readonly phase = computed<CliLoginPhase>(() => {
    const e = this.error();
    if (e) return e.status === 404 ? 'gone' : 'failed';
    return this.login()?.status ?? 'loading';
  });
  protected readonly npm = computed(() => this.login()?.kind === 'npm');
  protected readonly terraform = computed(() => this.login()?.kind === 'terraform');
  /** The local administrator, who holds no tokens and so approves and denies nothing (Q-AUTH-644). */
  protected readonly breakGlass = computed(() => this.session.whoami()?.principal.kind === 'break_glass');
  /** npm asks at an address that names no npm repository the viewer can see: nothing to approve, only to cancel (Q-AUTH-8180). */
  protected readonly noRegistry = computed(() => {
    const l = this.login();
    return this.phase() === 'pending' && l?.registryFound === false && !this.breakGlass();
  });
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
  /** The address family of the login's start and of the browser, for the note of a pair of families (Q-UI-2188). */
  protected readonly startedFamily = computed(() => addressFamily(this.login()?.requestedAddress));
  protected readonly viewerFamily = computed(() => addressFamily(this.login()?.viewerAddress));
  /** What the token may do, in words: the approver's repository permissions, the registry alone, or what a device asked for. */
  protected readonly accessText = computed(() => {
    const t = this.login()?.token;
    if (!t) return '';
    if (this.terraform()) return $localize`:@@cli-login.access.terraform:Read every Terraform repository you can read`;
    return t.scope ? scopeSummary(t.scope) : $localize`:@@cli-login.access.all:All your repository permissions, without administration`;
  });

  /** The calm line of a decided login (R-UI-004): what was decided, by whom when it was not the viewer, and what the client does now. */
  protected readonly stateText = computed(() => {
    const l = this.login();
    if (!l || l.status === 'pending') return null;
    const by = this.decidedByOther();
    const said = CLI_LOGIN_STATE_TEXTS[l.kind];
    switch (l.status) {
      case 'approved':
        return [by ? $localize`:@@cli-login.approved.by:Approved by ${by}:name:.` : $localize`:@@cli-login.approved:Approved.`, said.approved()].join(' ');
      case 'consumed':
        return [by ? $localize`:@@cli-login.approved.by:Approved by ${by}:name:.` : '', said.consumed()].join(' ').trim();
      case 'denied':
        return [by ? $localize`:@@cli-login.denied.by:Denied by ${by}:name:.` : $localize`:@@cli-login.denied:Denied.`, said.denied()].join(' ');
    }
  });

  /**
   * The assistant's fill of the approval (R-AGENT-011): the lifetime among the offered ones and the self-rotation a tool asked for;
   * the person approves or denies (R-AGENT-004).
   */
  protected readonly marks = agentFill(
    'approveCliLogin',
    {
      ttlSeconds: guarded(
        {
          read: () => Number(this.lifetime()),
          write: (v) => {
            const offered = this.lifetimes().map((o) => Number(o.value));
            if (typeof v !== 'number' || !offered.includes(v)) return `one of the offered lifetimes in seconds: ${offered.join(', ')}`;
            this.lifetime.set(String(v));
            return null;
          },
        },
        () => this.undecidable(),
      ),
      selfRotatable: guarded(flag(this.selfRotatable), () =>
        this.undecidable() ?? (this.login()?.token.selfRotatable ? null : 'no value: the tool did not ask to renew its token itself'),
      ),
    },
    {
      values: () => {
        const l = this.login();
        return l ? approvalOf(l, { lifetime: Number(this.lifetime()), onlyRegistry: this.onlyRegistry(), selfRotatable: this.selfRotatable() }) : {};
      },
      missing: (member) =>
        member === 'scope'
          ? 'The access is chosen on the page, all the user\'s repository permissions or, for npm, only this registry: tell the user which to pick.'
          : `The approval has no field for ${member}.`,
    },
  );

  /** Why the page takes no approval now, as a fill's refusal reads it; null while the login waits for the viewer's decision. */
  private undecidable(): string | null {
    if (this.breakGlass()) return 'no value from the local administrator, who holds no tokens and so approves no command-line login';
    if (this.noRegistry()) return 'no value: the address npm logs in to names no npm repository the user can see, so the login is only cancelled';
    return this.login()?.status === 'pending' ? null : 'no value while no login waits for a decision on this page';
  }

  constructor() {
    // A new login (another public ID, or the first) starts from its own offer.
    effect(() => {
      const id = this.publicId();
      untracked(() => void this.load(id));
    });
    // The scope a device asked for, checked as the token form checks one; only a scope with package patterns can be warned of.
    effect(() => {
      const l = this.login();
      const scope = l?.status === 'pending' && l.kind !== 'terraform' ? l.token.scope : null;
      const narrowed = scope?.repositories?.some((g) => (g.packages?.include?.length ?? 0) + (g.packages?.exclude?.length ?? 0) > 0);
      const key = narrowed ? JSON.stringify(scope) : '';
      untracked(() => {
        if (key === this.checkedScope) return;
        this.checkedScope = key;
        this.scopeWarnings.set([]);
        if (scope && key) void this.checkScope(scope, key);
      });
    });
    live({
      reload: () => this.readAgain(),
      every: () => (this.phase() === 'pending' || this.phase() === 'approved' ? CLI_LOGIN_REFRESH_MS : null),
    });
  }

  private async checkScope(scope: NonNullable<CliLogin['token']['scope']>, key: string): Promise<void> {
    this.checkingScope.set(true);
    try {
      const { warnings } = await this.tokens.validateScope(scope);
      if (key === this.checkedScope) this.scopeWarnings.set(warnings);
    } catch {
      // Without the answer the page shows no warning; the approval still decides as before.
    } finally {
      if (key === this.checkedScope) this.checkingScope.set(false);
    }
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
    let redirect: string | undefined;
    await this.decide('approve', async () => {
      redirect = (await this.api.approve(l.publicId, body)).redirectUrl;
    });
    // A Terraform login's client waits on its loopback for the code (Q-UI-2132).
    if (loopbackRedirect(redirect)) this.navigation.assign(redirect);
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
