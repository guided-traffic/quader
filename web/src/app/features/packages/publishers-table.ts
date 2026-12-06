import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { EffectivePermissions, EffectivePrincipal, OwnershipApi } from '../../api/ownership-api';
import { LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Loading } from '../../shared/ui/loading';
import { PrincipalLine } from '../../shared/ui/principal-line';
import { PUBLISHERS_SHOWN, choiceOfPrincipal, coversText, publisherRows, publishes, sourceText, verdictText } from './owners-model';

/**
 * Who may publish in one local repository (R-AUTHZ-024, Q-AUTHZ-361; R-API-048, R-UI-220): the next version of a package, or a new name
 * of a namespace. A table of every principal that holds `deploy` there, those who may publish first, with where the right comes from
 * and what package ownership and the reservation make of it; for a namespace also whether the right reaches every name. Ten rows, then
 * **Show all** grows the page (R-UI-215). Read when it is shown, and again while it is seen (R-UI-213); a failure shows everything the
 * answer carried (R-UI-216). It is put on a page only for a caller the read admits: `policies:read`, or `manage` on the repository.
 */
@Component({
  selector: 'quader-publishers-table',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DataTable, ErrorNotice, Loading, PrincipalLine, RouterLink],
  template: `
    @if (failure(); as e) {
      <quader-error-notice [error]="e" (retry)="failure.retry()" />
    } @else if (!read()) {
      <quader-loading i18n="@@owners.publishers.loading">Reading who may publish.</quader-loading>
    } @else if (read(); as r) {
      <quader-data-table
        class="publishers"
        [caption]="caption()"
        [columns]="columns()"
        [empty]="rows().length === 0"
        [emptyText]="emptyText"
        data-testid="publishers-table"
      >
        @for (p of shown(); track p.principal) {
          <tr>
            <th scope="row"><quader-principal-line [choice]="choiceOf(p)" /></th>
            <!-- One source a line, in one flow of text: a stacked row puts its column's name on the value's first line (Q-UI-762),
                 which a block per source moved to its last. -->
            <td class="sources">
              @for (s of p.sources; track $index; let first = $first) {
                @if (!first) {
                  <br />
                }
                @if (source(s).link; as link) {
                  <a [routerLink]="link" translate="no">{{ source(s).text }}</a>
                } @else {
                  <span>{{ source(s).text }}</span>
                }
              }
              @if (p.conditional) {
                <br /><span class="secondary" i18n="@@owners.publishers.conditional">Only for the jobs whose claims match</span>
              }
            </td>
            @if (target() === 'namespace') {
              <td>{{ covers(p) }}</td>
            }
            <td [class.muted]="!publishes(p)" data-testid="publisher-verdict">{{ verdict(p, r) }}</td>
          </tr>
        }
      </quader-data-table>
      @if (rows().length > shown().length) {
        <p class="more">
          <button class="btn btn-default btn-sm" type="button" (click)="all.set(true)" data-testid="publishers-all">{{ showAllText() }}</button>
        </p>
      }
      <p class="hint" i18n="@@owners.publishers.hint">A token can hold less than its owner. A group's members publish through the group.</p>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    /* A long policy name breaks where it must, never a word to set the column narrower than its words (R-UI-171). */
    .sources {
      overflow-wrap: break-word;
    }
    .muted {
      color: var(--quader-text-muted);
    }
    .more {
      margin: var(--quader-space-2) 0 0;
    }
    .hint {
      margin: var(--quader-space-2) 0 0;
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
  `,
})
export class PublishersTable {
  private readonly api = inject(OwnershipApi);
  private readonly session = inject(SessionStore);

  /** `<project>/<key>` of the local repository. */
  readonly repository = input.required<string>();
  /** The package whose next version, or the namespace whose new name, the table is about. */
  readonly target = input<'package' | 'namespace'>('package');
  readonly name = input.required<string>();
  /** The read, for the page that shows the principals' avatars elsewhere too (the owners' rows). */
  readonly loaded = output<EffectivePermissions>();

  private readonly params = computed(() => ({
    repository: this.repository(),
    what: this.target() === 'namespace' ? { namespace: this.name() } : { package: this.name() },
  }));
  private readonly effective = resource({
    params: () => this.params(),
    loader: ({ params }) => this.api.effective(params.repository, params.what),
  });
  protected readonly read = computed(() => valueOf(this.effective) ?? null);
  protected readonly failure = failureOf(this.effective);
  protected readonly rows = computed(() => {
    const r = this.read();
    return r ? publisherRows(r) : [];
  });
  /** Ten rows, or every row once **Show all** was chosen. */
  protected readonly all = signal(false);
  protected readonly shown = computed(() => (this.all() ? this.rows() : this.rows().slice(0, PUBLISHERS_SHOWN)));
  protected readonly showAllText = computed(() => $localize`:@@owners.publishers.all:Show all ${this.rows().length}:count:`);
  private readonly policyLinks = computed(() => this.session.has('policies:read'));

  protected readonly caption = computed(() =>
    this.target() === 'namespace'
      ? $localize`:@@owners.publishers.caption-namespace:Who may publish a new name in ${this.repository()}:repository:`
      : $localize`:@@owners.publishers.caption:Who may publish the next version in ${this.repository()}:repository:`,
  );
  protected readonly emptyText = $localize`:@@owners.publishers.empty:Nobody holds the right to publish here.`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    {
      id: 'principal',
      label: $localize`:@@owners.col.principal:Principal`,
      help: $localize`:@@owners.col.principal-help:A person, a group, a service account or a CI mapping that holds the right to publish in this repository. A group is listed as the group.`,
      prefer: true,
      width: '10rem',
    },
    {
      id: 'through',
      label: $localize`:@@owners.col.through:Through`,
      help: $localize`:@@owners.col.through-help:Where the right comes from: a role in the project, a permission policy, the repository's own service account, a system role or a grant of a CI mapping.`,
    },
    ...(this.target() === 'namespace'
      ? [
          {
            id: 'names',
            label: $localize`:@@owners.col.names:Names`,
            wrap: true,
            help: $localize`:@@owners.col.names-help:Whether the right reaches every name of the namespace, or only some because a pattern narrows it.`,
          },
        ]
      : []),
    {
      id: 'publish',
      label: $localize`:@@owners.col.may-publish:May publish`,
      wrap: true,
      help:
        this.target() === 'namespace'
          ? $localize`:@@owners.col.may-publish-namespace-help:Whether a publish of a new name of the namespace succeeds: under a reservation only its owners and whoever manages the repository start one.`
          : $localize`:@@owners.col.may-publish-help:Whether a publish of the next version succeeds: the package's owners and whoever manages the repository publish it.`,
    },
  ]);

  constructor() {
    effect(() => {
      const r = this.read();
      if (r) this.loaded.emit(r);
    });
    // Who holds the rights changes with policies, members and owners: read again in place while it is seen (R-UI-213).
    live({
      reload: () => refreshResource(this.effective, () => this.api.effective(this.params().repository, this.params().what)),
      every: () => (this.read() ? LIVE_SLOW_MS : null),
    });
  }

  protected choiceOf(p: EffectivePrincipal) {
    return choiceOfPrincipal(p);
  }

  protected source(s: EffectivePrincipal['sources'][number]) {
    return sourceText(s, this.policyLinks());
  }

  protected covers(p: EffectivePrincipal): string {
    return coversText(p);
  }

  protected verdict(p: EffectivePrincipal, r: EffectivePermissions): string {
    return verdictText(p, r, this.target());
  }

  protected publishes(p: EffectivePrincipal): boolean {
    return publishes(p);
  }
}
