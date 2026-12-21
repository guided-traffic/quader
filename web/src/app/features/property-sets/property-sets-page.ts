import { ChangeDetectionStrategy, Component, computed, inject, resource } from '@angular/core';
import { RouterLink } from '@angular/router';
import { PropertiesApi, PropertySet } from '../../api/properties-api';
import { LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { EmptyState } from '../../shared/ui/empty-state';
import { formatCount } from '../../shared/format-count';
import { Figure, FigureText } from '../../shared/ui/figure';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { TimeAgo } from '../../shared/ui/time-ago';

/** At most so many keys a row names before "+N". */
const KEYS_SHOWN = 4;

/**
 * **Settings › Property sets** of the admin area (storage.md R-STOR-021, Q-UI-1842): every set, its keys, the repositories it
 * is offered in and when it last changed; **New property set** for a holder of `repositories:write-config`. A set's name opens its
 * editor. Live (R-UI-213): a repository's manager may assign a set meanwhile.
 */
@Component({
  selector: 'quader-property-sets-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DataTable, EmptyState, ErrorNotice, FigureText, Loading, PageHeader, RouterLink, TimeAgo],
  template: `
    <quader-page-header i18n-heading="@@propsets.heading" heading="Property sets" [description]="description">
      @if (canWrite()) {
        <ng-container actions>
          <a class="btn btn-confirm" routerLink="/admin/settings/property-sets/new" i18n="@@propsets.new">New property set</a>
        </ng-container>
      }
    </quader-page-header>
    @if (failure(); as f) {
      <quader-error-notice [error]="f" (retry)="failure.retry()" />
    } @else if (sets(); as list) {
      @if (list.length === 0) {
        <quader-empty-state [text]="emptyText" />
      } @else {
        <quader-data-table class="property-sets" [caption]="caption" [columns]="columns" [empty]="false">
          @for (s of list; track s.name) {
            <tr>
              <th scope="row" class="wrap-name">
                <a [routerLink]="['/admin/settings/property-sets', s.name]" translate="no">{{ s.name }}</a>
                @if (s.description) {
                  &ngsp;<span class="secondary">{{ s.description }}</span>
                }
              </th>
              <td>
                <span class="set-keys">
                  @for (p of keysOf(s); track p) {
                    <code translate="no">{{ p }}</code>&ngsp;
                  }
                  @if (s.properties.length > keysShown) {
                    <quader-figure class="muted" [figure]="moreKeys(s.properties.length - keysShown)" />
                  }
                </span>
              </td>
              <td class="num">{{ s.repositories.length }}</td>
              <td class="nowrap"><quader-time-ago [at]="s.updatedAt" absolute="title" /></td>
            </tr>
          }
        </quader-data-table>
      }
    } @else {
      <quader-loading size="page" i18n="@@propsets.loading">Loading the property sets.</quader-loading>
    }
  `,
  styles: `
    .set-keys {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-1) var(--quader-space-2);
    }
    .secondary {
      display: block;
    }
  `,
})
export class PropertySetsPage {
  private readonly api = inject(PropertiesApi);
  private readonly session = inject(SessionStore);

  protected readonly canWrite = computed(() => this.session.has('repositories:write-config'));
  protected readonly read = resource({ loader: () => this.api.sets() });
  protected readonly sets = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);
  protected readonly keysShown = KEYS_SHOWN;

  protected readonly description = $localize`:@@propsets.description:The keys your teams put on files, offered in the editor of a repository's properties. A set checks nothing on its own.`;
  protected readonly caption = $localize`:@@propsets.caption:Property sets`;
  protected readonly emptyText = $localize`:@@propsets.empty:No property set yet.`;
  protected readonly columns: readonly TableColumn[] = [
    { id: 'name', label: $localize`:@@propsets.col.name:Name`, prefer: true, width: '10rem' },
    {
      id: 'keys',
      label: $localize`:@@propsets.col.keys:Properties`,
      help: $localize`:@@propsets.col.keys-help:The keys the set offers, in the editor's order.`,
    },
    {
      id: 'repositories',
      label: $localize`:@@propsets.col.repositories:Repositories`,
      numeric: true,
      help: $localize`:@@propsets.col.repositories-help:How many repositories offer the set's keys in their editor.`,
    },
    { id: 'updated', label: $localize`:@@propsets.col.updated:Last changed` },
  ];

  /** "+3" after the first keys of a set (R-UI-300). */
  protected moreKeys(n: number): Figure {
    return {
      text: `+${formatCount(n)}`,
      tip: n === 1 ? $localize`:@@propsets.more-one:1\u00a0more key` : $localize`:@@propsets.more:${formatCount(n)}:count:\u00a0more keys`,
    };
  }

  protected keysOf(s: PropertySet): readonly string[] {
    return s.properties.slice(0, KEYS_SHOWN).map((p) => p.property);
  }

  constructor() {
    live({ reload: () => refreshResource(this.read, () => this.api.sets()), every: () => LIVE_SLOW_MS });
  }
}
