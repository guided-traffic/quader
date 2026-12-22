import { Component, LOCALE_ID, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { ApiError } from '../../api/problem';
import { RepositoryStorageQuota, StorageQuotaApi } from '../../api/storage-quota-api';
import { ErrorNotice } from '../../shared/error-notice';
import { noticeBeside } from '../../shared/field-errors';
import { formatSize } from '../packages/format-size';
import { quotaFigure, readSizeField, sizeFieldOf, SizeUnit } from '../../shared/quota/quota-model';
import { SizeField } from '../../shared/quota/size-field';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';

/** The members of a repository quota's save that stand at a field of the form. */
export const REPOSITORY_QUOTA_FIELDS: readonly string[] = ['/storage/quota'];

/**
 * A local repository's own storage quota (storage.md R-STOR-029): the closed section **Storage quota** after **Download links** of the
 * settings page, never part of the creation form. One size field with its unit, empty for none (`storage.quota`, at least 1 MiB),
 * saved on its own with the page's `ETag`; its help behind the info sign. The title line is the repository's size against its quota,
 * or its size alone, from the repository's quota read. A caller who may not change the repository reads the field without a save.
 */
@Component({
  selector: 'quader-repository-storage-quota',
  imports: [Busy, Disclosure, ErrorNotice, SizeField],
  template: `
    <quader-disclosure
      i18n-heading="@@repo.quota.heading"
      heading="Storage quota"
      i18n-hint="@@repo.quota.hint"
      hint="How much this repository may hold."
      [note]="note()"
    >
      <form data-agent-form="updateRepository" (submit)="submit($event)" novalidate>
        @if (notice(); as e) {
          <quader-error-notice [error]="e" />
        }
        <quader-size-field
          i18n-label="@@repo.quota.field"
          label="Storage quota"
          name="quota"
          [help]="help"
          i18n-emptyText="@@quota.none"
          emptyText="No quota"
          [readonly]="!canChange()"
          [(text)]="text"
          [(unit)]="unit"
          [error]="attempted() ? fieldError() : null"
          [refusal]="failure()"
          pointer="/storage/quota"
        />
        @if (canChange()) {
          <div class="actions">
            <button class="btn btn-confirm" type="submit" [disabled]="!dirty() || saving()" [quaderBusy]="saving()">
              <ng-container i18n="@@repo.settings.save">Save changes</ng-container>
              <span class="visually-hidden" i18n="@@repo.quota.save-for"> (storage quota)</span>
            </button>
            @if (dirty()) {
              <button class="btn btn-tertiary" type="button" (click)="reset()" i18n="@@repo.edit.reset">Discard changes</button>
            }
          </div>
        }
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
export class RepositoryStorageQuotaSection {
  private readonly api = inject(StorageQuotaApi);
  private readonly locale = inject(LOCALE_ID);

  readonly project = input.required<string>();
  readonly repository = input.required<string>();
  /** `storage.quota` as stored; absent is none. */
  readonly stored = input<number | null | undefined>(null);
  /** The caller may write the repository's settings, and the repository is not being deleted. */
  readonly canChange = input(false);
  readonly saving = input(false);
  readonly failure = input<ApiError | null>(null);
  /** A refusal of the quota stands at its field (by its pointer, until the quota changes), so no notice beside it. */
  protected readonly notice = computed(() => noticeBeside(this.failure(), REPOSITORY_QUOTA_FIELDS));
  /** The quota to store, null to remove it. */
  readonly save = output<number | null>();

  protected readonly text = signal('');
  protected readonly unit = signal<SizeUnit>('GiB');
  protected readonly attempted = signal(false);
  protected readonly help = $localize`:@@repo.quota.help:An upload that would take the repository above it is refused; nothing is deleted. The project's quota counts as well.`;
  /** The repository's figures; null until read, and after a failed read, when the title line names no size. */
  private readonly figures = signal<RepositoryStorageQuota | null>(null);

  private readonly storedField = computed(() => sizeFieldOf(this.stored(), this.locale), {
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
    if (this.dirty()) return $localize`:@@repo.settings.unsaved:Unsaved changes`;
    const f = this.figures();
    const quota = this.stored() ?? null;
    // Without a quota the closed section says nothing more than its heading: the ordinary state.
    if (quota === null) return '';
    return f ? quotaFigure(f.usedBytes, quota) : formatSize(quota);
  });

  constructor() {
    // The field follows what is stored: after the load and after a save; the figures are read again with it.
    effect(() => {
      const s = this.storedField();
      untracked(() => {
        this.text.set(s.text);
        this.unit.set(s.unit);
        this.attempted.set(false);
      });
    });
    effect(() => {
      const project = this.project();
      const repository = this.repository();
      this.stored();
      untracked(() => {
        this.api.repository(project, repository).then(
          (f) => this.figures.set(f),
          () => this.figures.set(null),
        );
      });
    });
  }

  protected reset(): void {
    const s = this.storedField();
    this.text.set(s.text);
    this.unit.set(s.unit);
    this.attempted.set(false);
  }

  protected submit(event: Event): void {
    event.preventDefault();
    this.attempted.set(true);
    const r = this.read();
    if (r.ok && this.dirty() && !this.saving()) this.save.emit(r.bytes);
  }
}
