import { Injectable, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, TitleStrategy } from '@angular/router';
import { filter, tap } from 'rxjs';

/**
 * How many views the trail keeps between two turns: the last ones, the current view not counted. The server keeps as many of what it
 * is sent (agent.md R-AGENT-002, Q-AGENT-59): a line each in the model's context, and a person who opened more than ten pages before
 * asking means the last of them.
 */
export const MAX_TRAIL = 10;

/** A view the user opened: its path, without the query, and its title as the router names it, without the product's name. */
export interface TrailEntry {
  readonly path: string;
  readonly title: string;
}

/**
 * The views the user opened since the assistant's previous turn (agent.md R-AGENT-002): every navigation that reaches another path, in
 * memory, from the first page on, so the first question knows them too. A turn takes them (`take`) and the trail starts again; a
 * change of the caller (sign-in, sign-out) clears it. Part of the first page, without the registry: the panel maps a path to the
 * registry's route when it sends the turn.
 */
@Injectable({ providedIn: 'root' })
export class AgentTrail {
  private readonly router = inject(Router);
  private readonly titles = inject(TitleStrategy);
  /** The views since the last turn, the current one last; at most MAX_TRAIL + 1. */
  private entries: TrailEntry[] = [];

  /**
   * The last navigation's end. Each end goes into the trail as it comes (`tap`), not through an effect: an effect sees only the last of
   * two navigations that end before it runs.
   */
  readonly ended = toSignal(
    this.router.events.pipe(
      filter((e): e is NavigationEnd => e instanceof NavigationEnd),
      tap((e) => this.opened(e.urlAfterRedirects)),
    ),
  );

  /** The title of the view the router shows now, as its route names it; empty where it names none. */
  title(): string {
    return this.titles.buildTitle(this.router.routerState.snapshot) ?? '';
  }

  /**
   * The views opened since the previous turn, oldest first, without the current one; the trail starts again from the current view.
   */
  take(): TrailEntry[] {
    const current = this.entries.at(-1);
    const out = current && current.path === pathOf(this.router.url) ? this.entries.slice(0, -1) : [...this.entries];
    this.entries = current ? [current] : [];
    return out.slice(-MAX_TRAIL);
  }

  clear(): void {
    this.entries = [];
  }

  private opened(url: string): void {
    const path = pathOf(url);
    // A query or a fragment alone (a list's filter, a tab) stays on the view: its title may change, its entry does not repeat.
    if (this.entries.at(-1)?.path === path) {
      this.entries[this.entries.length - 1] = { path, title: this.title() };
      return;
    }
    this.entries.push({ path, title: this.title() });
    if (this.entries.length > MAX_TRAIL + 1) this.entries.splice(0, this.entries.length - MAX_TRAIL - 1);
  }
}

function pathOf(url: string): string {
  return url.split(/[?#]/)[0] ?? '/';
}
