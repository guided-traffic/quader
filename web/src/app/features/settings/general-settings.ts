import { personName } from '../../shared/person-name';
import { Component, computed, inject, signal } from '@angular/core';
import { ApiError } from '../../api/problem';
import {
  Banner as BannerModel,
  MaintenanceMode,
  SystemApi,
  SystemInfo,
} from '../../api/system-api';
import { BannerStore } from '../../core/banner-store';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Needs } from '../../shared/access/needs';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { parseBannerText } from '../../shared/banner-text';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { fieldErrorAt } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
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
import { PageHeader } from '../../shared/ui/page-header';
import { Busy } from '../../shared/ui/busy';
import { TimePipe } from '../../shared/time-pipe';
import { timeFormatLabel, timeFormatOptions } from '../../shared/time-format-options';
import { TimeFormat, isTimeFormat } from '../../shared/time-format';
import { TimeFormatStore } from '../../core/time-format-store';

type Severity = 'info' | 'warning' | 'critical';

/** The longest messages the API accepts (R-OPS-025, R-OPS-024); the fields show them as hints. */
const MESSAGE_MAX = 2000;
const MAINTENANCE_MESSAGE_MAX = 500;

/**
 * General settings (R-UI-033): the public base URL and where it comes from (read only, `GET /api/v1/system/info`), the installation's
 * default project visibility, its restricted visibility levels and what is public now (R-UI-053, R-UI-140,
 * `/api/v1/settings/visibility`), the system banner
 * (R-OPS-025), the default form of a time (R-UI-251, `/api/v1/system/time-format`) and the read-only maintenance mode (R-OPS-024). The banner and the mode are two documents with a save each, so a
 * change of one never carries an unsaved edit of the other. Switching the mode on asks first, because it refuses every write of every
 * user until it is switched off. After a save the notice shows on this screen at once; on every other screen it appears with the
 * next read of the banner store, within a minute (R-UI-033).
 */
@Component({
  selector: 'quader-general-settings',
  imports: [Busy,
    PageHeader,
    TimePipe,
    Checkbox,
    ErrorNotice,
    Needs,
    RouterLink,
    SelectField,
    Disclosure,
    TextField,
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

  protected readonly info = signal<SystemInfo | null>(null);
  protected readonly stored = signal<BannerModel | null>(null);
  protected readonly storedMode = signal<MaintenanceMode | null>(null);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly bannerError = signal<ApiError | null>(null);
  protected readonly modeError = signal<ApiError | null>(null);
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

  constructor() {
    void this.load();
  }

  /** Reads the page; its notice's Retry reads it again, the visibility with it, and the failure stays until the answer (R-UI-216). */
  protected async load(): Promise<void> {
    try {
      const [info, banner, mode, times] = await Promise.all([
        this.api.info(),
        this.api.banner(),
        this.api.maintenance(),
        this.api.timeFormat(),
      ]);
      this.loadError.set(null);
      this.info.set(info);
      this.adoptBanner(banner);
      this.adoptMode(mode);
      this.adoptTimeFormat(times.timeFormat);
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
    this.defaultLevel.set(v.settings.defaultLevel);
    this.restricted.set(v.settings.restrictedLevels);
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
      // The writer's own screens follow at once; every other screen with the next read of the banner store, within a minute.
      this.times.adoptInstallation(saved.timeFormat);
      this.notifier.status($localize`:@@general.time-format.saved:Time format saved.`);
    } catch (e) {
      this.timeFormatError.set(asApiError(e));
    } finally {
      this.savingTimeFormat.set(false);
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

  protected bannerFieldError(pointer: string): string | null {
    return fieldErrorAt(this.bannerError(), pointer);
  }

  protected modeFieldError(pointer: string): string | null {
    return fieldErrorAt(this.modeError(), pointer);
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
