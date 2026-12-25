import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { ApiError, isApiError } from '../../../api/problem';
import { StorageConnection } from '../../../api/storage-api';
import { LoadedStorageSettings, StorageSettings, StorageSettingsApi } from '../../../api/storage-settings-api';
import { Notifier } from '../../../core/notifier';
import { SessionStore } from '../../../core/session-store';
import { TextField } from '../../../shared/access/fields';
import { ErrorNotice } from '../../../shared/error-notice';
import { changedMembers, sectionDraft } from '../../../shared/section-draft';
import { Busy } from '../../../shared/ui/busy';
import { Help } from '../../../shared/ui/help';
import { Loading } from '../../../shared/ui/loading';
import { formatSize } from '../../packages/format-size';
import { StorageMeter } from './storage-meter';
import { capacityTone, percentOf, shownConnections } from './storage-model';
import { AgentMark, AgentMarks, FillOutcome, lacks } from '../../../shared/agent-fill';
import { fillFields, guarded, whole } from '../../../shared/agent-fill-map';

/** The section's two fields. */
interface LevelFields {
  readonly warn: string;
  readonly limit: string;
}

/**
 * The section **Capacity** of the storage settings (storage.md R-STOR-029, the plan's P7 and P8 of #68): the stored bytes against the
 * capacity the connections state in the Helm values (the smallest of the connections without drain counts), each connection's
 * statement, and the guard's two levels: **Warn at** and **Refuse uploads at**, in percent, as values in their fields (80 and 95 until
 * an administrator changes them). A level the Helm configuration declares is read only with where it is set (the values file rules
 * what it declares). Without a stated capacity nothing is guarded; the levels can still be set.
 * A save needs a recent sign-in, across which the unsaved levels are kept (R-API-007, R-UI-042).
 */
@Component({
  selector: 'quader-storage-capacity',
  imports: [AgentMark, TextField, ErrorNotice, Busy, Help, Loading, StorageMeter],
  styleUrls: ['../../../shared/access/access.scss', './storage-capacity.scss'],
  template: `
    <div class="settings">
      <section class="open-section" aria-labelledby="capacity-heading">
        <h2 id="capacity-heading" tabindex="-1"
          ><span class="help-anchor" i18n="@@storage.capacity.heading">Capacity</span><quader-help [text]="help" [about]="heading"
        /></h2>
        @if (failure(); as f) {
          <quader-error-notice [error]="f" (retry)="retry.emit()" />
        } @else if (settings(); as s) {
          @let c = s.capacity;
          @let used = c.usedBytes ?? 0;
          @if (c.capacityBytes; as cap) {
            <p class="use" data-testid="capacity-use">
              <quader-storage-meter [ratio]="used / cap" [tone]="tone()" [label]="useLabel()" />
              <span class="figure" i18n="@@storage.capacity.use">{{ size(used) }} of {{ size(cap) }}</span>
              <span class="muted">{{ percent(used / cap) }}&nbsp;%</span>
              @if (c.state === 'limit') {
                <span class="bad"
                  ><span class="material-icons" aria-hidden="true">error</span
                  ><ng-container i18n="@@storage.capacity.state.limit">Uploads refused</ng-container></span
                >
              } @else if (c.state === 'warning') {
                <span class="warn"
                  ><span class="material-icons" aria-hidden="true">warning</span
                  ><ng-container i18n="@@storage.capacity.state.warning">Nearly full</ng-container></span
                >
              }
            </p>
          } @else {
            <p class="muted" data-testid="capacity-none" i18n="@@storage.capacity.none">No connection states a capacity, so nothing is guarded.</p>
          }
          @if (stated().length > 0) {
            <dl class="stated">
              @for (cn of stated(); track cn.id) {
                <dt translate="no">{{ cn.id }}</dt>
                <dd>
                  @if (cn.capacityBytes !== null) {
                    {{ size(cn.capacityBytes) }}
                  } @else {
                    <span class="muted" i18n="@@storage.capacity.not-stated">not stated</span>
                  }
                </dd>
              }
            </dl>
          }
          <form data-agent-form="putStorageSettings" (submit)="save($event)" novalidate>
            @if (saveFailure(); as e) {
              @if (!levelsRefused()) {
                <quader-error-notice [error]="e" />
              }
            }
            <!-- A level and its mark share a box, so the mark's line stands right under its field (R-AGENT-014). -->
            <div class="levels">
              <div>
                <quader-text-field
                  [label]="warnLabel"
                  [help]="warnHelp"
                  width="number"
                  type="number"
                  name="capacity-warn"
                  [value]="warn()"
                  (valueChange)="warn.set($event)"
                  [readonly]="!canWrite()"
                  [unavailable]="c.declared?.warnPercent ? warnDeclared : ''"
                  [error]="localWarn()"
                  [refusal]="saveFailure()"
                  pointer="/capacity/warnPercent"
                />
                <quader-agent-mark [on]="marks.has('capacity.warnPercent')" />
              </div>
              <div>
                <quader-text-field
                  [label]="limitLabel"
                  [help]="limitHelp"
                  width="number"
                  type="number"
                  name="capacity-limit"
                  [value]="limit()"
                  (valueChange)="limit.set($event)"
                  [readonly]="!canWrite()"
                  [unavailable]="c.declared?.limitPercent ? limitDeclared : ''"
                  [error]="localLimit()"
                  [refusal]="saveFailure()"
                  pointer="/capacity/limitPercent"
                />
                <quader-agent-mark [on]="marks.has('capacity.limitPercent')" />
              </div>
            </div>
            @if (canWrite() && !(c.declared?.warnPercent && c.declared.limitPercent)) {
              <div class="row-actions">
                <button class="btn btn-confirm" type="submit" [disabled]="busy() || !dirty()" [quaderBusy]="busy()">
                  <ng-container i18n="@@storage.capacity.save">Save changes</ng-container>
                  <span class="visually-hidden" i18n="@@storage.capacity.save-for"> (capacity)</span>
                </button>
              </div>
            }
          </form>
        } @else {
          <quader-loading i18n="@@storage.capacity.loading">Loading the capacity.</quader-loading>
        }
      </section>
    </div>
  `,
})
export class CapacitySection {
  private readonly api = inject(StorageSettingsApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);

  /** The settings as the page read them; null while they load. */
  readonly settings = input<StorageSettings | null>(null);
  /** The ETag the page read them with: a save sends it as If-Match (R-API-012). */
  readonly etag = input('');
  /** The page's failure to read it. */
  readonly failure = input<ApiError | null>(null);
  /** The connections, for each one's statement. */
  readonly connections = input<readonly StorageConnection[] | null>(null);
  /** The settings after a save with their new ETag: the page keeps them. */
  readonly saved = output<LoadedStorageSettings>();
  /** The section's Retry of a failed read. */
  readonly retry = output<void>();

  protected readonly size = formatSize;
  protected readonly percent = percentOf;
  protected readonly heading = $localize`:@@storage.capacity.heading:Capacity`;
  protected readonly help = $localize`:@@storage.capacity.help:Each connection's capacity is set in the Helm configuration; the smallest of the connections without drain counts.`;
  protected readonly warnLabel = $localize`:@@storage.capacity.warn:Warn at (%)`;
  protected readonly warnHelp = $localize`:@@storage.capacity.warn.help:From this share administrators see a notice, and mirrors, syncs and bulk downloads add nothing.`;
  protected readonly limitLabel = $localize`:@@storage.capacity.limit:Refuse uploads at (%)`;
  protected readonly limitHelp = $localize`:@@storage.capacity.limit.help:From this share every upload and every new download into a cache is refused. What is stored stays readable.`;
  protected readonly warnDeclared = $localize`:@@storage.capacity.warn.declared:Set in the Helm configuration (config.storage.capacity.warn_percent).`;
  protected readonly limitDeclared = $localize`:@@storage.capacity.limit.declared:Set in the Helm configuration (config.storage.capacity.limit_percent).`;

  protected readonly canWrite = computed(() => this.session.has('settings:write'));
  /** Every connection that holds or takes content, with its statement. */
  protected readonly stated = computed(() => shownConnections(this.connections() ?? []).filter((c) => c.state !== 'retired'));
  protected readonly tone = computed(() => capacityTone(this.settings()?.capacity.state));
  protected readonly useLabel = computed(() => $localize`:@@storage.capacity.use-label:Stored bytes of the capacity`);

  protected readonly warn = signal('');
  protected readonly limit = signal('');
  protected readonly busy = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);
  protected readonly dirty = computed(() => {
    const c = this.settings()?.capacity;
    return !!c && (this.warn().trim() !== String(c.warnPercent) || this.limit().trim() !== String(c.limitPercent));
  });
  /** The save refused a level: its problem stands at its field (by its pointer, until the value changes), so no notice beside it. */
  protected readonly levelsRefused = computed(() => {
    const refused = this.saveFailure()?.refusedFields;
    return !!refused && (refused.has('/capacity/warnPercent') || refused.has('/capacity/limitPercent'));
  });
  protected readonly localWarn = computed(() => {
    const w = level(this.warn());
    if (w === null) return range();
    const l = level(this.limit());
    return l !== null && w >= l ? $localize`:@@storage.capacity.order:Warn below the share at which uploads are refused.` : null;
  });
  protected readonly localLimit = computed(() => (level(this.limit()) === null ? range() : null));

  /** The levels the assistant filled (R-AGENT-014); they go with the save. */
  readonly marks = new AgentMarks();

  /** The assistant's fill of the two levels, by the members of `putStorageSettings`; the page's hook hands them here. */
  agentFill(given: Readonly<Record<string, unknown>>): FillOutcome {
    const declared = (level: 'warnPercent' | 'limitPercent') => (): string | null =>
      this.settings()?.capacity?.declared?.[level] ? 'The Helm configuration sets this level, so the page does not offer it.' : null;
    return fillFields(given, {
      form: 'putStorageSettings',
      fields: {
        'capacity.warnPercent': guarded(whole(this.warn, 1, 99), declared('warnPercent')),
        'capacity.limitPercent': guarded(whole(this.limit, 1, 100), declared('limitPercent')),
      },
      marks: this.marks,
      closed: () => {
        if (!this.canWrite()) return lacks('settings:write');
        return this.settings()?.capacity ? null : 'The section has not read the levels yet.';
      },
      missing: (member) =>
        ['capacity.capacityBytes', 'capacity.usedBytes', 'capacity.state', 'capacity.declared'].some((m) => member.startsWith(m))
          ? `${member} is what the installation reports, which the page shows and no field sets.`
          : null,
    });
  }

  /** The levels as typed, as the request names them. */
  agentValues(): Readonly<Record<string, unknown>> {
    return { warnPercent: level(this.warn()), limitPercent: level(this.limit()) };
  }

  constructor() {
    let kept = sectionDraft<Partial<LevelFields>>('capacity', () => {
      const c = this.settings()?.capacity;
      return c
        ? changedMembers<LevelFields>({ warn: String(c.warnPercent), limit: String(c.limitPercent) }, { warn: this.warn().trim(), limit: this.limit().trim() })
        : null;
    });
    // The fields take the stored levels when they change, as the trash section's do: the page reads the document again while it is
    // seen (R-UI-213) and after the trash section's save, and a read that brings the same levels leaves what the administrator types.
    let shown: string | null = null;
    effect(() => {
      const c = this.settings()?.capacity;
      if (!c || `${c.warnPercent}/${c.limitPercent}` === shown) return;
      shown = `${c.warnPercent}/${c.limitPercent}`;
      untracked(() => {
        this.warn.set(kept?.warn ?? String(c.warnPercent));
        this.limit.set(kept?.limit ?? String(c.limitPercent));
        kept = null;
      });
    });
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    const current = this.settings();
    if (!current || this.localWarn() || this.localLimit()) return;
    this.busy.set(true);
    try {
      // The whole document goes back (R-API-012): the levels as typed, the trash can as it was read.
      const capacity = { warnPercent: Number(this.warn().trim()), limitPercent: Number(this.limit().trim()) };
      const s = await this.api.put({ capacity, trash: current.trash }, this.etag());
      this.saved.emit(s);
      this.saveFailure.set(null);
      this.marks.clear();
      this.notifier.status($localize`:@@storage.capacity.saved:The levels of the capacity are saved.`);
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.saveFailure.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}

/** A level as typed: a whole number of percent from 1 to 100, else null. */
function level(text: string): number | null {
  const n = Number(text.trim());
  return text.trim() !== '' && Number.isInteger(n) && n >= 1 && n <= 100 ? n : null;
}

function range(): string {
  return $localize`:@@storage.capacity.range:Enter a whole number of percent from 1 to 100.`;
}
