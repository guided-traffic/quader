import { DOCUMENT } from '@angular/common';
import { Component, DestroyRef, LOCALE_ID, WritableSignal, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Disclosure } from '../../shared/ui/disclosure';
import {
  AuthSettings as AuthSettingsModel,
  AuthSettingsApi,
  AuthSettingsPatch,
  AuthSettingsStatus,
  LoadedAuthSettings,
} from '../../api/auth-settings-api';
import { LIVE_IDLE_MS, live } from '../../core/live-refresh';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { fromDays, formatDuration, toDays } from '../../shared/access/duration';
import { DraftStore } from '../../shared/drafts';
import { TextField } from '../../shared/access/fields';
import { fieldErrorAt } from '../../shared/field-errors';
import { Needs } from '../../shared/access/needs';
import { asApiError } from '../../shared/paged-resource';
import { ConflictFields, ConflictResolver } from '../../shared/conflict-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { PageHeader } from '../../shared/ui/page-header';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';
import { Help } from '../../shared/ui/help';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { TimePipe } from '../../shared/time-pipe';
import { ScimSection } from './scim-section';
import { IdentityApi } from '../../api/identity-api';
import { AgentMark, lacks } from '../../shared/agent-fill';
import { FillField, UNITS, agentFill, converted } from '../../shared/agent-fill-map';

/** The states of the break-glass password in which every local sign-in on the answering replica is refused (R-AUTH-040). */
const refusesBreakGlass: ReadonlySet<string> = new Set(['not_configured', 'unusable', 'superseded']);

/** The editable form content in one object, for the draft and the conflict dialog. */
interface Form {
  patDefault: string;
  patMax: string;
  satDefault: string;
  satMax: string;
  expiryNotice: string;
}

/**
 * Authentication settings (R-UI-031, R-AUTH-040): the runtime values (token lifetimes per type and the expiry notice, a section
 * open from the start) bounded by the ceilings of the installation's configuration, which are shown next to them, SCIM provisioning
 * in a section of its own (`<quader-scim-section>`, R-AUTH-039), and the read-only status of providers, break-glass (its lockout with
 * **Unlock** for an administrator, R-UI-032; its declared security keys and their relying party ID, R-AUTH-048), sessions and client
 * switches in a section. What belongs to the identity provider (multi-factor authentication, password rules) is said, not offered. The save sends a merge patch of the
 * changed members with `If-Match`; a 412 opens the conflict dialog; recent authentication applies (the draft survives the sign-in).
 *
 * The status is live (R-UI-213, Q-UI-1800): it is read again every `LIVE_IDLE_MS` while the page is seen, and at once after a SCIM token
 * was issued, and only the status follows the read: the fields, the stored values and the `ETag` a save sends stay those the person
 * loaded, so a read never undoes a change being typed nor hides another administrator's save from the conflict dialog.
 */
@Component({
  selector: 'quader-auth-settings',
  imports: [AgentMark, Loading, Busy, PageHeader, ErrorNotice, Needs, Disclosure, TextField, Help, DataTable, RouterLink, TimePipe, ScimSection],
  templateUrl: './auth-settings.html',
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .settings {
      max-inline-size: var(--quader-settings-measure);
    }
    form {
      padding-block-end: var(--quader-space-5);
    }
    .security-keys {
      display: block;
      margin-block-end: var(--quader-space-3);
    }
    .credential {
      overflow-wrap: anywhere;
    }
    .lock-state {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1) var(--quader-space-2);
    }
  `,
})
export class AuthSettings {
  private readonly api = inject(AuthSettingsApi);
  private readonly identity = inject(IdentityApi);
  private readonly conflicts = inject(ConflictResolver);
  private readonly notifier = inject(Notifier);
  private readonly drafts = inject(DraftStore);
  private readonly locale = inject(LOCALE_ID);
  protected readonly session = inject(SessionStore);

  protected readonly loaded = signal<LoadedAuthSettings | null>(null);
  protected readonly loadError = signal<ApiError | null>(null);
  protected readonly saveError = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  /** **Unlock** of the local administrator was sent and its answer is open (R-UI-032). */
  protected readonly unlocking = signal(false);

  protected readonly patDefault = signal('');
  protected readonly patMax = signal('');
  protected readonly satDefault = signal('');
  protected readonly satMax = signal('');
  protected readonly expiryNotice = signal('');

  /** The help of a replica that holds a replaced break-glass password (R-AUTH-014, Q-AUTH-610): what to do about it. */
  protected readonly supersededName = $localize`:@@auth-settings.break-glass-superseded-name:Replaced password of the local administrator`;
  protected readonly supersededHelp = $localize`:@@auth-settings.break-glass-superseded-note:Kubernetes brings a rotated Secret to each pod within about two minutes. If this stays, restart the pod of this replica.`;

  /** The local administrator's declared keys (R-AUTH-048): read-only, from the Helm configuration. */
  protected readonly keysCaption = $localize`:@@auth-settings.keys-caption:Security keys of the local administrator`;
  protected readonly keyColumns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@auth-settings.key-name:Name` },
    { id: 'algorithm', label: $localize`:@@auth-settings.key-algorithm:Algorithm` },
    { id: 'credential', label: $localize`:@@auth-settings.key-credential:Credential ID`, prefer: true },
  ];
  protected readonly rpIdName = $localize`:@@auth-settings.rp-id-name:Relying party ID`;
  protected readonly rpIdHelp = $localize`:@@auth-settings.rp-id-help:The host of config.server.base_url. A key signs in at this host and the hosts below it only, so register it there.`;
  /** The host this page is open at: a key registered or used elsewhere than under the relying party ID does not sign in. */
  protected readonly host = inject(DOCUMENT).location.hostname;

  protected readonly canWrite = computed(() => this.session.has('settings:write'));
  protected readonly settings = computed<AuthSettingsModel | null>(() => this.loaded()?.settings ?? null);
  /** The read-only status as read last: the load's, then each live read's (R-UI-213). */
  protected readonly status = signal<AuthSettingsStatus | null>(null);
  /** Reads the status again while the page is seen; `now()` after a SCIM token was issued. */
  protected readonly liveStatus = live({ reload: () => this.refreshStatus(), every: () => (this.loaded() ? LIVE_IDLE_MS : null) });
  /** The token lifetimes are the page's settings, so their section is open from the start. */
  protected readonly tokensOpen = signal(true);
  /**
   * The status section opens by itself while the break-glass account cannot sign in on the replica that answered (a password that
   * is missing, not usable or replaced), so that the cause is seen at once; otherwise it stays as the person leaves it. The same
   * rule as the maintenance section of the general settings.
   */
  protected readonly statusOpen = signal(false);
  protected readonly dirty = computed(() => {
    const s = this.settings();
    return s !== null && Object.keys(this.diff(s)).length > 0;
  });

  /**
   * The assistant fills the token lifetimes in seconds, as the merge patch names them; the fields hold days (R-AGENT-011, R-AGENT-014).
   * Each lifetime from 60 seconds to its ceiling from the Helm configuration; the marks go with the save.
   */
  protected readonly marks = agentFill(
    'updateAuthSettings',
    {
      'tokens.pat.defaultTTLSeconds': this.lifetime(this.patDefault, (c) => c.pat.defaultTTLSeconds),
      'tokens.pat.maxTTLSeconds': this.lifetime(this.patMax, (c) => c.pat.maxTTLSeconds),
      'tokens.sat.defaultTTLSeconds': this.lifetime(this.satDefault, (c) => c.sat.defaultTTLSeconds),
      'tokens.sat.maxTTLSeconds': this.lifetime(this.satMax, (c) => c.sat.maxTTLSeconds),
      'tokens.expiryNoticeSeconds': this.lifetime(this.expiryNotice, (c) => c.expiryNoticeSeconds),
    },
    {
      values: () => {
        const f = this.form();
        const seconds = (days: string): number | null => (Number.isNaN(fromDays(days)) ? null : fromDays(days));
        return {
          tokens: {
            pat: { defaultTTLSeconds: seconds(f.patDefault), maxTTLSeconds: seconds(f.patMax) },
            sat: { defaultTTLSeconds: seconds(f.satDefault), maxTTLSeconds: seconds(f.satMax) },
            expiryNoticeSeconds: seconds(f.expiryNotice),
          },
        };
      },
      closed: () => (this.canWrite() ? null : lacks('settings:write')),
    },
  );

  constructor() {
    this.drafts.track(() => (this.dirty() ? this.form() : null), inject(DestroyRef));
    void this.load();
  }

  private lifetime(signal: WritableSignal<string>, ceiling: (c: AuthSettingsModel['ceilings']['tokens']) => number): FillField {
    const top = (): number => {
      const c = this.settings()?.ceilings.tokens;
      return c ? ceiling(c) : 0;
    };
    return converted(signal, UNITS.days, 60, top, { open: () => this.tokensOpen.set(true) });
  }

  protected async load(): Promise<void> {
    try {
      const loaded = await this.api.load();
      this.loadError.set(null);
      this.adopt(loaded);
      const draft = this.drafts.take<Form>();
      if (draft) {
        this.apply(draft);
        this.notifier.status($localize`:@@auth-settings.draft:Your entries were restored. Save them again.`);
      }
    } catch (e) {
      this.loadError.set(asApiError(e));
    }
  }

  private formOf(s: AuthSettingsModel): Form {
    return {
      patDefault: toDays(s.tokens.pat.defaultTTLSeconds),
      patMax: toDays(s.tokens.pat.maxTTLSeconds),
      satDefault: toDays(s.tokens.sat.defaultTTLSeconds),
      satMax: toDays(s.tokens.sat.maxTTLSeconds),
      expiryNotice: toDays(s.tokens.expiryNoticeSeconds),
    };
  }

  /** Takes the stored document and its ETag; the fields follow it. */
  private adopt(loaded: LoadedAuthSettings): void {
    this.marks.clear();
    this.loaded.set(loaded);
    this.takeStatus(loaded.settings.status);
    this.apply(this.formOf(loaded.settings));
  }

  /** A live read: the status alone follows it (see the class). A failure is thrown, so that the next read waits longer. */
  private async refreshStatus(): Promise<void> {
    this.takeStatus((await this.api.load()).settings.status);
  }

  private takeStatus(status: AuthSettingsStatus): void {
    this.status.set(status);
    // A locked account cannot sign in either (R-UI-032): the section opens with its Unlock.
    if (refusesBreakGlass.has(status.breakGlass.passwordStatus) || status.breakGlass.lockedUntil) this.statusOpen.set(true);
  }

  /** Ends the lockout of the local administrator on every replica (R-AUTH-038, R-UI-032), then reads the status again. */
  protected async unlock(username: string): Promise<void> {
    this.unlocking.set(true);
    try {
      await this.identity.unlockUser(username);
      this.notifier.status($localize`:@@auth-settings.unlocked:The local administrator is unlocked.`);
      await this.refreshStatus();
    } catch (e) {
      this.saveError.set(asApiError(e));
    } finally {
      this.unlocking.set(false);
    }
  }

  private apply(f: Form): void {
    this.patDefault.set(f.patDefault);
    this.patMax.set(f.patMax);
    this.satDefault.set(f.satDefault);
    this.satMax.set(f.satMax);
    this.expiryNotice.set(f.expiryNotice);
  }

  private form(): Form {
    return {
      patDefault: this.patDefault(),
      patMax: this.patMax(),
      satDefault: this.satDefault(),
      satMax: this.satMax(),
      expiryNotice: this.expiryNotice(),
    };
  }

  /** The merge patch: only the members that differ from what was loaded. */
  private diff(s: AuthSettingsModel): AuthSettingsPatch {
    const f = this.form();
    const patch: {
      tokens?: {
        pat?: { defaultTTLSeconds?: number; maxTTLSeconds?: number };
        sat?: { defaultTTLSeconds?: number; maxTTLSeconds?: number };
        expiryNoticeSeconds?: number;
      };
    } = {};
    const tokens: NonNullable<typeof patch.tokens> = {};
    const lifetimes = (
      kind: 'pat' | 'sat',
      def: string,
      max: string,
    ): { defaultTTLSeconds?: number; maxTTLSeconds?: number } | null => {
      const out: { defaultTTLSeconds?: number; maxTTLSeconds?: number } = {};
      const d = fromDays(def);
      const m = fromDays(max);
      if (!Number.isNaN(d) && d !== s.tokens[kind].defaultTTLSeconds) out.defaultTTLSeconds = d;
      if (!Number.isNaN(m) && m !== s.tokens[kind].maxTTLSeconds) out.maxTTLSeconds = m;
      return Object.keys(out).length > 0 ? out : null;
    };
    const pat = lifetimes('pat', f.patDefault, f.patMax);
    const sat = lifetimes('sat', f.satDefault, f.satMax);
    if (pat) tokens.pat = pat;
    if (sat) tokens.sat = sat;
    const notice = fromDays(f.expiryNotice);
    if (!Number.isNaN(notice) && notice !== s.tokens.expiryNoticeSeconds) tokens.expiryNoticeSeconds = notice;
    if (Object.keys(tokens).length > 0) patch.tokens = tokens;
    return patch;
  }

  /** Whether a key answers at the host this page is open at: the relying party ID itself or a host below it (R-AUTH-048). */
  protected answersHere(rpId: string): boolean {
    const host = this.host.toLowerCase();
    const rp = rpId.toLowerCase();
    return host === rp || host.endsWith(`.${rp}`);
  }

  protected duration(seconds: number): string {
    return formatDuration(seconds, this.locale);
  }

  /** "Configured value: 90 days": the YAML value the runtime value is bound by (R-AUTH-040). */
  protected ceilingHint(seconds: number): string {
    return $localize`:@@auth-settings.ceiling:Ceiling from the Helm configuration: ${this.duration(seconds)}:duration:`;
  }

  /** A lifetime's bounds in days and hours, as the field takes it, not in the seconds the API counts (R-UI-044). */
  protected fieldError(pointer: string): string | null {
    const p = this.saveError()?.fieldErrors.get(pointer);
    if (p?.code === 'out_of_range' && p.unit === 'seconds' && p.min !== undefined && p.max !== undefined) {
      return $localize`:@@auth-settings.lifetime-bounds:Enter a lifetime from ${this.duration(p.min)}:min: to ${this.duration(p.max)}:max:.`;
    }
    return fieldErrorAt(this.saveError(), pointer);
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    const current = this.loaded();
    if (!current) return;
    const patch = this.diff(current.settings);
    if (Object.keys(patch).length === 0) return;
    this.busy.set(true);
    this.saveError.set(null);
    try {
      this.adopt(await this.api.patch(patch, current.etag));
      this.notifier.status($localize`:@@auth-settings.saved:Settings saved.`);
    } catch (e) {
      const error = asApiError(e);
      if (error.status === 412) await this.resolveConflict(patch);
      else {
        this.saveError.set(error);
        if (error.code === 'reauthentication_required') this.drafts.keep(this.form());
      }
    } finally {
      this.busy.set(false);
    }
  }

  /** The page's labels of the form's fields for the conflict dialog (R-UI-042, Q-UI-1210); a lifetime is named with its heading. */
  private conflictFields(): ConflictFields {
    const pat = $localize`:@@auth-settings.pat:Personal tokens`;
    const sat = $localize`:@@auth-settings.sat:Service account tokens`;
    const byDefault = $localize`:@@auth-settings.pat-default:Default lifetime (days)`;
    const most = $localize`:@@auth-settings.pat-max:Maximum lifetime (days)`;
    return {
      '/patDefault': `${pat} · ${byDefault}`,
      '/patMax': `${pat} · ${most}`,
      '/satDefault': `${sat} · ${$localize`:@@auth-settings.sat-default:Default lifetime (days)`}`,
      '/satMax': `${sat} · ${$localize`:@@auth-settings.sat-max:Maximum lifetime (days)`}`,
      '/expiryNotice': $localize`:@@auth-settings.notice-lead:Notify this many days before a token expires`,
    };
  }

  /** 412: their stored values against mine; "Overwrite" sends my patch with the ETag read now. */
  private async resolveConflict(patch: AuthSettingsPatch): Promise<void> {
    const theirs = await this.api.load();
    const decision = await this.conflicts.resolve({
      mine: { ...this.form() },
      theirs: { ...this.formOf(theirs.settings) },
      fields: this.conflictFields(),
    });
    if (decision === 'overwrite') {
      try {
        this.adopt(await this.api.patch(patch, theirs.etag));
        this.notifier.status($localize`:@@auth-settings.saved:Settings saved.`);
      } catch (e) {
        this.saveError.set(asApiError(e));
      }
    } else {
      this.adopt(theirs);
    }
  }
}
