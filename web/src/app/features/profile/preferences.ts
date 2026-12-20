import { Component, computed, inject, signal } from '@angular/core';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill, flag, oneOf } from '../../shared/agent-fill-map';
import { LoadedPreferences, PreferencesApi, PreferencesPatch } from '../../api/preferences-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { PreferencesStore } from '../../core/preferences-store';
import { ThemeStore } from '../../core/theme-store';
import { THEMES, UiTheme } from '../../shared/theme';
import { TimeFormatStore } from '../../core/time-format-store';
import { SelectField, SelectOption } from '../../shared/access/fields';
import { ConflictFields, ConflictResolver } from '../../shared/conflict-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { TIME_FORMATS, formatTime } from '../../shared/time-format';
import { timeFormatOptions } from '../../shared/time-format-options';
import { Busy } from '../../shared/ui/busy';
import { Checkbox } from '../../shared/ui/checkbox';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';

/** A choice of the mode: its stored value ('' is the system's scheme), its name and its icon. */
interface ModeOption {
  readonly value: '' | 'light' | 'dark';
  readonly label: string;
  readonly icon: string;
}

/** A choice of the theme: its stored value ('' is the installation's theme), its name and its icon. */
interface ThemeOption {
  readonly value: '' | UiTheme;
  readonly label: string;
  readonly icon: string;
}

/**
 * The names of the themes (R-UI-293): Cold and Warm in every language, as the owner named them; the words around them are translated.
 */
export const THEME_NAMES: Readonly<Record<UiTheme, string>> = { cold: 'Cold', warm: 'Warm' };

/**
 * The page **Preferences** of the user settings (R-UI-029, R-API-021): the mode (Light, Dark, System; System is the default and follows
 * the operating system), the theme (Cold, Warm, the installation's; R-UI-293), the language, the form of a time and the single-key
 * shortcuts, kept with the account and saved together with `If-Match`; a 412 opens the conflict dialog with their version against
 * yours. The mode stored here is the one every visit starts in: the top bar's button only switches the current view (the owner,
 * 2026-12-03). Mode and theme apply on saving, in place.
 */
@Component({
  selector: 'quader-preferences',
  imports: [AgentMark, Busy, Checkbox, ErrorNotice, Loading, PageHeader, SelectField],
  template: `
    <quader-page-header [heading]="heading" [description]="intro" />

    @if (error(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    @if (loaded()) {
      <form data-agent-form="updatePreferences" class="form-grid" (submit)="save($event)">
        <!-- The mode as the reference's three buttons (its segmented control, Q-UI-1663): the chosen one pressed. -->
        <div class="field mode-field">
          <span class="field-label" id="preferences-mode" i18n="@@profile.pref.mode">Mode</span>
          <div class="segmented" role="group" aria-labelledby="preferences-mode" data-testid="preferences-mode">
            @for (m of modes; track m.value) {
              <button class="btn btn-default" type="button" [attr.aria-pressed]="scheme() === m.value" (click)="scheme.set(m.value)">
                <span class="material-icons" aria-hidden="true">{{ m.icon }}</span>
                <span>{{ m.label }}</span>
              </button>
            }
          </div>
          <quader-agent-mark [on]="marks.has('scheme')" />
        </div>
        <!-- The theme, the same control: the colours only, every form is the same in both (R-UI-293). -->
        <div class="field mode-field">
          <span class="field-label" id="preferences-theme" i18n="@@profile.pref.theme">Theme</span>
          <div class="segmented" role="group" aria-labelledby="preferences-theme" data-testid="preferences-theme">
            @for (t of themeOptions(); track t.value) {
              <button class="btn btn-default" type="button" [attr.aria-pressed]="theme() === t.value" (click)="theme.set(t.value)">
                <span class="material-icons" aria-hidden="true">{{ t.icon }}</span>
                <span>{{ t.label }}</span>
              </button>
            }
          </div>
          <quader-agent-mark [on]="marks.has('theme')" />
        </div>
        <quader-select-field i18n-label="@@profile.pref.locale" label="Language" name="locale" [options]="localeOptions" [(value)]="locale" />
        <quader-agent-mark [on]="marks.has('locale')" />
        <quader-select-field
          i18n-label="@@profile.pref.time-format"
          label="Time format"
          name="timeFormat"
          [options]="timeFormatOptions()"
          [(value)]="timeFormat"
        />
        <quader-agent-mark [on]="marks.has('timeFormat')" />
        <quader-checkbox [checked]="shortcuts()" (checkedChange)="shortcuts.set($event)">
          <ng-container i18n="@@profile.pref.shortcuts">Keyboard shortcuts with a single key, such as / for the search</ng-container>
        </quader-checkbox>
        <quader-agent-mark [on]="marks.has('keyboardShortcuts')" />
        <div class="row-actions">
          <button class="btn btn-confirm" type="submit" [disabled]="saving()" [quaderBusy]="saving()" i18n="@@profile.pref.save">Save preferences</button>
        </div>
      </form>
    } @else if (!error()) {
      <quader-loading size="page" i18n="@@profile.pref.loading">Loading your preferences.</quader-loading>
    }
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .mode-field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-3);
    }
    .segmented .btn {
      gap: var(--quader-space-2);
    }
  `,
})
export class Preferences {
  protected readonly heading = $localize`:@@profile.pref.heading:Preferences`;
  protected readonly intro = $localize`:@@profile.pref.description:How Quader looks and reads for you, kept with your account in every browser.`;
  private readonly api = inject(PreferencesApi);
  private readonly store = inject(PreferencesStore);
  private readonly conflicts = inject(ConflictResolver);
  private readonly notifier = inject(Notifier);
  private readonly times = inject(TimeFormatStore);
  private readonly themes = inject(ThemeStore);

  protected readonly error = signal<ApiError | null>(null);
  protected readonly loaded = signal(false);
  protected readonly saving = signal(false);

  protected readonly locale = signal('');
  protected readonly scheme = signal<ModeOption['value']>('');
  protected readonly theme = signal<ThemeOption['value']>('');
  protected readonly timeFormat = signal('');
  protected readonly shortcuts = signal(false);
  private current: LoadedPreferences | null = null;

  protected readonly modes: readonly ModeOption[] = [
    { value: 'light', label: $localize`:@@profile.pref.mode.light:Light`, icon: 'light_mode' },
    { value: 'dark', label: $localize`:@@profile.pref.mode.dark:Dark`, icon: 'dark_mode' },
    { value: '', label: $localize`:@@profile.pref.mode.system:System`, icon: 'brightness_auto' },
  ];
  /** Cold, Warm, and the installation's theme, which names the one it is now (R-UI-294). */
  protected readonly themeOptions = computed<readonly ThemeOption[]>(() => [
    { value: 'cold', label: THEME_NAMES.cold, icon: 'ac_unit' },
    { value: 'warm', label: THEME_NAMES.warm, icon: 'wb_twilight' },
    {
      value: '',
      label: $localize`:@@profile.pref.theme.installation:Default (${THEME_NAMES[this.themes.installation()]}:theme:)`,
      icon: 'domain',
    },
  ]);
  protected readonly localeOptions: readonly SelectOption[] = [
    { value: '', label: $localize`:@@profile.pref.locale.browser:Follow the browser` },
    { value: 'en', label: 'English' },
    { value: 'de', label: 'Deutsch' },
  ];
  /**
   * The forms of a time, each with today's time as its example (R-UI-250, Q-UI-1561); the first option follows the installation's
   * default, shows it and is called "Default", as the theme's is (R-UI-293): every option reads whole in the select at 390 px.
   */
  protected readonly timeFormatOptions = computed<readonly SelectOption[]>(() => {
    const now = Date.now();
    return [
      {
        value: '',
        label: $localize`:@@profile.pref.time-format.installation:${formatTime(now, { format: this.times.installation() })}:example: — Default`,
      },
      ...timeFormatOptions(now),
    ];
  });

  /** The assistant's fill (R-AGENT-011): null for a member that follows the browser or the installation; the person saves. */
  protected readonly marks = agentFill('updatePreferences', {
    scheme: oneOf(this.scheme, ['light', 'dark', ''], { none: '' }),
    theme: oneOf(this.theme, [...THEMES, ''], { none: '' }),
    locale: oneOf(this.locale, this.localeOptions.map((o) => o.value), { none: '' }),
    timeFormat: oneOf(this.timeFormat, ['', ...TIME_FORMATS], { none: '' }),
    keyboardShortcuts: flag(this.shortcuts),
  });

  constructor() {
    void this.load();
  }

  protected async load(): Promise<void> {
    try {
      this.adopt(await this.api.load());
      this.error.set(null);
    } catch (e) {
      // Service accounts and CI tokens have no preferences (R-API-021); the page says so.
      this.error.set(asApiError(e));
    }
  }

  private adopt(loaded: LoadedPreferences): void {
    this.current = loaded;
    this.locale.set(loaded.preferences.locale ?? '');
    const scheme = loaded.preferences.scheme;
    this.scheme.set(scheme === 'light' || scheme === 'dark' ? scheme : '');
    const theme = loaded.preferences.theme;
    this.theme.set(theme === 'cold' || theme === 'warm' ? theme : '');
    this.timeFormat.set(loaded.preferences.timeFormat ?? '');
    this.shortcuts.set(loaded.preferences.keyboardShortcuts);
    this.loaded.set(true);
  }

  private patch(): PreferencesPatch {
    return {
      locale: this.locale() || null,
      scheme: this.scheme() || null,
      theme: this.theme() || null,
      timeFormat: this.timeFormat() || null,
      keyboardShortcuts: this.shortcuts(),
    };
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.current) return;
    this.saving.set(true);
    this.error.set(null);
    try {
      await this.write(this.current.etag);
    } catch (e) {
      const error = asApiError(e);
      if (error.status === 412) await this.resolveConflict();
      else this.error.set(error);
    } finally {
      this.saving.set(false);
    }
  }

  private async write(etag: string): Promise<void> {
    const saved = await this.api.patch(this.patch(), etag);
    this.adopt(saved);
    this.store.adopt(saved);
    this.marks.clear();
    this.notifier.status($localize`:@@profile.pref.saved:Preferences saved.`);
  }

  /** The preferences' labels and the options their controls show, for the conflict dialog (R-UI-042, Q-UI-1210). */
  private conflictFields(): ConflictFields {
    const option = (options: readonly { value: string; label: string }[]) => (v: unknown) =>
      options.find((o) => o.value === v)?.label ?? String(v);
    const system = this.modes.find((m) => m.value === '')!.label;
    return {
      '/locale': {
        label: $localize`:@@profile.pref.locale:Language`,
        show: option(this.localeOptions),
        empty: this.localeOptions[0]!.label,
      },
      '/scheme': { label: $localize`:@@profile.pref.mode:Mode`, show: option(this.modes), empty: system },
      '/theme': {
        label: $localize`:@@profile.pref.theme:Theme`,
        show: option(this.themeOptions()),
        empty: this.themeOptions().find((t) => t.value === '')!.label,
      },
      '/timeFormat': {
        label: $localize`:@@profile.pref.time-format:Time format`,
        show: option(this.timeFormatOptions()),
        empty: this.timeFormatOptions()[0]!.label,
      },
      '/keyboardShortcuts': $localize`:@@profile.pref.shortcuts:Keyboard shortcuts with a single key, such as / for the search`,
    };
  }

  /** 412: show their version against mine; "Overwrite" sends mine with the ETag read now. */
  private async resolveConflict(): Promise<void> {
    const current = await this.api.load();
    const theirs = {
      locale: current.preferences.locale,
      scheme: current.preferences.scheme,
      theme: current.preferences.theme,
      timeFormat: current.preferences.timeFormat,
      keyboardShortcuts: current.preferences.keyboardShortcuts,
    };
    const decision = await this.conflicts.resolve({ mine: this.patch(), theirs, fields: this.conflictFields() });
    if (decision === 'overwrite') {
      try {
        await this.write(current.etag);
      } catch (e) {
        this.error.set(asApiError(e));
      }
    } else {
      this.adopt(current);
    }
  }
}
