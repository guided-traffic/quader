import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { AgentStatusApi } from '../api/agent-status-api';
import { LIVE_IDLE_MS, live } from './live-refresh';
import { SessionStore } from './session-store';

/**
 * Whether the assistant is on for the signed-in user (R-AGENT-001), and whether its panel is open (R-AGENT-013). Part of the first page:
 * the top bar's button needs it; the panel and the conversation load with the panel. Asked at once per signed-in principal, again when
 * a turn answers that it is off and when the administrator saves its setting (`refresh`), and once a minute while the window is seen,
 * so the button comes and goes without a reload when an administrator elsewhere turns the assistant on or off (R-UI-213).
 */
@Injectable({ providedIn: 'root' })
export class AgentStatus {
  private readonly api = inject(AgentStatusApi);
  private readonly session = inject(SessionStore);

  private readonly answer = signal<{ readonly principal: string; readonly available: boolean } | null>(null);
  private readonly principal = computed(() => (this.session.authenticated() ? (this.session.whoami()?.principal?.id ?? null) : null));
  private readonly _open = signal(false);

  /** The assistant's button shows: a signed-in user, and an endpoint and a model set. */
  readonly available = computed(() => {
    const p = this.principal();
    const a = this.answer();
    return p !== null && a?.principal === p && a.available;
  });
  /**
   * The panel is open. It stays open when a turn finds the assistant off, and says so (R-AGENT-001); it closes at sign-out.
   */
  readonly open = this._open.asReadonly();

  constructor() {
    effect(() => {
      const p = this.principal();
      untracked(() => {
        if (p === null) {
          this._open.set(false);
          this.answer.set(null);
        } else if (this.answer()?.principal !== p) {
          void this.read(p);
        }
      });
    });
    live({
      reload: async () => {
        const p = this.principal();
        if (p !== null && !(await this.read(p))) throw new Error('The availability of the assistant was not read.');
      },
      every: () => (this.principal() === null ? null : LIVE_IDLE_MS),
    });
  }

  /** Reads again whether the assistant is on. */
  async refresh(): Promise<void> {
    const p = this.principal();
    if (p !== null) await this.read(p);
  }

  /** The answer of a turn said the assistant is off (`409 agent_off`): the button goes until it is on again. */
  off(): void {
    const p = this.principal();
    if (p !== null) this.answer.set({ principal: p, available: false });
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
   * Reads whether the assistant is on, for `principal`; false when the read failed. A failed first read shows no button, a failed read
   * after that keeps what the last one said; the next read asks again.
   */
  private async read(principal: string): Promise<boolean> {
    try {
      const available = await this.api.available();
      if (this.principal() === principal) this.answer.set({ principal, available });
      return true;
    } catch {
      if (this.principal() === principal && this.answer()?.principal !== principal) this.answer.set({ principal, available: false });
      return false;
    }
  }
}
