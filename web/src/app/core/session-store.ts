import { Injectable, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { ApiError } from '../api/problem';
import { Membership, ProjectRole } from '../api/projects-api';
import {
  AuthzMe,
  PermissionCheck,
  SessionApi,
  Whoami,
} from '../api/session-api';
import { AuthzEpoch } from './authz-epoch';
import { asFailure } from './http/failure';
import { BrowserNavigation } from './browser-navigation';
import { SessionEnd } from './session-end';
import { BrowserStorage } from './storage';
import { agentHistoryKey, isAgentHistoryKey } from './agent-history-key';

/**
 * `ended`: `whoami` answered `session_expired` at load. The browser still sends the cookie of a session that has ended, and the
 * answer left it, so it cannot undo a sign-in in another tab (Q-AUTH-410); the guard sends the caller to the sign-in screen, which
 * says so (R-UI-004, Q-UI-710).
 */
export type SessionState = 'unknown' | 'loading' | 'authenticated' | 'anonymous' | 'ended' | 'failed';

/** Check answers are cached for 60 seconds (R-UI-005). */
export const CHECK_TTL_MS = 60_000;

const CHANNEL = 'quader-session';

/**
 * The session of this tab (R-UI-046): `whoami`, `authz/me`, the check cache and the authorization
 * epoch. Reset on 401 and on sign-out; a 403 drops the cached decisions only, and the epoch
 * survives so that the reload it causes still carries it.
 */
@Injectable({ providedIn: 'root' })
export class SessionStore {
  private readonly api = inject(SessionApi);
  private readonly epoch = inject(AuthzEpoch);
  private readonly router = inject(Router);
  private readonly navigation = inject(BrowserNavigation);
  private readonly storage = inject(BrowserStorage);

  private readonly _state = signal<SessionState>('unknown');
  private readonly _whoami = signal<Whoami | null>(null);
  private readonly _me = signal<AuthzMe | null>(null);
  /** Shared with the views' refresh and the error notice, which the Bastion's views use without a session. */
  private readonly _ended = inject(SessionEnd).ended;
  private readonly _reauthRequired = signal(false);
  private readonly _loadError = signal<ApiError | null>(null);
  private readonly _signingOut = signal(false);
  /** The sign-out was sent and its answer is open: the top bar says so with the spinner (R-UI-217). */
  readonly signingOut = this._signingOut.asReadonly();

  private loading: Promise<void> | null = null;
  /** The person chose to go on without a session: the next load asks `whoami` to forget a refused cookie (Q-AUTH-410). */
  private forgetEnded = false;
  private checkCache = new Map<string, { allowed: boolean; at: number }>();
  private readonly channel: BroadcastChannel | null;

  readonly state = this._state.asReadonly();
  readonly whoami = this._whoami.asReadonly();
  readonly me = this._me.asReadonly();
  /**
   * The server ended the session while the app was open: the "session has ended" dialog, and behind it and after "Not now" the calm
   * line in place of the screen, until the session is loaded again (R-UI-004).
   */
  readonly ended = this._ended.asReadonly();
  /** A request needed recent authentication (401 `reauthentication_required`). */
  readonly reauthRequired = this._reauthRequired.asReadonly();
  /** Why `state` is `failed`. */
  readonly loadError = this._loadError.asReadonly();

  readonly authenticated = computed(() => this._state() === 'authenticated');
  readonly capabilities = computed(() => this._me()?.capabilities ?? []);
  /** Any capability at all: the caller is no plain user of a project (R-UI-067). Whether the admin area is shown is `Navigation.hasAdminArea`. */
  readonly isAdministrator = computed(() => this.capabilities().length > 0);
  /** The projects the caller is a member of through this credential, with the role in force (`authz/me` `projects`, Q-AUTHZ-207). */
  readonly projects = computed<readonly Membership[]>(() => this._me()?.projects ?? []);
  /**
   * An instance administrator: the holder of the system role `admin`, directly or through a group (Q-UI-412). Only it is offered
   * the search's admin suggestions (R-UI-099); the other system roles reach their screens through the Admin button.
   */
  readonly isInstanceAdmin = computed(() => (this._me()?.roles ?? []).includes('admin'));
  /**
   * A signed-in user who is external (`authz/me` `internal: false`, R-AUTH-044): it issues no technical token and writes no CI mapping,
   * whatever its role (Q-AUTHZ-428), so the screens leave those actions out and say why (Q-AUTHZ-429).
   */
  readonly isExternal = computed(() => this._me()?.internal === false);

  constructor() {
    this.channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel(CHANNEL);
    this.channel?.addEventListener('message', (event: MessageEvent<unknown>) => {
      if (event.data === 'signed-out') {
        this.forgetConversation();
        this.reset();
        void this.router.navigateByUrl('/logged-out');
      }
    });
  }

  has(capability: string): boolean {
    return this.capabilities().includes(capability);
  }

  /** The caller's role in a project it is a member of, or null for any other project. */
  projectRole(key: string | null | undefined): ProjectRole | null {
    return key ? (this.projects().find((p) => p.key === key)?.role ?? null) : null;
  }

  /** Whether the caller holds the Owner role in `key` (the administration of the project, R-AUTHZ-026). */
  isOwnerOf(key: string | null | undefined): boolean {
    return this.projectRole(key) === 'owner';
  }

  /**
   * Whether the caller writes the CI mappings of `project` within its own rights (R-CI-019, Q-CI-97): a Maintainer of the project that
   * is not its Owner and holds no `ci:write`. The server bounds each of its saves by what it holds itself (`403 outside_own_rights`).
   */
  writesCiWithinOwnRights(key: string | null | undefined): boolean {
    return !this.has('ci:write') && this.projectRole(key) === 'maintainer';
  }

  /**
   * Whether the caller may change the policies of `project` (`null`: the global ones): the capability, or the
   * Owner role of the project (R-AUTHZ-026).
   */
  canWritePolicies(project: string | null | undefined): boolean {
    return this.has('policies:write') || this.isOwnerOf(project);
  }

  /**
   * Whether the caller manages the policy `name` of `project` as a delegated manager (`authz/me` `delegatedPolicies`, R-AUTHZ-025):
   * an entry of its user or of one of its groups lists `manage`. Without `name`: any policy of the project. A full writer
   * (`canWritePolicies`) is never a delegate; the screens ask that first.
   */
  managesPolicy(project: string | null | undefined, name?: string): boolean {
    if (!project) return false;
    return (this._me()?.delegatedPolicies ?? []).some((p) => p.project === project && (name === undefined || p.name === name));
  }

  /**
   * The delegations of CI mappings whose delegate the caller is, through its user or one of its groups (`authz/me` `ciDelegations`,
   * R-CI-023): each its issuer and its ID. The home side bar's **CI mappings** leads to them.
   */
  readonly ciDelegations = computed<readonly { readonly issuer: string; readonly id: string }[]>(() => this._me()?.ciDelegations ?? []);

  /** The principals the caller acts as (`authz/me` `principals`): its user and its groups, as references. */
  readonly principals = computed<readonly string[]>(() => this._me()?.principals ?? []);

  /** The same for the repositories of `project`: `repositories:write-config`, or the Owner role. */
  canWriteRepositories(project: string | null | undefined): boolean {
    return this.has('repositories:write-config') || this.isOwnerOf(project);
  }

  /** Whether the caller holds the system role (`authz/me` `roles`), for what the server checks as a role. */
  hasRole(role: AuthzMe['roles'][number]): boolean {
    return (this._me()?.roles ?? []).includes(role);
  }

  /**
   * Loads `whoami` and `authz/me` once; concurrent calls share the request. A state other than `authenticated` and `anonymous`
   * loads again: after `ended` the next load is a visitor's once the person has chosen to go on without a session.
   */
  load(): Promise<void> {
    if (this._state() === 'authenticated' || this._state() === 'anonymous') {
      return Promise.resolve();
    }
    this.loading ??= this.doLoad().finally(() => {
      this.loading = null;
    });
    return this.loading;
  }

  /**
   * The person chose to go on without a session ("Continue without signing in" of the sign-in screen, R-UI-004): the next load asks
   * `whoami` to take away the cookie of an ended session, and is a visitor's. A live session's cookie stays, so a sign-in completed in
   * another tab meanwhile is this tab's too (Q-AUTH-410). A tab that holds a session or none already has nothing to forget.
   */
  goOnWithoutSession(): void {
    if (this._state() === 'authenticated' || this._state() === 'anonymous') return;
    this.forgetEnded = true;
  }

  /** Loads again after a failure or a change of the principal. */
  reload(): Promise<void> {
    this._state.set('unknown');
    return this.load();
  }

  /**
   * Reads `whoami` again for the session's expiry, which every request moves (R-UI-002's warning, `SessionExpiry`). A 401 ends the
   * session as during use: `whoami` is a probe the interceptor leaves alone. Another principal behind the cookie (a sign-in in another
   * tab) loads the session anew; any other failure is thrown.
   */
  async refreshWhoami(): Promise<void> {
    if (this._state() !== 'authenticated') return;
    let answer: Whoami;
    try {
      answer = await this.api.whoami();
    } catch (e) {
      if (e instanceof ApiError && e.signedOut) {
        this.markEnded();
        return;
      }
      throw e;
    }
    if (this._state() !== 'authenticated') return;
    if (answer.principal.id !== this._whoami()?.principal.id) {
      await this.reload();
      return;
    }
    this._whoami.set(answer);
  }

  /** Re-reads `authz/me` after an own permission change (R-UI-046); clears the check cache. */
  async refreshCapabilities(): Promise<void> {
    this.checkCache.clear();
    this._me.set(await this.api.authzMe());
  }

  /**
   * Batched permission checks for one screen (R-UI-005): at most 100 per call, answers cached for
   * 60 seconds. Resolves with one boolean per input, in order.
   */
  async check(checks: readonly PermissionCheck[]): Promise<boolean[]> {
    // A visitor without a session may act nowhere, and the check needs a session (401): its page offers no act and asks nothing
    // (R-UI-224).
    if (this._state() === 'anonymous') return checks.map(() => false);
    const now = Date.now();
    const key = (c: PermissionCheck): string => JSON.stringify([c.repository, c.action, c.package, c.path]);
    const missing = checks.filter((c) => {
      const hit = this.checkCache.get(key(c));
      return !hit || now - hit.at > CHECK_TTL_MS;
    });
    const unique = [...new Map(missing.map((c) => [key(c), c])).values()];
    for (let i = 0; i < unique.length; i += 100) {
      const chunk = unique.slice(i, i + 100);
      const answer = await this.api.check(chunk);
      chunk.forEach((c, n) =>
        this.checkCache.set(key(c), { allowed: answer.results[n]?.allowed ?? false, at: now }),
      );
    }
    return checks.map((c) => this.checkCache.get(key(c))?.allowed ?? false);
  }

  /** Called on any 403: the cached decisions may be wrong; the epoch stays. */
  dropCheckCache(): void {
    this.checkCache.clear();
  }

  /**
   * The server ended the session during use (401): show the dialog, forget the principal. The dialog has told the caller, so
   * the next load forgets the ended session's cookie and counts as a visitor's (Q-UI-713).
   */
  markEnded(): void {
    if (this._state() !== 'authenticated') return;
    this.forgetConversation();
    this.reset();
    this._ended.set(true);
  }

  markReauthRequired(): void {
    this._reauthRequired.set(true);
  }

  clearReauthRequired(): void {
    this._reauthRequired.set(false);
  }

  /** Forgets everything the tab holds about the principal, the epoch included. */
  reset(): void {
    this._state.set('unknown');
    this._whoami.set(null);
    this._me.set(null);
    this._loadError.set(null);
    this._reauthRequired.set(false);
    this._ended.set(false);
    this.checkCache.clear();
    this.epoch.clear();
  }

  /**
   * `POST /auth/logout` with the CSRF header, then the provider's `redirectTo` or `/logged-out`.
   * Other tabs of this browser follow through the BroadcastChannel (R-UI-004).
   */
  async signOut(): Promise<void> {
    this._signingOut.set(true);
    let answer: Awaited<ReturnType<typeof this.api.logout>>;
    try {
      answer = await this.api.logout();
    } finally {
      this._signingOut.set(false);
    }
    this.forgetConversation();
    this.reset();
    this.channel?.postMessage('signed-out');
    if (answer.redirectTo) {
      this.navigation.assign(answer.redirectTo);
    } else {
      await this.router.navigateByUrl('/logged-out');
    }
  }

  /**
   * The signed-in user's conversation with the assistant leaves the browser when the session ends: at sign-out and when the server
   * ended it during use (R-AGENT-008).
   */
  private forgetConversation(): void {
    const id = this._whoami()?.principal?.id;
    if (id) this.storage.remove('local', agentHistoryKey(id));
  }

  /**
   * Removes every conversation with the assistant but the one of `keep`. The session's cookie is the browser's, so at a load whose
   * `whoami` names no session (an ended one, `session_expired`, or none) no principal of this browser is signed in, and a load that
   * names one finds any other principal's conversation left by a session that ended without a sign-out, the tab closed before it
   * could tell (R-AGENT-008).
   */
  private forgetConversations(keep: string | null): void {
    for (const [key] of this.storage.entries('local')) {
      if (isAgentHistoryKey(key) && (keep === null || key !== agentHistoryKey(keep))) this.storage.remove('local', key);
    }
  }

  private async doLoad(): Promise<void> {
    // A failure of the read before stays until this one answers, so the shell's notice stays in place while it reads again
    // (R-UI-216).
    this._state.set('loading');
    // The caller knows the session has ended: the person chose to go on without one, or the dialog of an end during use told them
    // (Q-UI-713). Only then is the cookie of an ended session taken away (Q-AUTH-410).
    const forget = this.forgetEnded || this._ended();
    try {
      this._whoami.set(await this.api.whoami(forget));
      this.forgetEnded = false;
      this.forgetConversations(this._whoami()?.principal?.id ?? null);
      this._me.set(await this.api.authzMe());
      this._loadError.set(null);
      this._state.set('authenticated');
      this._ended.set(false);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) {
        this.forgetEnded = false;
        this._loadError.set(null);
        this._whoami.set(null);
        this._me.set(null);
        this.forgetConversations(null);
        // The code, not the status, tells an ended session from none (R-AUTH-002); a caller who knows is a visitor, whose
        // answer has cleared the cookie.
        this._state.set(e.code === 'session_expired' && !forget ? 'ended' : 'anonymous');
        this._ended.set(false);
      } else {
        this._loadError.set(asFailure(e));
        this._state.set('failed');
      }
    }
  }
}
