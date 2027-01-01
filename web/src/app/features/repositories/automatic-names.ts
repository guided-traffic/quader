import { Component, computed, inject, input, output, signal } from '@angular/core';
import { RepositoryClaim } from '../../api/claims-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { TimeAgo } from '../../shared/ui/time-ago';
import { ReleaseName } from './release-name';

/** The automatic claims, the newest first: what was claimed a moment ago is what a reader looks for. */
export function newestFirst(claims: readonly RepositoryClaim[]): RepositoryClaim[] {
  return [...claims].sort((a, b) => b.createdAt.localeCompare(a.createdAt) || a.pattern.localeCompare(b.pattern));
}

/**
 * The names a first publish claimed, one row each with when, and **Remove** for who may change the claims (R-UI-087, Q-UI-143400): the first
 * of them in the section **Names**, all of them on the page below the settings. The caller reads the claims again on `removed`.
 */
@Component({
  selector: 'quader-automatic-names',
  imports: [Busy, DataTable, ErrorNotice, TimeAgo],
  template: `
    @if (failure(); as e) {
      <quader-error-notice [error]="e" />
    }
    <quader-data-table
      [caption]="caption"
      [columns]="columns()"
      [loaded]="loaded()"
      [loading]="loading()"
      loadingText="Loading the names."
      i18n-loadingText="@@repo.names.loading"
      [error]="error()"
      [empty]="loaded() && names().length === 0"
      [emptyText]="emptyText()"
      [hasMore]="hasMore()"
      (more)="more.emit()"
      (retry)="retry.emit()"
      data-testid="names-automatic"
    >
      @for (c of names(); track c.pattern) {
        <tr data-testid="names-automatic-row">
          <th scope="row" class="name" translate="no">{{ c.pattern }}</th>
          <td><quader-time-ago [at]="c.createdAt" absolute="title" /></td>
          @if (removable()) {
            <td class="actions">
              <button
                class="btn btn-tertiary"
                type="button"
                [disabled]="busy() !== null"
                [quaderBusy]="busy() === c.pattern"
                (click)="remove(c.pattern)"
              >
                <span class="material-icons" aria-hidden="true">delete</span>
                <ng-container i18n="@@repo.names.remove">Remove</ng-container>
                <span class="visually-hidden"> {{ c.pattern }}</span>
              </button>
            </td>
          }
        </tr>
      }
    </quader-data-table>
  `,
  styles: `
    .name {
      overflow-wrap: anywhere;
    }
  `,
})
export class AutomaticNames {
  private readonly release = inject(ReleaseName);
  private readonly notifier = inject(Notifier);

  /** The repository, `<project>/<key>`. */
  readonly repository = input.required<string>();
  readonly names = input.required<readonly RepositoryClaim[]>();
  /** The caller may change the repository's claims. */
  readonly removable = input(false);
  readonly loaded = input(true);
  readonly loading = input(false);
  readonly error = input<ApiError | null>(null);
  readonly hasMore = input(false);
  readonly emptyText = input('');
  readonly more = output<void>();
  readonly retry = output<void>();
  /** A claim was removed: the claims are to be read again. */
  readonly removed = output<void>();

  /** The name whose removal is asked about or written. */
  protected readonly busy = signal<string | null>(null);
  protected readonly failure = signal<ApiError | null>(null);

  protected readonly caption = $localize`:@@repo.names.auto.heading:Names claimed by a first publish`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'name', label: $localize`:@@repo.names.auto.col.name:Name`, prefer: true },
    { id: 'claimed', label: $localize`:@@repo.names.auto.col.claimed:Claimed` },
    ...(this.removable() ? [{ id: 'actions', label: $localize`:@@repo.names.auto.col.actions:Actions`, hideLabel: true }] : []),
  ]);

  protected async remove(name: string): Promise<void> {
    if (this.busy() !== null) return;
    this.busy.set(name);
    this.failure.set(null);
    try {
      if (await this.release.remove(this.repository(), name)) {
        this.notifier.status($localize`:@@repo.names.release.done:The claim of ${name}:name: is removed.`);
        this.removed.emit();
      }
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.busy.set(null);
    }
  }
}
