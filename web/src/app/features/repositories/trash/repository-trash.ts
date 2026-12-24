import { Component, computed, inject, input, resource } from '@angular/core';
import { Router } from '@angular/router';
import { repoRef } from '../../../api/repositories-api';
import { TrashApi } from '../../../api/trash-api';
import { SessionStore } from '../../../core/session-store';
import { valueOf } from '../../../shared/paged-resource';
import { ListHead } from '../../../shared/ui/list-head';
import { PageHeader } from '../../../shared/ui/page-header';
import { TrashList } from './trash-list';

/**
 * The trash can of a repository, `/projects/<project>/repositories/<key>/trash` (api-and-ui.md R-UI-014, Q-UI-516), reached by **Trash
 * can** in the repository header's menu: the repository's deletions, one row per deletion, narrowed by a folder or path (`?path=`). The
 * header says how long a deletion is kept, or that the trash can is off. **Restore** is offered to a holder of `deploy` and `delete` on
 * the repository, **Delete permanently** to a holder of `delete` or `manage`; the server decides each deletion on its own path.
 */
@Component({
  selector: 'quader-repository-trash',
  imports: [ListHead, PageHeader, TrashList],
  template: `
    <quader-page-header
      i18n-heading="@@trash.heading"
      heading="Trash can"
      [description]="description()"
    />
    <quader-list-head
      [searchLabel]="searchLabel"
      [filters]="false"
      [search]="path() ?? ''"
      [searchMax]="null"
      (searchChange)="filter($event)"
    />
    <quader-trash-list
      [repository]="ref()"
      [path]="path() ?? ''"
      [canRestore]="can().restore"
      [canRemove]="can().remove"
    />
  `,
})
export class RepositoryTrash {
  private readonly api = inject(TrashApi);
  private readonly session = inject(SessionStore);
  private readonly router = inject(Router);

  /** Route parameters and the query parameter `path`, bound by the router's component input binding. */
  readonly project = input.required<string>();
  readonly key = input.required<string>();
  readonly path = input<string | undefined>(undefined);

  protected readonly ref = computed(() => repoRef(this.project(), this.key()));
  protected readonly searchLabel = $localize`:@@trash.filter:Folder or path`;

  private readonly settings = resource({ loader: () => this.api.settings() });
  /** What the caller may do with the repository's deletions (R-UI-005): one batched check, cached by the session. */
  private readonly allowed = resource({
    params: () => this.ref(),
    loader: async ({ params }) => {
      const [deploy, del, manage] = await this.session.check([
        { repository: params, action: 'deploy' },
        { repository: params, action: 'delete' },
        { repository: params, action: 'manage' },
      ]);
      return { restore: !!deploy && !!del, remove: !!del || !!manage };
    },
  });
  protected readonly can = computed(
    () => valueOf(this.allowed) ?? { restore: false, remove: false },
  );

  protected readonly description = computed(() => {
    const s = valueOf(this.settings);
    const key = this.key();
    if (!s) return '';
    if (!s.enabled) {
      return $localize`:@@trash.description.off:The trash can is off: a deletion in ${key}:key: is final. What it still holds stays until its time runs out.`;
    }
    if (s.retentionDays === 0)
      return $localize`:@@trash.description.next-run:What was deleted in ${key}:key:, until the next cleanup removes it for good.`;
    return s.retentionDays === 1
      ? $localize`:@@trash.description.one:What was deleted in ${key}:key:, kept for 1\u00a0day before it is removed for good.`
      : $localize`:@@trash.description:What was deleted in ${key}:key:, kept for ${s.retentionDays}:days:\u00a0days before it is removed for good.`;
  });

  /** A folder or a path, typed: the list's filter, kept in the address. */
  protected filter(text: string): void {
    const path = text
      .split('/')
      .filter((s) => s !== '')
      .join('/');
    void this.router.navigate([], {
      queryParams: { path: path || null },
      queryParamsHandling: 'merge',
      replaceUrl: true,
    });
  }
}
