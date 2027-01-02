import { ChangeDetectionStrategy, Component, computed, inject, input, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { EffectivePermissions, EffectivePrincipal, EffectiveTarget, OwnershipApi } from '../../api/ownership-api';
import { LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { SessionStore } from '../../core/session-store';
import { pathTitle } from '../../shared/blob-name';
import { storedPathWords } from '../../shared/folder-names';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Loading } from '../../shared/ui/loading';
import { PrincipalLine } from '../../shared/ui/principal-line';
import { PUBLISHERS_SHOWN, choiceOfPrincipal, sourceText } from '../packages/owners-model';
import { ExplainParams, actionWord, explainRoute } from './explanation-words';

/** The coordinate whose holders the page lists: the repository and at most one of a package and a path, as the question names it. */
export interface HoldersQuestion {
  readonly repository: string;
  readonly package?: string;
  readonly path?: string;
  /** What names a file its upstream names by a content address (Q-UI-2625). */
  readonly label?: string;
}

/** The effective read's target of a question: its package, else its path, else the repository itself. */
export function holdersTarget(q: HoldersQuestion): EffectiveTarget {
  if (q.package) return { package: q.package };
  if (q.path) return { path: q.path };
  return {};
}

/** The order of the actions in a row, as R-AUTHZ-006 lists them: read first, manage last. */
const ACTION_ORDER = ['read', 'annotate', 'deploy', 'overwrite', 'delete', 'manage'];

/** A holder's actions in the order of R-AUTHZ-006, as the row names them. */
export function holderActions(p: EffectivePrincipal): string {
  return [...p.actions]
    .sort((a, b) => ACTION_ORDER.indexOf(a) - ACTION_ORDER.indexOf(b))
    .map(actionWord)
    .join(', ');
}

/**
 * Who holds which permission on the coordinate the explainer is asked about (R-UI-028, Q-UI-1815): every principal of the effective read
 * (`GET /api/v1/authz/effective`, R-AUTHZ-024), the inverse of the explainer's decision read from the same grant index, with its actions
 * and where each comes from; each row's **Explain** puts that principal into the page's question, which asks it. The repository's
 * visibility, which lets more callers read than the principals listed, is said above the rows. Ten rows, then **Show all** grows the page
 * (R-UI-215). Read when shown and again while it is seen (R-UI-213); a failure shows everything its answer carried (R-UI-216).
 */
@Component({
  selector: 'quader-access-holders',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DataTable, ErrorNotice, Loading, PrincipalLine, RouterLink],
  template: `
    @if (failure(); as e) {
      <quader-error-notice [error]="e" (retry)="failure.retry()" />
    } @else if (read(); as r) {
      @if (levelText(r); as level) {
        <p class="level" data-testid="holders-level">{{ level }}</p>
      }
      <quader-data-table
        class="holders"
        [caption]="caption()"
        [columns]="columns()"
        [empty]="r.principals.length === 0"
        [emptyText]="emptyText"
        data-testid="access-holders"
      >
        @for (p of shown(); track p.principal) {
          <tr>
            <th scope="row"><quader-principal-line [choice]="choiceOf(p)" /></th>
            <td class="granted" translate="no">{{ actions(p) }}</td>
            <!-- One source a line, in one flow of text, as the table of who may publish (Q-UI-762). -->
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
            @if (explainable()) {
              <td class="end">
                @if (explainOf(p); as e) {
                  <a class="btn btn-default btn-sm" [routerLink]="e.commands" [queryParams]="e.queryParams" [attr.aria-label]="explainLabel(p)" data-testid="holder-explain" i18n="@@holders.explain">Explain</a>
                }
              </td>
            }
          </tr>
        }
      </quader-data-table>
      @if (r.principals.length > shown().length) {
        <p class="more">
          <button class="btn btn-default btn-sm" type="button" (click)="all.set(true)" data-testid="holders-all">{{ showAllText() }}</button>
        </p>
      }
      <p class="hint" i18n="@@holders.hint">A token can hold less than its owner, and an endpoint's exposure rules can refuse more. A group's members hold what the group holds.</p>
    } @else if (visible()) {
      <quader-loading i18n="@@holders.loading">Reading who has access.</quader-loading>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .level {
      margin: 0 0 var(--quader-space-2);
    }
    /* A long policy name breaks where it must, never a word to set the column narrower than its words (R-UI-171). */
    .sources {
      overflow-wrap: break-word;
    }
    /* A list's link is a box of its own (inline-block): on the baseline, a name of two lines put the stacked row's "Through" beside its
       last line. On the line's top the cell's first line is the source's first. */
    .sources a {
      vertical-align: top;
    }
    /* A small button (24 px) on the middle of the row's line: the list's rule centres a control of 32 px (R-UI-176). */
    td.end .btn-sm {
      margin-block: calc((var(--quader-line) - 24px) / 2);
    }
    .more {
      margin: var(--quader-space-3) 0 0;
    }
    .hint {
      margin: var(--quader-space-2) 0 0;
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
  `,
})
export class AccessHolders {
  private readonly api = inject(OwnershipApi);
  private readonly session = inject(SessionStore);

  /** The coordinate asked about. */
  readonly question = input.required<HoldersQuestion>();
  /** The rest of the page's question, which a row's **Explain** keeps: the action and the endpoint. */
  readonly action = input('read');
  readonly endpoint = input<string | undefined>(undefined);
  /** The rows are read only while they are shown (a closed section reads nothing). */
  readonly visible = input(true);
  /**
   * A row's **Explain** into the explainer, for a reader who may explain another principal (`policies:read` and `identities:read`,
   * Q-AUTHZ-401); false leaves the column out (a file's **Effective permissions** for a holder of `manage`, Q-UI-1904).
   */
  readonly explainable = input(true);

  private readonly params = computed(() => (this.visible() ? this.question() : undefined));
  private readonly effective = resource({
    params: () => this.params(),
    loader: ({ params }) => this.api.effective(params.repository, holdersTarget(params)),
  });
  protected readonly read = computed<EffectivePermissions | null>(() => valueOf(this.effective) ?? null);
  protected readonly failure = failureOf(this.effective);
  /** Ten rows, or every row once **Show all** was chosen. */
  protected readonly all = signal(false);
  protected readonly shown = computed(() => {
    const rows = this.read()?.principals ?? [];
    return this.all() ? rows : rows.slice(0, PUBLISHERS_SHOWN);
  });
  protected readonly showAllText = computed(() => $localize`:@@holders.all:Show all ${this.read()?.principals.length ?? 0}:count:`);
  protected readonly caption = computed(() => {
    const q = this.question();
    const what = q.package || (q.path && (q.label ? pathTitle(q.path, q.label) : storedPathWords(q.path)));
    return what
      ? $localize`:@@holders.caption-item:Who has access to ${what}:item: in ${q.repository}:repository:`
      : $localize`:@@holders.caption:Who has access to ${q.repository}:repository:`;
  });
  protected readonly emptyText = $localize`:@@holders.empty:No person, group, service account or CI mapping holds a permission here.`;
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    {
      id: 'principal',
      label: $localize`:@@owners.col.principal:Principal`,
      help: $localize`:@@holders.col.principal-help:A person, a group, a service account or a CI mapping that holds a permission here. A group is listed as the group.`,
      prefer: true,
      width: '10rem',
    },
    {
      id: 'actions',
      label: $localize`:@@holders.col.actions:Actions`,
      help: $localize`:@@holders.col.actions-help:What the principal may do here: read, annotate, deploy, overwrite, delete, manage.`,
      // Six actions wrap onto two lines rather than take the room of a long principal's name (Q-UI-330).
      width: '11rem',
    },
    {
      id: 'through',
      label: $localize`:@@owners.col.through:Through`,
      help: $localize`:@@holders.col.through-help:Where the permission comes from: a role in the project, a permission policy, the repository's own service account, a system role or a grant of a CI mapping.`,
      width: '18rem',
    },
    ...(this.explainable() ? [{ id: 'explain', label: $localize`:@@holders.col.explain:Explain`, hideLabel: true, end: true }] : []),
  ]);

  constructor() {
    // Who holds the permissions changes with policies, members and roles: read again in place while it is seen (R-UI-213).
    live({
      reload: () => {
        const q = this.params();
        return q ? refreshResource(this.effective, () => this.api.effective(q.repository, holdersTarget(q))) : Promise.resolve();
      },
      every: () => (this.read() && this.visible() ? LIVE_SLOW_MS : null),
    });
  }

  /** The level of the repository's artifacts, where it lets more callers read than the rows (R-AUTHZ-033): internal or public. */
  protected levelText(r: EffectivePermissions): string | null {
    switch (r.visibility) {
      case 'internal':
        return $localize`:@@holders.level.internal:Besides those listed, every signed-in internal user reads it: its visibility is Internal.`;
      case 'public':
        return $localize`:@@holders.level.public:Besides those listed, everyone reads it, also without signing in: its visibility is Public.`;
      default:
        return null;
    }
  }

  protected choiceOf(p: EffectivePrincipal) {
    return choiceOfPrincipal(p);
  }

  protected source(s: EffectivePrincipal['sources'][number]) {
    // A global policy links to its page for a reader of the policies; a holder of `manage` alone reads its name (Q-UI-1904).
    return sourceText(s, this.session.has('policies:read'));
  }

  protected actions(p: EffectivePrincipal): string {
    return holderActions(p);
  }

  /** The page's question with this principal as who: the row's **Explain**. */
  protected explainOf(p: EffectivePrincipal): ReturnType<typeof explainRoute> {
    const q = this.question();
    const params: ExplainParams = {
      principal: p.principal,
      repository: q.repository,
      package: q.package,
      path: q.package ? undefined : q.path,
      action: this.action(),
      endpoint: this.endpoint(),
    };
    return explainRoute(params);
  }

  protected explainLabel(p: EffectivePrincipal): string {
    const name = choiceOfPrincipal(p).displayName || p.name;
    return $localize`:@@holders.explain-label:Explain the access of ${name}:name:`;
  }
}
