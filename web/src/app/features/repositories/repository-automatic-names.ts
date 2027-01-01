import { Component, computed, inject, input, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ClaimsApi } from '../../api/claims-api';
import { repoRef } from '../../api/repositories-api';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { repositoryCommands } from '../../core/project-links';
import { SessionStore } from '../../core/session-store';
import { formatCount } from '../../shared/format-count';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { ListHead } from '../../shared/ui/list-head';
import { PageHeader } from '../../shared/ui/page-header';
import { AutomaticNames, newestFirst } from './automatic-names';
import { holdsGlobal, holdsWithheld, rowsOf } from './names-model';

/** How many names the page shows at a time; **Load more** shows as many again. */
const PAGE = 50;

/**
 * Every name a first publish claimed in a repository, `/projects/<project>/repositories/<key>/names` (R-UI-087, Q-UI-143400), reached from
 * the section **Names** of its settings, which shows the newest of them: the newest first, narrowed by a part of the name, each removable by
 * who may change the claims. The server answers all of them at once, so the page reads them only when the claims changed.
 */
@Component({
  selector: 'quader-repository-automatic-names',
  imports: [AutomaticNames, ListHead, PageHeader, RouterLink],
  template: `
    <quader-page-header [heading]="heading" [description]="description()" />
    <p><a [routerLink]="settings()" fragment="names" i18n="@@repo.names.auto.back">Names claimed by hand</a></p>
    @if (claims()?.locked) {
      <p class="hint" data-testid="names-global-locked" i18n="@@repo.names.global-locked">
        A claim here applies in every virtual repository, so only an administrator changes the names of this repository.
      </p>
    }
    <quader-list-head [searchLabel]="searchLabel" [filters]="false" [search]="search()" (searchChange)="filter($event)" />
    <quader-automatic-names
      [repository]="ref()"
      [names]="shown()"
      [removable]="removable()"
      [loaded]="claims() !== undefined"
      [loading]="read.isLoading() && claims() === undefined"
      [error]="failure()"
      [hasMore]="matching().length > shown().length"
      [emptyText]="emptyText()"
      (more)="size.set(size() + page)"
      (retry)="failure.retry()"
      (removed)="read.reload()"
    />
  `,
})
export class RepositoryAutomaticNames {
  private readonly api = inject(ClaimsApi);
  private readonly session = inject(SessionStore);

  /** Route parameters, bound by the router's component input binding. */
  readonly project = input.required<string>();
  readonly key = input.required<string>();

  protected readonly heading = $localize`:@@repo.names.auto.heading:Names claimed by a first publish`;
  protected readonly searchLabel = $localize`:@@repo.names.auto.search:Name`;
  protected readonly page = PAGE;

  protected readonly ref = computed(() => repoRef(this.project(), this.key()));
  protected readonly settings = computed(() => [...repositoryCommands(this.ref()), 'settings']);
  protected readonly search = signal('');
  protected readonly size = signal(PAGE);

  /** The last answer, kept while the claims' tag stands. */
  private last: { ref: string; etag: string; names: ReturnType<typeof newestFirst> } | null = null;
  protected readonly read = resource({
    params: () => this.ref(),
    loader: async ({ params }) => {
      const { value, etag } = await this.api.get(params);
      if (this.last?.ref !== params || this.last.etag !== etag) {
        this.last = { ref: params, etag, names: value.auto.count === 0 ? [] : newestFirst(await this.api.auto(params)) };
      }
      return {
        names: this.last.names,
        locked: holdsGlobal(value.claims) && !this.session.has('repositories:write-config'),
        withheld: holdsWithheld(rowsOf(value.claims)),
      };
    },
  });
  protected readonly claims = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);

  private readonly manage = resource({
    params: () => this.ref(),
    loader: async ({ params }) => (await this.session.check([{ repository: params, action: 'manage' }]))[0] === true,
  });
  protected readonly removable = computed(() => {
    const c = this.claims();
    return valueOf(this.manage) === true && c !== undefined && !c.locked && !c.withheld;
  });

  protected readonly matching = computed(() => {
    const part = this.search().toLowerCase();
    return (this.claims()?.names ?? []).filter((c) => c.pattern.toLowerCase().includes(part));
  });
  protected readonly shown = computed(() => this.matching().slice(0, this.size()));

  protected readonly description = computed(() => {
    const n = this.claims()?.names.length;
    const key = this.key();
    if (n === undefined) return '';
    return n === 1
      ? $localize`:@@repo.names.auto.description-one:1\u00a0name of ${key}:key:. Its claim keeps it for this repository in the virtual repositories.`
      : $localize`:@@repo.names.auto.description:${formatCount(n)}:count:\u00a0names of ${key}:key:. Their claims keep them for this repository in the virtual repositories.`;
  });
  protected readonly emptyText = computed(() =>
    this.search() ? $localize`:@@repo.names.auto.no-match:No name matches.` : $localize`:@@repo.names.auto.none:No name was claimed by a first publish.`,
  );

  constructor() {
    live({ reload: () => void this.read.reload(), every: () => (this.claims() !== undefined ? LIVE_SLOW_MS : null) });
  }

  protected filter(text: string): void {
    this.search.set(text);
    this.size.set(PAGE);
  }
}
