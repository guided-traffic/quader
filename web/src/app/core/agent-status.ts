import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { AgentStatusApi, AgentStatusOf } from '../api/agent-status-api';
import { AgentTrail } from './agent-trail';
import { LIVE_IDLE_MS, live } from './live-refresh';
import { SessionStore } from './session-store';

/** The caller of a visitor who is not signed in: one for every visitor of the browser, never kept beyond the page. */
export const VISITOR = 'visitor';

/**
 * Whether the assistant is on for the caller (R-AGENT-001, R-AGENT-002), where its questions go (R-AGENT-013), and whether its panel is
 * open. Part of the first page: the top bar's button needs it; the panel and the conversation load with the panel. The caller is the
 * signed-in user, or a visitor who is not signed in (`VISITOR`), whom the setting may let in too. Asked at once per caller, again when
 * a turn answers that the assistant is off or not for this caller and when the administrator saves its setting (`refresh`), and once a
 * minute while the window is seen, so the button comes and goes without a reload (R-UI-213).
 */
@Injectable({ providedIn: 'root' })
export class AgentStatus {
  private readonly api = inject(AgentStatusApi);
  private readonly session = inject(SessionStore);
  private readonly trail = inject(AgentTrail);

  private readonly answer = signal<{ readonly caller: string; readonly status: AgentStatusOf } | null>(null);
  /** The signed-in user's principal ID, or `VISITOR`; null while the session is not known. */
  readonly caller = computed(() => {
    if (this.session.authenticated()) return this.session.whoami()?.principal?.id ?? null;
    return this.session.state() === 'anonymous' ? VISITOR : null;
  });
  /** The caller is a visitor who is not signed in. */
  readonly visitor = computed(() => this.caller() === VISITOR);
  private readonly _open = signal(false);

  private readonly current = computed(() => {
    const c = this.caller();
    const a = this.answer();
    return c !== null && a?.caller === c ? a.status : null;
  });
  /** The assistant is on: an endpoint and a model are set. */
  readonly available = computed(() => this.current()?.available === true);
  /** The assistant is on for this caller: the top bar's button shows. */
  readonly usable = computed(() => this.current()?.allowed === true);
  /** Where the questions go, as the setting names it: the administrator's name for it, or the endpoint's host. */
  readonly service = computed(() => this.current()?.service ?? '');
  /** The panel is open. It stays open when a turn finds the assistant off or not for the caller, and says so; it closes at sign-out. */
  readonly open = this._open.asReadonly();

  constructor() {
    effect(() => {
      const c = this.caller();
      untracked(() => {
        if (this.answer()?.caller === c) return;
        // Another caller: nothing of the last one's panel, answer or trail stays.
        this._open.set(false);
        this.answer.set(null);
        this.trail.clear();
        if (c !== null) void this.read(c);
      });
    });
    live({
      reload: async () => {
        const c = this.caller();
        if (c !== null && !(await this.read(c))) throw new Error('The availability of the assistant was not read.');
      },
      every: () => (this.caller() === null ? null : LIVE_IDLE_MS),
    });
  }

  /** Reads again whether the assistant is on. */
  async refresh(): Promise<void> {
    const c = this.caller();
    if (c !== null) await this.read(c);
  }

  /** A turn was refused: `409 agent_off` takes the assistant away, `403 agent_not_allowed` takes it from this caller. */
  refused(code: 'agent_off' | 'agent_not_allowed'): void {
    const c = this.caller();
    const a = this.answer();
    if (c === null || a?.caller !== c) return;
    this.answer.set({ caller: c, status: code === 'agent_off' ? { available: false, allowed: false } : { ...a.status, allowed: false } });
  }

  toggle(): void {
    this._open.update((o) => !o);
  }

  close(): void {
    this._open.set(false);
  }

  /** Opens the panel; the top bar's button does, and a test. */
  show(): void {
    this._open.set(true);
  }

  /**
   * Reads whether the assistant is on for `caller`; false when the read failed. A failed first read shows no button, a failed read after
   * that keeps what the last one said; the next read asks again.
   */
  private async read(caller: string): Promise<boolean> {
    try {
      const status = await this.api.status();
      if (this.caller() === caller) this.answer.set({ caller, status });
      return true;
    } catch {
      if (this.caller() === caller && this.answer()?.caller !== caller) this.answer.set({ caller, status: { available: false, allowed: false } });
      return false;
    }
  }
}
