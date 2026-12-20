import { DOCUMENT } from '@angular/common';
import { Injectable, computed, inject, signal } from '@angular/core';
import { ApiError } from '../../app/api/problem';
import { LegalStore } from '../../app/core/legal-store';
import { FACTORY_THEME, asTheme } from '../../app/shared/theme';
import { isTimeFormat, timeFormat } from '../../app/shared/time-format';
import { BastionState } from './answers';
import { BastionData } from './http';

/**
 * The Bastion's state as the application shows it (R-UI-227, W-35's B.2b): the time of the catalogue it serves, for the footer's "As
 * of" and the band above an old page, and whether it serves at all (`not_ready`, a `503` while the replica holds no catalogue). The
 * shell reads it at once and then at the idle cadence of a live view (R-UI-213); the legal pages are read with it, as the main
 * installation reads them with its banner. Its form of a time is the installation's default (R-UI-250, bastion.md R-BAS-128): the
 * application writes every time in it, as the main installation does for a reader who chose none, and a change reaches an open page at
 * the next read; a form this build does not know keeps the one in force. Its theme is the installation's (api-and-ui.md R-UI-294): the
 * server writes it into the page before the first paint, and a change reaches an open page at the next read, in place (R-UI-213); a
 * theme this build does not know keeps the one in force, and a page without the server's (the dev server's) starts in the factory theme.
 */
@Injectable({ providedIn: 'root' })
export class BastionStateStore {
  private readonly data = inject(BastionData);
  private readonly legal = inject(LegalStore);
  private readonly root = inject(DOCUMENT).documentElement;

  private readonly _state = signal<BastionState | null>(null);
  private readonly _failure = signal<ApiError | null>(null);
  private reading: Promise<void> | null = null;

  /** The state of the last answer; null before the first and while the replica is not ready. */
  readonly state = this._state.asReadonly();
  /** The failure of the last read, null after an answer. */
  readonly failure = this._failure.asReadonly();
  /** The replica holds no catalogue to show yet: its pages say so in place of their content. */
  readonly notReady = computed(() => {
    const f = this._failure();
    return f !== null && f.status === 503 && f.problem?.code === 'not_ready';
  });
  /** The web interface is switched off: every page answers what its read answered. */
  readonly off = computed(() => this._failure()?.status === 404);
  /** The first read has answered or failed. */
  readonly settled = computed(() => this._state() !== null || this._failure() !== null);
  /**
   * The pages name the repositories (R-UI-273): true unless the state says **Hide repositories** is on (R-UI-274). Until the first
   * answer it is true; the routes that depend on it wait for that answer (`ready`).
   */
  readonly repositoriesShown = computed(() => !(this._state()?.hideRepositories ?? false));

  constructor() {
    if (!asTheme(this.root.getAttribute('data-theme'))) this.root.setAttribute('data-theme', FACTORY_THEME);
  }

  /** Resolves once the first read has answered or failed: what a route asks before it decides by the switch. */
  async ready(): Promise<void> {
    if (!this.settled()) await this.refresh();
  }

  /** Reads the state and the legal pages; concurrent calls share the read. A failure keeps the last state, as the banner's does. */
  refresh(): Promise<void> {
    this.reading ??= this.read().finally(() => {
      this.reading = null;
    });
    return this.reading;
  }

  private async read(): Promise<void> {
    const legal = this.legal.refresh();
    try {
      const state = await this.data.get<BastionState>('state');
      this._state.set(state);
      this._failure.set(null);
      if (isTimeFormat(state.timeFormat)) timeFormat.set(state.timeFormat);
      const theme = asTheme(state.theme);
      if (theme) this.root.setAttribute('data-theme', theme);
    } catch (e) {
      this._failure.set(e instanceof ApiError ? e : new ApiError(0, null, null, null));
      if (this.notReady()) this._state.set(null);
    } finally {
      await legal;
    }
  }
}
