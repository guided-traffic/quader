import { DOCUMENT } from '@angular/common';
import { Injectable, LOCALE_ID, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { LoadedPreferences, PreferencesApi } from '../api/preferences-api';
import { BrowserNavigation } from './browser-navigation';
import { ReadAgain } from './read-again';
import { ThemeStore } from './theme-store';
import { TimeFormatStore } from './time-format-store';

export const LOCALES = ['en', 'de'] as const;
export type UiLocale = (typeof LOCALES)[number];
/** The mode: the colour scheme, light or dark (R-API-021). The theme, Cold or Warm, is the other choice (`ThemeStore`). */
export type UiScheme = 'light' | 'dark';

// >>> M1 ui-b
/** The API types `scheme` as a string; only the two known values are applied. */
function asScheme(value: string | null): UiScheme | null {
  return value === 'light' || value === 'dark' ? value : null;
}
// <<< M1 ui-b

/**
 * UI preferences (R-API-021): language, mode, theme (R-UI-293, handed to `ThemeStore`), the form of a time (R-UI-250, handed to
 * `TimeFormatStore`) and the shortcuts. The language build is chosen by the URL (`/ui/{locale}/`, Q-UI-5), so switching stores the
 * preference and reloads the same route under the other locale. The mode is applied through `data-scheme` on the root element: the
 * stored mode (the page Preferences of the user settings sets it), unless the top bar's toggle switched the current view, which stores
 * nothing (the owner, 2026-12-03).
 */
@Injectable({ providedIn: 'root' })
export class PreferencesStore {
  private readonly api = inject(PreferencesApi);
  private readonly document = inject(DOCUMENT);
  private readonly router = inject(Router);
  private readonly navigation = inject(BrowserNavigation);
  private readonly times = inject(TimeFormatStore);
  private readonly themes = inject(ThemeStore);

  /** The locale of the running build. */
  readonly locale: UiLocale = inject(LOCALE_ID).startsWith('de') ? 'de' : 'en';

  private readonly _scheme = signal<UiScheme | null>(null);
  /** The scheme the top bar's toggle switched the current view to; null while the stored mode shows. Never stored. */
  private readonly _switched = signal<UiScheme | null>(null);
  private readonly _keyboardShortcuts = signal(true);
  private readonly again = new ReadAgain(() => this.load());
  private loaded: LoadedPreferences | null = null;
  private readonly systemQuery = this.document.defaultView?.matchMedia?.('(prefers-color-scheme: dark)') ?? null;
  /** The scheme of the operating system, followed while it changes. */
  private readonly systemScheme = signal<UiScheme>(this.systemQuery?.matches ? 'dark' : 'light');

  /** The stored mode, or null when the operating system's scheme decides (System, the default). */
  readonly scheme = this._scheme.asReadonly();
  /** The scheme the view shows now: the toggled one, else the stored mode, else the operating system's. */
  readonly shownScheme = computed<UiScheme>(() => this._switched() ?? this._scheme() ?? this.systemScheme());
  /**
   * Whether single-key shortcuts such as `/` for the search are on (R-API-021, Q-UI-401): on by default, until the stored
   * preferences say otherwise.
   */
  readonly keyboardShortcuts = this._keyboardShortcuts.asReadonly();

  constructor() {
    this.systemQuery?.addEventListener?.('change', (e) => this.systemScheme.set(e.matches ? 'dark' : 'light'));
  }

  /** Reads the stored preferences once per sign-in and applies the mode and the theme. */
  async load(): Promise<void> {
    try {
      this.loaded = await this.api.load();
      this.applyScheme(asScheme(this.loaded.preferences.scheme));
      this.themes.adoptOwn(this.loaded.preferences.theme);
      this.times.adoptOwn(this.loaded.preferences.timeFormat);
      this._keyboardShortcuts.set(this.loaded.preferences.keyboardShortcuts);
      this.again.answered();
    } catch (e) {
      // Preferences are a convenience; defaults apply when they cannot be read (service
      // accounts and CI tokens get 403, R-API-021). A failure that may pass is read again by itself (R-UI-216): the default mode
      // used to stay for the whole session. The theme of the first paint stands meanwhile: the server wrote the reader's.
      this.loaded = null;
      this.again.failed(e);
    }
  }

  // >>> M1 ui-b
  /**
   * Takes over preferences that the page Preferences saved with its own conflict handling: shows the saved mode (a toggle of the
   * top bar ends) and theme, keeps the new ETag, and loads the other locale build when the stored language differs from the running one (Q-UI-5).
   */
  adopt(saved: LoadedPreferences): void {
    this.loaded = saved;
    this._switched.set(null);
    this.applyScheme(asScheme(saved.preferences.scheme));
    this.themes.adoptOwn(saved.preferences.theme);
    this.times.adoptOwn(saved.preferences.timeFormat);
    this._keyboardShortcuts.set(saved.preferences.keyboardShortcuts);
    const stored = saved.preferences.locale;
    if ((stored === 'en' || stored === 'de') && stored !== this.locale) {
      this.navigation.assign(`/ui/${stored}${this.router.url}`);
    }
  }
  // <<< M1 ui-b

  /**
   * The top bar's toggle (the owner, 2026-12-03): the view switches between light and dark until the next load of the page; nothing is
   * stored, so a reload or a new session shows the stored mode again.
   */
  toggleScheme(): void {
    this._switched.set(this.shownScheme() === 'dark' ? 'light' : 'dark');
    this.applyScheme(this._scheme());
  }

  /** Stores the language and loads the same route in the other locale build. */
  async setLocale(locale: UiLocale): Promise<void> {
    if (locale === this.locale) return;
    await this.store({ locale });
    this.navigation.assign(`/ui/${locale}${this.router.url}`);
  }

  /** Keeps the stored mode and sets the root's `data-scheme` to what shows: the toggled scheme, else the stored mode, else none. */
  private applyScheme(scheme: UiScheme | null): void {
    this._scheme.set(scheme);
    const shown = this._switched() ?? scheme;
    const root = this.document.documentElement;
    if (shown === null) root.removeAttribute('data-scheme');
    else root.setAttribute('data-scheme', shown);
  }

  private async store(patch: Parameters<PreferencesApi['patch']>[0]): Promise<void> {
    try {
      this.loaded ??= await this.api.load();
      this.loaded = await this.api.patch(patch, this.loaded.etag);
    } catch {
      // The choice still applies to this tab; it is not remembered for the next visit.
      this.loaded = null;
    }
  }
}
