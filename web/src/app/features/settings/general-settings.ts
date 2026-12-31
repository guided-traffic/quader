import { personName } from '../../shared/person-name';
import { Component, ElementRef, LOCALE_ID, computed, inject, signal, viewChild } from '@angular/core';
import { ApiError } from '../../api/problem';
import {
  Banner as BannerModel,
  MaintenanceMode,
  ReleaseCheck,
  SystemApi,
  SystemInfo,
  ThemeSetting,
  UpstreamContact,
} from '../../api/system-api';
import { BannerStore } from '../../core/banner-store';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Needs } from '../../shared/access/needs';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { parseBannerText } from '../../shared/banner-text';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { noticeBeside } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
import { changedMembers, sectionDraft } from '../../shared/section-draft';
import { RouterLink } from '@angular/router';
import { LoadedVisibilitySettings, VisibilityApi } from '../../api/visibility-api';
import { Checkbox } from '../../shared/ui/checkbox';
import {
  RestrictedLevelsControl,
  VisibilityLevel,
  VisibilityLevelControl,
  firstReasons,
  levelName,
  publicUnavailableReason,
} from '../../shared/ui/visibility-level';
import { Disclosure } from '../../shared/ui/disclosure';
import { ManagedByNote } from '../../shared/ui/managed-by-note';
import { PageHeader } from '../../shared/ui/page-header';
import { Busy } from '../../shared/ui/busy';
import { TimePipe } from '../../shared/time-pipe';
import { timeFormatLabel, timeFormatOptions } from '../../shared/time-format-options';
import { TimeFormat, isTimeFormat } from '../../shared/time-format';
import { TimeFormatStore } from '../../core/time-format-store';
import { ThemeStore } from '../../core/theme-store';
import { ManagedBy } from '../../shared/managed-by';
import { THEMES, UiTheme, asTheme } from '../../shared/theme';
import { THEME_NAMES } from '../profile/preferences';
import { Unavailable } from '../../shared/ui/unavailable';
import { AgentMark, lacks } from '../../shared/agent-fill';
import { FillField, agentFill, flag, guarded, oneOf, text, whole } from '../../shared/agent-fill-map';

type Severity = 'info' | 'warning' | 'critical';

/** The longest messages the API accepts (R-OPS-025, R-OPS-024); the fields show them as hints. */
const MESSAGE_MAX = 2000;
const MAINTENANCE_MESSAGE_MAX = 500;

/** The two members of the section **Visibility**, as its draft keeps them. */
interface VisibilityFields {
  readonly defaultLevel: VisibilityLevel;
  readonly restrictedLevels: readonly VisibilityLevel[];
}

/** The longest contact address the API accepts (R-REPO-11280). */
const CONTACT_MAX = 254;

/** The members of a banner's save that stand at a field of the form: a refusal of only these needs no notice beside them. */
export const BANNER_FIELDS: readonly string[] = ['/severity', '/title', '/message'];

/** The members of a maintenance mode's save that stand at a field of the form. */
export const MODE_FIELDS: readonly string[] = ['/message', '/retryAfterSeconds'];

/** The member of a contact address's save that stands at the form's field. */
export const CONTACT_FIELDS: readonly string[] = ['/address'];

/**
 * General settings (R-UI-033): the public base URL and where it comes from (read only, `GET /api/v1/system/info`), the installation's
 * default project visibility, its restricted visibility levels and what is public now (R-UI-053, R-UI-140,
 * `/api/v1/settings/visibility`), the system banner
 * (R-OPS-025), the default form of a time (R-UI-251, `/api/v1/system/time-format`), the installation's theme (R-UI-294,
 * `/api/v1/system/theme`, read-only where the configuration declares it, with the notice of the pipeline that set it), the daily check for newer versions (R-OPS-1080,
 * `/api/v1/system/release-check`, read-only as the theme is), the contact address for the public registries that ask every client for one
 * (R-REPO-11280, `/api/v1/system/upstream-contact`) and the read-only maintenance mode (R-OPS-024). The banner and the mode are two documents with a save each, so a
 * change of one never carries an unsaved edit of the other. Switching the mode on asks first, because it refuses every write of every
 * user until it is switched off. After a save the notice shows on this screen at once; on every other screen it appears with the
 * next read of the banner store, within a minute (R-UI-033).
 */
@Component({
  selector: 'quader-general-settings',
  imports: [Busy,
    AgentMark,
    PageHeader,
    TimePipe,
    Checkbox,
    ErrorNotice,
    Needs,
    RouterLink,
    SelectField,
    Disclosure,
    ManagedByNote,
    TextField,
    Unavailable,
    VisibilityLevelControl,
    RestrictedLevelsControl,
  ],
  templateUrl: './general-settings.html',
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .settings {
      max-inline-size: var(--quader-settings-measure);
    }
    .source {
      margin-block-start: calc(-1 * var(--quader-space-2));
    }
    .theme-field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin: 0;
      padding: 0;
      border: 0;
    }
    .segmented .btn {
      gap: var(--quader-space-2);
    }
  `,
})
export class GeneralSettings {
  /** A principal's reference as a page names a person (Q-UI-1006). */
  protected readonly person = personName;

  private readonly api = inject(SystemApi);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);
  private readonly notices = inject(BannerStore);
  private readonly visibilityApi = inject(VisibilityApi);
  protected readonly session = inject(SessionStore);
  private readonly times = inject(TimeFormatStore);
  private readonly themes = inject(ThemeStore);
  private readonly locale = inject(LOCALE_ID);

  /** The stored default form of a time and the one chosen in the field (R-UI-251). */
  protected readonly storedTimeFormat = signal<TimeFormat | null>(null);
  protected readonly chosenTimeFormat = signal<string>('');
  protected readonly timeFormatError = signal<ApiError | null>(null);
  protected readonly savingTimeFormat = signal(false);
  protected readonly timeFormatDirty = computed(() => this.storedTimeFormat() !== null && this.chosenTimeFormat() !== this.storedTimeFormat());
  /** Each form with today's time as its example (Q-UI-1561). */
  protected readonly timeFormatChoices: readonly SelectOption[] = timeFormatOptions();
  protected readonly timeFormatSummary = computed(() => {
    const f = this.storedTimeFormat();
    return f ? timeFormatLabel(f) : '';
  });

  /** The stored theme of the installation, whether the configuration declares it, and the one chosen in the control (R-UI-294). */
  protected readonly storedTheme = signal<UiTheme | null>(null);
  protected readonly themeDeclared = signal(false);
  /** The pipeline that set the theme last, for the notice above the choice. */
  protected readonly themeManagedBy = signal<ManagedBy | null>(null);
  protected readonly chosenTheme = signal<string>('');
  protected readonly themeError = signal<ApiError | null>(null);
  protected readonly savingTheme = signal(false);
  protected readonly themeDirty = computed(() => this.storedTheme() !== null && this.chosenTheme() !== this.storedTheme());
  protected readonly themeChoices = THEMES.map((value) => ({ value, label: THEME_NAMES[value], icon: value === 'cold' ? 'ac_unit' : 'wb_twilight' }));
  protected readonly themeSummary = computed(() => {
    const t = this.storedTheme();
    return t ? THEME_NAMES[t] : '';
  });
  protected readonly themeDeclaredReason = $localize`:@@general.theme.declared:Set in the Helm configuration (config.ui.default_theme).`;

  /** The daily check for newer versions (R-OPS-1080): the stored switch, whether the configuration declares it, and the box. */
  protected readonly storedReleaseCheck = signal<boolean | null>(null);
  protected readonly releaseCheckDeclared = signal(false);
  protected readonly chosenReleaseCheck = signal(true);
  protected readonly releaseCheckError = signal<ApiError | null>(null);
  protected readonly savingReleaseCheck = signal(false);
  protected readonly releaseCheckDirty = computed(() => this.storedReleaseCheck() !== null && this.chosenReleaseCheck() !== this.storedReleaseCheck());
  protected readonly releaseCheckSummary = computed(() =>
    this.storedReleaseCheck() ? $localize`:@@general.release.summary-on:Once a day` : $localize`:@@general.release.summary-off:Off`,
  );
  protected readonly releaseCheckDeclaredReason = $localize`:@@general.release.declared:Set in the Helm configuration (config.system.release_check).`;

  /** The contact address for the registries that ask for one (R-REPO-11280): as stored with their names, and the field. */
  protected readonly storedContact = signal<UpstreamContact | null>(null);
  protected readonly contactAddress = signal('');
  protected readonly contactError = signal<ApiError | null>(null);
  /** As the banner's: a refusal of the address stands at its field. */
  protected readonly contactNotice = computed(() => noticeBeside(this.contactError(), CONTACT_FIELDS));
  protected readonly savingContact = signal(false);
  protected readonly contactDirty = computed(() => {
    const stored = this.storedContact();
    return stored !== null && this.contactAddress().trim() !== stored.address;
  });
  protected readonly contactSummary = computed(() => this.storedContact()?.address || $localize`:@@general.contact.summary-none:Not set`);
  /** The only registries that receive the address, by their names. */
  protected readonly contactRegistries = computed(() =>
    new Intl.ListFormat(this.locale, { type: 'conjunction' }).format((this.storedContact()?.registries ?? []).map((r) => r.displayName)),
  );

  protected readonly info = signal<SystemInfo | null>(null);
  protected readonly stored = signal<BannerModel | null>(null);
  protected readonly storedMode = signal<MaintenanceMode | null>(null);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly bannerError = signal<ApiError | null>(null);
  protected readonly modeError = signal<ApiError | null>(null);
  /** A refusal of the banner's fields stands under them (by their pointers, until each changes), so no notice beside them. */
  protected readonly bannerNotice = computed(() => noticeBeside(this.bannerError(), BANNER_FIELDS));
  /** As the banner's: a refusal of the maintenance message or its retry time stands at its field. */
  protected readonly modeNotice = computed(() => noticeBeside(this.modeError(), MODE_FIELDS));
  protected readonly savingBanner = signal(false);
  protected readonly savingMode = signal(false);

  protected readonly bannerEnabled = signal(false);
  protected readonly severity = signal<Severity>('info');
  protected readonly title = signal('');
  protected readonly message = signal('');

  protected readonly readOnly = signal(false);
  protected readonly modeMessage = signal('');
  protected readonly cacheFill = signal(true);
  protected readonly retryAfter = signal('300');

  protected readonly canWrite = computed(() => this.session.has('settings:write'));

  protected readonly visibility = signal<LoadedVisibilitySettings | null>(null);
  protected readonly visibilityLoadError = signal<ApiError | null>(null);
  protected readonly visibilityError = signal<ApiError | null>(null);
  protected readonly savingVisibility = signal(false);
  protected readonly defaultLevel = signal<VisibilityLevel>('private');
  protected readonly restricted = signal<readonly VisibilityLevel[]>([]);
  /** Open when the page opens: the two settings an administrator comes here to set (R-UI-140, Q-UI-540). */
  protected readonly visibilityOpen = signal(true);
  /** Changing the settings needs `security-settings:write` (R-API-056); `settings:write` is the banner's and the mode's. */
  protected readonly canWriteVisibility = computed(() => this.session.has('security-settings:write'));
  private readonly restrictedChanged = computed(() => {
    const stored = this.visibility()?.settings.restrictedLevels ?? [];
    const now = this.restricted();
    return stored.length !== now.length || stored.some((l, i) => l !== now[i]);
  });
  protected readonly visibilityDirty = computed(
    () =>
      this.visibility() !== null &&
      (this.defaultLevel() !== this.visibility()!.settings.defaultLevel || this.restrictedChanged()),
  );
  private readonly visibilitySection = viewChild<unknown, ElementRef<HTMLElement>>('visibilitySection', { read: ElementRef });
  /** What was set before the sign-in the save asked for (R-UI-042), until the section's first answer takes it: only the members that
   *  changed, so that what another administrator saved meanwhile stays. */
  private keptVisibility = sectionDraft<Partial<VisibilityFields>>(
    'visibility',
    () => {
      const stored = this.visibility()?.settings;
      return stored
        ? changedMembers<VisibilityFields>(
            { defaultLevel: stored.defaultLevel, restrictedLevels: stored.restrictedLevels },
            { defaultLevel: this.defaultLevel(), restrictedLevels: this.restricted() },
          )
        : null;
    },
    this.visibilitySection,
  );
  /** A default option is off while Public is unavailable, and while its level is restricted (Q-AUTHZ-284). */
  protected readonly defaultReasons = computed<Partial<Record<VisibilityLevel, string>>>(() => {
    const restricted: Partial<Record<VisibilityLevel, string>> = {};
    for (const level of this.restricted()) {
      restricted[level] = $localize`:@@general.visibility.default-restricted:A restricted level cannot be the default.`;
    }
    return firstReasons(this.visibility()?.settings.publicAvailable === false ? publicUnavailableReason() : {}, restricted);
  });
  /** The default level cannot be restricted: its checkbox is off with the reason (Q-AUTHZ-284). */
  protected readonly restrictReasons = computed<Partial<Record<VisibilityLevel, string>>>(() => ({
    [this.defaultLevel()]: $localize`:@@general.visibility.restrict-default:This is the default project visibility, which cannot be restricted.`,
  }));
  protected readonly visibilitySummary = computed(() => {
    const settings = this.visibility()?.settings;
    let first: string;
    switch (settings?.defaultLevel) {
      case 'internal':
        first = $localize`:@@general.visibility.summary-internal:New projects are internal.`;
        break;
      case 'public':
        first = $localize`:@@general.visibility.summary-public:New projects are public.`;
        break;
      default:
        first = $localize`:@@general.visibility.summary-private:New projects are private.`;
    }
    const restricted = settings?.restrictedLevels ?? [];
    if (restricted.length === 0) return first;
    const names = restricted.map((l) => levelName(l)).join(', ');
    return `${first} ${$localize`:@@general.visibility.summary-restricted:Restricted to administrators: ${names}:levels:.`}`;
  });

  /** The maintenance section opens by itself while the mode is on, so that a read-only installation is seen at once. */
  protected readonly modeOpen = signal(false);
  protected readonly modeSummary = computed(() =>
    this.storedMode()?.mode === 'read_only'
      ? $localize`:@@general.mode.summary-on:Read-only mode is on: every write is refused.`
      : $localize`:@@general.mode.summary-off:Refuse every write during a migration or an incident.`,
  );

  protected readonly severityOptions: readonly SelectOption[] = [
    { value: 'info', label: $localize`:@@general.banner.severity.info:Notice` },
    { value: 'warning', label: $localize`:@@general.banner.severity.warning:Warning` },
    { value: 'critical', label: $localize`:@@general.banner.severity.critical:Critical` },
  ];

  protected readonly bannerDirty = computed(() => {
    const s = this.stored();
    if (!s) return false;
    return (
      this.bannerEnabled() !== s.enabled ||
      this.severity() !== (s.severity ?? 'info') ||
      this.title().trim() !== (s.title ?? '') ||
      this.message().trim() !== (s.message ?? '')
    );
  });

  protected readonly modeDirty = computed(() => {
    const m = this.storedMode();
    if (!m) return false;
    const on = m.mode === 'read_only';
    if (this.readOnly() !== on) return true;
    if (!on) return false;
    return (
      this.modeMessage().trim() !== (m.message ?? '') ||
      this.cacheFill() !== m.cacheFill ||
      Number(this.retryAfter()) !== (m.retryAfterSeconds ?? 300)
    );
  });

  /** The message as the banner will show it: text and `https` links, nothing else (R-OPS-025). */
  protected readonly preview = computed(() => parseBannerText(this.message()));

  protected readonly baseUrlSourceText = computed(() => {
    const info = this.info();
    if (!info) return '';
    return info.baseUrlSource === 'config'
      ? $localize`:@@general.base-url.config:Set in the Helm configuration (config.server.base_url).`
      : $localize`:@@general.base-url.request:Derived from the request, because config.server.base_url is not set. This is for development only.`;
  });

  protected readonly messageHint = $localize`:@@general.banner.message-hint:Plain text. A link is written [text](https://example.com). Other links stay text. At most ${MESSAGE_MAX}:max:\u00a0characters.`;
  protected readonly modeMessageHint = $localize`:@@general.mode.message-hint:Shown to every user and sent with every refused write. At most ${MAINTENANCE_MESSAGE_MAX}:max:\u00a0characters.`;

  /**
   * The assistant's fills of the page's forms (R-AGENT-011, R-AGENT-014), each saved with its own button. A field the user may
   * not change takes nothing, and the model reads why.
   */
  private readonly settingsWrite = (): string | null => (this.canWrite() ? null : lacks('settings:write'));
  private readonly visibilityWrite = (): string | null => (this.canWriteVisibility() ? null : lacks('security-settings:write'));
  protected readonly visibilityMarks = agentFill(
    'updateVisibilitySettings',
    { defaultLevel: this.levelField(), restrictedLevels: this.restrictedField() },
    {
      closed: this.visibilityWrite,
      missing: (member) =>
        member === 'publicAvailable' || member === 'publicObjects'
          ? `${member} is what the installation reports, which the page shows and no field sets.`
          : `The form has no field for ${member}.`,
    },
  );
  protected readonly timeFormatMarks = agentFill(
    'putSystemTimeFormat',
    {
      timeFormat: oneOf(
        this.chosenTimeFormat,
        this.timeFormatChoices.map((o) => o.value),
      ),
    },
    { closed: this.settingsWrite },
  );
  protected readonly themeMarks = agentFill(
    'putSystemTheme',
    { theme: oneOf(this.chosenTheme, THEMES) },
    { closed: () => (this.themeDeclared() ? this.themeDeclaredReason : this.settingsWrite()) },
  );
  protected readonly releaseCheckMarks = agentFill(
    'putReleaseCheck',
    { enabled: flag(this.chosenReleaseCheck) },
    { closed: () => (this.releaseCheckDeclared() ? this.releaseCheckDeclaredReason : this.settingsWrite()) },
  );
  protected readonly contactMarks = agentFill(
    'putUpstreamContact',
    { address: text(this.contactAddress, { max: CONTACT_MAX }) },
    { closed: this.settingsWrite },
  );
  protected readonly bannerMarks = agentFill(
    'putSystemBanner',
    {
      enabled: flag(this.bannerEnabled),
      severity: oneOf(this.severity, ['info', 'warning', 'critical'] as const),
      title: text(this.title),
      message: text(this.message, { max: MESSAGE_MAX }),
    },
    { closed: this.settingsWrite },
  );
  /** The mode first: the message, the cache and the retry show only while read-only is ticked. */
  protected readonly modeMarks = agentFill(
    'putSystemMaintenance',
    {
      mode: this.modeField(),
      message: guarded(text(this.modeMessage, { max: MAINTENANCE_MESSAGE_MAX }), () => this.readOnlyOnly()),
      cacheFill: guarded(flag(this.cacheFill), () => this.readOnlyOnly()),
      retryAfterSeconds: guarded(whole(this.retryAfter, 1, 86400), () => this.readOnlyOnly()),
    },
    { values: () => this.modeBody(), closed: this.settingsWrite },
  );

  constructor() {
    void this.load();
  }

  /** Reads the page; its notice's Retry reads it again, the visibility with it, and the failure stays until the answer (R-UI-216). */
  protected async load(): Promise<void> {
    try {
      const [info, banner, mode, times, theme, release, contact] = await Promise.all([
        this.api.info(),
        this.api.banner(),
        this.api.maintenance(),
        this.api.timeFormat(),
        this.api.theme(),
        this.api.releaseCheck(),
        this.api.upstreamContact(),
      ]);
      this.loadError.set(null);
      this.info.set(info);
      this.adoptBanner(banner);
      this.adoptMode(mode);
      this.adoptTimeFormat(times.timeFormat);
      this.adoptTheme(theme);
      this.adoptReleaseCheck(release);
      this.adoptContact(contact);
    } catch (e) {
      this.loadError.set(asApiError(e));
    }
    await this.loadVisibility();
  }

  /** Apart from the rest, so that a caller who may not read it sees its reason in the section and nothing else breaks. */
  protected async loadVisibility(): Promise<void> {
    try {
      this.adoptVisibility(await this.visibilityApi.load());
      this.visibilityLoadError.set(null);
    } catch (e) {
      this.visibilityLoadError.set(asApiError(e));
    }
  }

  private adoptVisibility(v: LoadedVisibilitySettings): void {
    this.visibility.set(v);
    this.defaultLevel.set(this.keptVisibility?.defaultLevel ?? v.settings.defaultLevel);
    this.restricted.set(this.keptVisibility?.restrictedLevels ?? v.settings.restrictedLevels);
    this.keptVisibility = null;
  }

  protected async saveVisibility(event: Event): Promise<void> {
    event.preventDefault();
    const current = this.visibility();
    if (!current || !this.visibilityDirty() || this.savingVisibility()) return;
    this.savingVisibility.set(true);
    this.visibilityError.set(null);
    // Only the members that changed; the server checks the pair against each other (Q-AUTHZ-284).
    const patch: { defaultLevel?: VisibilityLevel; restrictedLevels?: VisibilityLevel[] } = {};
    if (this.defaultLevel() !== current.settings.defaultLevel) patch.defaultLevel = this.defaultLevel();
    if (this.restrictedChanged()) patch.restrictedLevels = [...this.restricted()];
    try {
      this.adoptVisibility(await this.visibilityApi.patch(patch, current.etag));
      this.visibilityMarks.clear();
      this.notifier.status($localize`:@@general.visibility.saved:Visibility settings saved.`);
    } catch (e) {
      this.visibilityError.set(asApiError(e));
    } finally {
      this.savingVisibility.set(false);
    }
  }

  /** The settings page of a public repository `<project>/<key>`. */
  protected repositoryLink(name: string): string[] {
    const [project = '', key = ''] = name.split('/');
    return ['/projects', project, 'repositories', key, 'settings'];
  }

  /** One of the levels the default may take: neither a restricted level nor Public while Public is unavailable (Q-AUTHZ-284). */
  private levelField(): FillField {
    return {
      read: () => this.defaultLevel(),
      write: (v) => {
        const levels: readonly VisibilityLevel[] = ['private', 'internal', 'public'];
        const open = levels.filter((l) => this.defaultReasons()[l] === undefined);
        if (typeof v !== 'string' || !open.includes(v as VisibilityLevel)) return `one of ${open.join(', ')} (a restricted level, and Public while it is unavailable, cannot be the default)`;
        this.visibilityOpen.set(true);
        this.defaultLevel.set(v as VisibilityLevel);
        return null;
      },
    };
  }

  /** The restricted levels, in the order the page lists them; never the default level. */
  private restrictedField(): FillField {
    return {
      read: () => this.restricted(),
      write: (v) => {
        const levels: readonly VisibilityLevel[] = ['private', 'internal', 'public'];
        if (!Array.isArray(v) || !v.every((l) => levels.includes(l as VisibilityLevel)) || v.includes(this.defaultLevel())) {
          return `a list of the levels private, internal, public without the default level ${this.defaultLevel()}`;
        }
        this.visibilityOpen.set(true);
        this.restricted.set(levels.filter((l) => v.includes(l)));
        return null;
      },
    };
  }

  /** The mode as the request names it; the checkbox holds it as read-only or not. */
  private modeField(): FillField {
    return {
      read: () => (this.readOnly() ? 'read_only' : 'normal'),
      write: (v) => {
        if (v !== 'normal' && v !== 'read_only') return 'one of normal, read_only';
        this.modeOpen.set(true);
        this.readOnly.set(v === 'read_only');
        return null;
      },
    };
  }

  private readOnlyOnly(): string | null {
    if (!this.readOnly()) return 'no value while the mode is not read_only: set mode to read_only with it';
    this.modeOpen.set(true);
    return null;
  }

  /** The body the mode's save sends. */
  private modeBody(): Readonly<Record<string, unknown>> {
    return this.readOnly()
      ? { mode: 'read_only', message: this.modeMessage().trim(), cacheFill: this.cacheFill(), retryAfterSeconds: Number(this.retryAfter()) }
      : { mode: 'normal' };
  }

  private adoptTimeFormat(value: string): void {
    if (!isTimeFormat(value)) return;
    this.storedTimeFormat.set(value);
    this.chosenTimeFormat.set(value);
  }

  protected async saveTimeFormat(event: Event): Promise<void> {
    event.preventDefault();
    const chosen = this.chosenTimeFormat();
    if (!this.timeFormatDirty() || this.savingTimeFormat() || !isTimeFormat(chosen)) return;
    this.savingTimeFormat.set(true);
    this.timeFormatError.set(null);
    try {
      const saved = await this.api.setTimeFormat({ timeFormat: chosen });
      this.adoptTimeFormat(saved.timeFormat);
      this.timeFormatMarks.clear();
      // The writer's own screens follow at once; every other screen with the next read of the banner store, within a minute.
      this.times.adoptInstallation(saved.timeFormat);
      this.notifier.status($localize`:@@general.time-format.saved:Time format saved.`);
    } catch (e) {
      this.timeFormatError.set(asApiError(e));
    } finally {
      this.savingTimeFormat.set(false);
    }
  }

  private adoptTheme(setting: ThemeSetting): void {
    const theme = asTheme(setting.theme);
    if (!theme) return;
    this.storedTheme.set(theme);
    this.chosenTheme.set(theme);
    this.themeDeclared.set(setting.declared);
    this.themeManagedBy.set(setting.managedBy ?? null);
  }

  protected async saveTheme(event: Event): Promise<void> {
    event.preventDefault();
    const chosen = asTheme(this.chosenTheme());
    if (!this.themeDirty() || this.savingTheme() || this.themeDeclared() || !chosen) return;
    this.savingTheme.set(true);
    this.themeError.set(null);
    try {
      const saved = await this.api.setTheme({ theme: chosen });
      this.adoptTheme(saved);
      this.themeMarks.clear();
      // The writer's own screens follow at once; every other screen with the next read of the banner store, within a minute.
      this.themes.adoptInstallation(saved.theme);
      this.notifier.status($localize`:@@general.theme.saved:Theme saved.`);
    } catch (e) {
      this.themeError.set(asApiError(e));
    } finally {
      this.savingTheme.set(false);
    }
  }

  private adoptReleaseCheck(check: ReleaseCheck): void {
    this.storedReleaseCheck.set(check.enabled);
    this.chosenReleaseCheck.set(check.enabled);
    this.releaseCheckDeclared.set(check.declared);
  }

  protected async saveReleaseCheck(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.releaseCheckDirty() || this.savingReleaseCheck() || this.releaseCheckDeclared()) return;
    this.savingReleaseCheck.set(true);
    this.releaseCheckError.set(null);
    try {
      const saved = await this.api.setReleaseCheck({ enabled: this.chosenReleaseCheck() });
      this.adoptReleaseCheck(saved);
      this.releaseCheckMarks.clear();
      this.notifier.status(
        saved.enabled
          ? $localize`:@@general.release.saved-on:The check for newer versions is on.`
          : $localize`:@@general.release.saved-off:The check for newer versions is off.`,
      );
    } catch (e) {
      this.releaseCheckError.set(asApiError(e));
    } finally {
      this.savingReleaseCheck.set(false);
    }
  }

  private adoptContact(contact: UpstreamContact): void {
    this.storedContact.set(contact);
    this.contactAddress.set(contact.address);
  }

  protected async saveContact(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.contactDirty() || this.savingContact()) return;
    this.savingContact.set(true);
    this.contactError.set(null);
    try {
      const saved = await this.api.setUpstreamContact({ address: this.contactAddress().trim() });
      this.adoptContact(saved);
      this.contactMarks.clear();
      this.notifier.status(
        saved.address
          ? $localize`:@@general.contact.saved:Contact address saved.`
          : $localize`:@@general.contact.cleared:Contact address removed.`,
      );
    } catch (e) {
      this.contactError.set(asApiError(e));
    } finally {
      this.savingContact.set(false);
    }
  }

  private adoptBanner(b: BannerModel): void {
    this.stored.set(b);
    this.bannerEnabled.set(b.enabled);
    this.severity.set(b.severity ?? 'info');
    this.title.set(b.title ?? '');
    this.message.set(b.message ?? '');
  }

  private adoptMode(m: MaintenanceMode): void {
    this.storedMode.set(m);
    if (m.mode === 'read_only') this.modeOpen.set(true);
    this.readOnly.set(m.mode === 'read_only');
    this.modeMessage.set(m.message ?? '');
    this.cacheFill.set(m.cacheFill);
    this.retryAfter.set(String(m.retryAfterSeconds ?? 300));
  }


  protected setSeverity(value: string): void {
    this.severity.set(value as Severity);
  }

  protected async saveBanner(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.bannerDirty() || this.savingBanner()) return;
    this.savingBanner.set(true);
    this.bannerError.set(null);
    try {
      const saved = await this.api.setBanner({
        enabled: this.bannerEnabled(),
        severity: this.severity(),
        title: this.title().trim(),
        message: this.message().trim(),
      });
      this.adoptBanner(saved);
      this.bannerMarks.clear();
      this.notices.adopt(saved, null);
      this.notifier.status($localize`:@@general.banner.saved:Banner saved.`);
    } catch (e) {
      this.bannerError.set(asApiError(e));
    } finally {
      this.savingBanner.set(false);
    }
  }

  protected async saveMode(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.modeDirty() || this.savingMode()) return;
    if (this.readOnly() && this.storedMode()?.mode !== 'read_only' && !(await this.confirmSwitchOn())) return;
    this.savingMode.set(true);
    this.modeError.set(null);
    try {
      const saved = await this.api.setMaintenance(
        this.readOnly()
          ? {
              mode: 'read_only',
              message: this.modeMessage().trim(),
              cacheFill: this.cacheFill(),
              retryAfterSeconds: Number(this.retryAfter()),
            }
          : { mode: 'normal' },
      );
      this.adoptMode(saved);
      this.modeMarks.clear();
      this.notices.adopt(null, saved);
      this.notifier.status(
        saved.mode === 'read_only'
          ? $localize`:@@general.mode.saved-on:Read-only maintenance mode is on.`
          : $localize`:@@general.mode.saved-off:Read-only maintenance mode is off.`,
      );
    } catch (e) {
      this.modeError.set(asApiError(e));
    } finally {
      this.savingMode.set(false);
    }
  }

  private async confirmSwitchOn(): Promise<boolean> {
    const answer = await this.confirm.ask({
      agentForm: 'putSystemMaintenance',
      title: $localize`:@@general.mode.confirm-title:Switch to read-only maintenance mode?`,
      lines: [
        $localize`:@@general.mode.confirm-1:Every user's writes are refused with 503 until you switch the mode off again: publishing, pushing, deleting and every change of the configuration.`,
        $localize`:@@general.mode.confirm-2:Downloads, sign-in, creating and revoking tokens, and this switch keep working.`,
      ],
      confirmLabel: $localize`:@@general.mode.confirm:Switch on`,
    });
    return answer !== null;
  }
}
