import { DOCUMENT } from '@angular/common';
import { Injectable, computed, effect, inject, signal } from '@angular/core';
import { SystemApi } from '../api/system-api';

/** The themes (R-UI-293), in the order the screens offer them. A theme is the colours; every form is the same in both. */
export const THEMES = ['cold', 'warm'] as const;
export type UiTheme = (typeof THEMES)[number];
/** The installation's theme while neither the configuration nor an administrator set one (R-UI-294). */
export const FACTORY_THEME: UiTheme = 'warm';

/** The API types a theme as a string; only the known values are taken. */
export function asTheme(value: string | null | undefined): UiTheme | null {
  return value === 'cold' || value === 'warm' ? value : null;
}

/**
 * Which theme the main application shows (R-UI-293, R-UI-294): the reader's own choice (the preferences' `theme`, which
 * `PreferencesStore` hands over), else the installation's (`GET /api/v1/system/theme`, public, read with the banner at its cadence, so a
 * change an administrator saves reaches every screen within a minute, R-UI-213). The server wrote the theme of the first paint into
 * the root's `data-theme`; it stands until the store knows better, so a page never flashes the other theme while it loads.
 */
@Injectable({ providedIn: 'root' })
export class ThemeStore {
  private readonly api = inject(SystemApi);
  private readonly root = inject(DOCUMENT).documentElement;
  /** What the server painted first; the dev server leaves its placeholder there, which is no theme. */
  private readonly initial: UiTheme = asTheme(this.root.getAttribute('data-theme')) ?? FACTORY_THEME;
  private readonly _installation = signal<UiTheme | null>(null);
  /** The reader's own choice; null where they follow the installation's theme or have no session; undefined while not known. */
  private readonly _own = signal<UiTheme | null | undefined>(undefined);

  /** The installation's theme once read, else the theme of the first paint. */
  readonly installation = computed<UiTheme>(() => this._installation() ?? this.initial);
  /** The reader's own choice, null where they follow the installation's theme. */
  readonly own = computed<UiTheme | null>(() => this._own() ?? null);
  /** The theme in force. */
  readonly theme = computed<UiTheme>(() => {
    const own = this._own();
    return own === undefined ? this.initial : (own ?? this.installation());
  });

  constructor() {
    effect(() => this.root.setAttribute('data-theme', this.theme()));
  }

  /** Reads the installation's theme; a failed read keeps the one in force, colours are no reason for an error of their own. */
  async refresh(): Promise<void> {
    try {
      this.adoptInstallation((await this.api.theme()).theme);
    } catch {
      // keep what is in force
    }
  }

  /** The theme an administrator saved, or read. */
  adoptInstallation(value: string | null | undefined): void {
    const theme = asTheme(value);
    if (theme) this._installation.set(theme);
  }

  /** The reader's stored choice; null (or a value this build does not know) follows the installation's theme. */
  adoptOwn(value: string | null | undefined): void {
    this._own.set(asTheme(value));
  }
}
