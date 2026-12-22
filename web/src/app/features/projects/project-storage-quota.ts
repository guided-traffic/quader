import { Component, LOCALE_ID, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { ApiError } from '../../api/problem';
import { LoadedProjectStorageQuota, StorageQuotaApi } from '../../api/storage-quota-api';
import { Notifier } from '../../core/notifier';
import { ErrorNotice } from '../../shared/error-notice';
import { noticeBeside } from '../../shared/field-errors';
import { asApiError } from '../../shared/paged-resource';
import { quotaFigure, quotaFill, readSizeField, sizeFieldOf, SizeUnit } from '../../shared/quota/quota-model';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill } from '../../shared/agent-fill-map';
import { SizeField } from '../../shared/quota/size-field';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';

/** The members of a project quota's save that stand at a field of the form. */
export const PROJECT_QUOTA_FIELDS: readonly string[] = ['/quotaBytes'];

/**
 * The project settings' section **Storage quota** (storage.md R-STOR-029), for a holder of `limits:write`: closed, its title line the
 * figure against the quota ("12.4 MiB of 50.0 GiB"), nothing without one. Open, one size field with its unit, empty for none, and its save:
 * a first quota is set without `If-Match`, a change takes the loaded `ETag`, an emptied field removes the quota. A quota below what
 * the project holds is taken; nothing is deleted. Anyone else reads the quota in the section Details, and nothing where there is none.
 */
@Component({
  selector: 'quader-project-storage-quota',
  imports: [AgentMark, Busy, Disclosure, ErrorNotice, SizeField],
  template: `
    <quader-disclosure
      i18n-heading="@@project.quota.heading"
      heading="Storage quota"
      i18n-hint="@@project.quota.hint"
      hint="How much the project's repositories may hold together."
      [note]="note()"
      [(expanded)]="open"
    >
      <form data-agent-form="setProjectStorageQuota" (submit)="save($event)" novalidate>
        @if (notice(); as e) {
          <quader-error-notice [error]="e" />
        }
        <quader-size-field
          i18n-label="@@project.quota.field"
          label="Storage quota"
          name="quota"
          [help]="help"
          i18n-emptyText="@@quota.none"
          emptyText="No quota"
          [(text)]="text"
          [(unit)]="unit"
          [error]="attempted() ? fieldError() : null"
          [refusal]="failure()"
          pointer="/quotaBytes"
        />
        <quader-agent-mark [on]="marks.has('quotaBytes')" />
        <div class="actions">
          <button class="btn btn-confirm" type="submit" [disabled]="busy() || !dirty()" [quaderBusy]="busy()">
            <ng-container i18n="@@project.save-changes">Save changes</ng-container>
            <span class="visually-hidden" i18n="@@project.quota.save-for"> (storage quota)</span>
          </button>
          @if (dirty()) {
            <button class="btn btn-tertiary" type="button" (click)="reset()" i18n="@@repo.edit.reset">Discard changes</button>
          }
        </div>
      </form>
    </quader-disclosure>
  `,
  styles: `
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
  `,
})
export class ProjectStorageQuotaSection {
  private readonly api = inject(StorageQuotaApi);
  private readonly notifier = inject(Notifier);
  private readonly locale = inject(LOCALE_ID);

  readonly project = input.required<string>();
  /** The quota as read last, with its `ETag`; null until the first read answered. */
  readonly loaded = input.required<LoadedProjectStorageQuota | null>();
  /** The quota after a save, or a read that a refused save asks for (a 412). */
  readonly changed = output<LoadedProjectStorageQuota | null>();

  protected readonly text = signal('');
  protected readonly unit = signal<SizeUnit>('GiB');
  protected readonly busy = signal(false);
  protected readonly attempted = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  /** A refusal of the quota stands at its field (by its pointer, until the quota changes), so no notice beside it. */
  protected readonly notice = computed(() => noticeBeside(this.failure(), PROJECT_QUOTA_FIELDS));
  protected readonly open = signal(false);
  /** The assistant's fill of the quota (R-AGENT-011); the person saves it. */
  protected readonly marks = agentFill('setProjectStorageQuota', {
    quotaBytes: quotaFill(this.text, this.unit, this.locale, () => this.open.set(true)),
  });
  protected readonly help = $localize`:@@project.quota.help:The gross size of every repository of the project counts. An upload that would cross it is refused; nothing is deleted.`;

  /** What the field shows for the stored quota. */
  private readonly storedField = computed(() => sizeFieldOf(this.loaded()?.value.quotaBytes, this.locale), {
    // A read of the page that finds the same quota leaves the field as the person typed it.
    equal: (a, b) => a.text === b.text && a.unit === b.unit,
  });
  protected readonly dirty = computed(() => {
    const s = this.storedField();
    return this.text().trim() !== s.text || (this.text().trim() !== '' && this.unit() !== s.unit);
  });
  private readonly read = computed(() => readSizeField(this.text(), this.unit()));
  protected readonly fieldError = computed(() => {
    const r = this.read();
    return r.ok ? null : r.error;
  });
  protected readonly note = computed(() => {
    const q = this.loaded()?.value;
    if (!q) return '';
    if (this.dirty()) return $localize`:@@repo.settings.unsaved:Unsaved changes`;
    // Without a quota the closed section says nothing more than its heading: the ordinary state.
    return q.quotaBytes === null ? '' : quotaFigure(q.usedBytes, q.quotaBytes);
  });

  constructor() {
    // The field follows what is stored: after the first read, after a save, and after a read of the page while it is untouched.
    effect(() => {
      const s = this.storedField();
      untracked(() => {
        if (this.busy()) return;
        this.text.set(s.text);
        this.unit.set(s.unit);
      });
    });
  }

  protected reset(): void {
    const s = this.storedField();
    this.text.set(s.text);
    this.unit.set(s.unit);
    this.attempted.set(false);
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    this.attempted.set(true);
    const read = this.read();
    const current = this.loaded();
    if (!read.ok || !current || !this.dirty() || this.busy()) return;
    this.busy.set(true);
    this.failure.set(null);
    try {
      if (read.bytes === null) {
        await this.api.removeProject(this.project(), current.etag);
        this.changed.emit(await this.api.project(this.project()));
        this.notifier.status($localize`:@@project.quota.removed:Storage quota removed.`);
      } else {
        this.changed.emit(await this.api.setProject(this.project(), read.bytes, current.etag));
        this.notifier.status($localize`:@@project.quota.saved:Storage quota saved.`);
      }
      this.attempted.set(false);
      this.marks.clear();
    } catch (e) {
      const failure = asApiError(e);
      this.failure.set(failure);
      // Changed by someone else since it was read: the section shows the stored quota again under the notice.
      if (failure.status === 412 || failure.status === 404) this.changed.emit(await this.api.project(this.project()).catch(() => current));
    } finally {
      this.busy.set(false);
    }
  }
}
