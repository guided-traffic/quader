import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { ApiError, isApiError } from '../../../api/problem';
import { LoadedStorageSettings, StorageSettings, StorageSettingsApi } from '../../../api/storage-settings-api';
import { Notifier } from '../../../core/notifier';
import { SessionStore } from '../../../core/session-store';
import { TextField } from '../../../shared/access/fields';
import { ErrorNotice } from '../../../shared/error-notice';
import { noticeBeside } from '../../../shared/field-errors';
import { changedMembers, sectionDraft } from '../../../shared/section-draft';
import { Busy } from '../../../shared/ui/busy';
import { Checkbox } from '../../../shared/ui/checkbox';
import { Help } from '../../../shared/ui/help';
import { Loading } from '../../../shared/ui/loading';
import { AgentMark, AgentMarks, FillOutcome, lacks } from '../../../shared/agent-fill';
import { fillFields, flag, whole } from '../../../shared/agent-fill-map';

/** The longest retention the server takes (storage.md Q-STOR-749). */
export const MAX_RETENTION_DAYS = 365;

/** The section's fields. */
interface TrashFields {
  readonly enabled: boolean;
  readonly days: string;
}

/** The members of the trash's save that stand at a field of the form. */
export const TRASH_FIELDS: readonly string[] = ['/trash/retentionDays'];

/**
 * The section **Trash** of the storage settings (storage.md R-STOR-022, Q-STOR-749; api-and-ui.md R-UI-014): whether a deletion, an
 * overwrite and a cleanup rule's removal in a local repository go to its trash can, and the days an entry stays there, as values in their
 * fields (on, 14, until an administrator changes them). The section writes the storage settings' one document as the capacity section does:
 * the trash as entered and the capacity's levels as they were read, under the page's `ETag` (R-API-012), so that neither undoes the other.
 * A save needs a recent sign-in, across which the unsaved values are kept (R-API-007, R-UI-042).
 */
@Component({
  selector: 'quader-storage-trash',
  imports: [AgentMark, Busy, Checkbox, ErrorNotice, Help, Loading, TextField],
  styleUrls: ['../../../shared/access/access.scss'],
  template: `
    <div class="settings">
      <section class="open-section" aria-labelledby="trash-heading">
        <h2 id="trash-heading" tabindex="-1"
          ><span class="help-anchor" i18n="@@storage.trash.heading">Trash</span><quader-help [text]="help" [about]="heading"
        /></h2>
        @if (failure(); as f) {
          <quader-error-notice [error]="f" (retry)="retry.emit()" />
        } @else if (settings()) {
          <form data-agent-form="putStorageSettings" (submit)="save($event)" novalidate>
            @if (notice(); as e) {
              <quader-error-notice [error]="e" />
            }
            <quader-checkbox [checked]="enabled()" [disabled]="!canWrite()" (checkedChange)="enabled.set($event)" data-testid="trash-enabled">
              <ng-container i18n="@@storage.trash.enabled">Keep deletions in the trash can</ng-container>
            </quader-checkbox>
            <quader-agent-mark [on]="marks.has('trash.enabled')" />
            <quader-text-field
              [label]="daysLabel"
              [help]="daysHelp"
              width="number"
              type="number"
              name="trash-days"
              [value]="days()"
              (valueChange)="days.set($event)"
              [readonly]="!canWrite()"
              [error]="localDays()"
              [refusal]="saveFailure()"
              pointer="/trash/retentionDays"
            />
            <quader-agent-mark [on]="marks.has('trash.retentionDays')" />
            @if (canWrite()) {
              <div class="row-actions">
                <button class="btn btn-confirm" type="submit" [disabled]="busy() || !dirty()" [quaderBusy]="busy()">
                  <ng-container i18n="@@storage.trash.save">Save changes</ng-container>
                  <span class="visually-hidden" i18n="@@storage.trash.save-for"> (trash)</span>
                </button>
              </div>
            }
          </form>
        } @else {
          <quader-loading i18n="@@storage.trash.loading">Loading the trash settings.</quader-loading>
        }
      </section>
    </div>
  `,
  styles: `
    quader-checkbox {
      margin-block-end: var(--quader-space-3);
    }
  `,
})
export class TrashSection {
  private readonly api = inject(StorageSettingsApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);

  /** The settings as the page read them; null while they load. */
  readonly settings = input<StorageSettings | null>(null);
  /** The ETag the page read them with: a save sends it as If-Match (R-API-012). */
  readonly etag = input('');
  /** The page's failure to read it. */
  readonly failure = input<ApiError | null>(null);
  /** The settings after a save with their new ETag: the page keeps them, and the capacity section saves under the new tag. */
  readonly saved = output<LoadedStorageSettings>();
  /** The section's Retry of a failed read. */
  readonly retry = output<void>();

  protected readonly heading = $localize`:@@storage.trash.heading:Trash`;
  protected readonly help = $localize`:@@storage.trash.help:A deletion in a local repository goes to its trash can, where whoever may publish there restores it. A remote's cache is never kept.`;
  protected readonly daysLabel = $localize`:@@storage.trash.days:Keep for (days)`;
  protected readonly daysHelp = $localize`:@@storage.trash.days.help:After these days the next cleanup removes a deletion for good; at 0 the next cleanup removes it. A change applies to what the trash can holds already.`;

  protected readonly canWrite = computed(() => this.session.has('settings:write'));
  protected readonly enabled = signal(true);
  protected readonly days = signal('');
  protected readonly busy = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);
  protected readonly dirty = computed(() => {
    const t = this.settings()?.trash;
    return !!t && (this.enabled() !== t.enabled || this.days().trim() !== String(t.retentionDays));
  });
  /** A refusal of the days stands at their field (by its pointer, until the days change), so no notice beside it. */
  protected readonly notice = computed(() => noticeBeside(this.saveFailure(), TRASH_FIELDS));
  protected readonly localDays = computed(() => (retention(this.days()) === null ? range() : null));

  /** The fields the assistant filled (R-AGENT-014); they go with the save. */
  readonly marks = new AgentMarks();

  /** The assistant's fill of the trash can, by the members of `putStorageSettings`; the page's hook hands them here. */
  agentFill(given: Readonly<Record<string, unknown>>): FillOutcome {
    return fillFields(given, {
      form: 'putStorageSettings',
      fields: { 'trash.enabled': flag(this.enabled), 'trash.retentionDays': whole(this.days, 0, MAX_RETENTION_DAYS) },
      marks: this.marks,
      closed: () => {
        if (!this.canWrite()) return lacks('settings:write');
        return this.settings() ? null : 'The section has not read the trash settings yet.';
      },
    });
  }

  /** The trash can as entered, as the request names it. */
  agentValues(): Readonly<Record<string, unknown>> {
    return { enabled: this.enabled(), retentionDays: retention(this.days()) };
  }

  constructor() {
    let kept = sectionDraft<Partial<TrashFields>>('trash', () => {
      const t = this.settings()?.trash;
      return t ? changedMembers<TrashFields>({ enabled: t.enabled, days: String(t.retentionDays) }, { enabled: this.enabled(), days: this.days().trim() }) : null;
    });
    // The fields take the stored values when they change: the page reads the document again while it is seen (R-UI-213), and a read
    // that brings the same values leaves what the administrator is typing.
    let shown: string | null = null;
    effect(() => {
      const t = this.settings()?.trash;
      if (!t || `${t.enabled}/${t.retentionDays}` === shown) return;
      shown = `${t.enabled}/${t.retentionDays}`;
      untracked(() => {
        this.enabled.set(kept?.enabled ?? t.enabled);
        this.days.set(kept?.days ?? String(t.retentionDays));
        kept = null;
      });
    });
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    const current = this.settings();
    const retentionDays = retention(this.days());
    if (!current || retentionDays === null) return;
    this.busy.set(true);
    try {
      // The whole document goes back (R-API-012): the trash as entered, the capacity's levels as they were read.
      const capacity = { warnPercent: current.capacity.warnPercent, limitPercent: current.capacity.limitPercent };
      const s = await this.api.put({ capacity, trash: { enabled: this.enabled(), retentionDays } }, this.etag());
      this.saved.emit(s);
      this.saveFailure.set(null);
      this.marks.clear();
      this.notifier.status($localize`:@@storage.trash.saved:The trash settings are saved.`);
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.saveFailure.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}

/** A retention as typed: a whole number of days from 0 to 365, else null. */
function retention(text: string): number | null {
  const n = Number(text.trim());
  return text.trim() !== '' && Number.isInteger(n) && n >= 0 && n <= MAX_RETENTION_DAYS ? n : null;
}

function range(): string {
  return $localize`:@@storage.trash.range:Enter a whole number of days from 0 to 365.`;
}
