import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { CiApi, CiIssuer, CiViewFilters, CiViewPipelineReach, CiViewRepository } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { ErrorNotice } from '../../shared/error-notice';
import { PagedResource, asApiError } from '../../shared/paged-resource';
import { Checkbox } from '../../shared/ui/checkbox';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { FilterPanel } from '../../shared/ui/filter-panel';
import { Help } from '../../shared/ui/help';
import { ListChip, ListHead } from '../../shared/ui/list-head';
import { NoValue } from '../../shared/ui/no-value';
import { actionsText, pipelineName } from './ci-view-model';

/** The filters a link may set: a pipeline's row links to all its repositories (R-UI-279). */
export interface RepositoryLinkFilters {
  readonly pipeline?: string;
}

/** A pipeline key as a reader recognises it in a chip: its issuer and what it pins (`issuer|kind|claim|values|ref|env`). */
export function pipelineKeyLabel(key: string): string {
  const [issuer = '', , , values = '', ref = ''] = key.split('|');
  return [issuer, values, ref].filter((s) => s !== '').join(' · ');
}

/**
 * The tab Repositories of the CI view (R-CI-036, R-UI-279): each repository with the pipelines that reach it and what each may do there,
 * the first ten with a link to all of them in the tab Pipelines; an `internal` repository says that every token of a private issuer
 * reads it (R-AUTHZ-030, H-1052 of the visibility page); a public issuer's does not. The list reads itself again while it is seen (R-UI-213).
 */
@Component({
  selector: 'quader-ci-repository-reach-list',
  imports: [Checkbox, DataTable, ErrorNotice, FilterPanel, Help, ListHead, NoValue, RouterLink, SelectField, TextField],
  template: `
    <quader-list-head
      [searchLabel]="searchLabel"
      [search]="applied().q ?? ''"
      (searchChange)="searchFor($event)"
      [chips]="chips()"
      (removeChip)="removeChip($event)"
      [(filtersOpen)]="panelOpen"
      [controls]="panel.panelId"
    />
    <quader-filter-panel #panel [(open)]="panelOpen" [activeCount]="chips().length" (apply)="apply()" (clearAll)="clear()" (dismissed)="restage()">
      <quader-select-field i18n-label="@@ci.view.f.issuer" label="Issuer" name="issuer" [options]="issuerOptions()" [(value)]="issuer" />
      <quader-text-field width="name" i18n-label="@@ci.view.f.project" label="Project" name="project" [(value)]="project" />
      <quader-checkbox [checked]="writesOnly()" (checkedChange)="writesOnly.set($event)" i18n="@@ci.view.f.writes">Writes only</quader-checkbox>
    </quader-filter-panel>

    @if (issuersError(); as e) {
      <quader-error-notice [error]="e" />
    }
    <quader-data-table
      [caption]="caption"
      [columns]="columns"
      [loaded]="list.loaded()"
      [loading]="list.loading() && !list.error()"
      loadingText="Loading the repositories."
      i18n-loadingText="@@ci.reach.loading"
      [error]="list.error()"
      (retry)="list.reload()"
      [empty]="list.items().length === 0"
      [emptyText]="filtered() ? noMatch : noRepository"
      [hasMore]="list.hasMore()"
      (more)="list.more()"
    >
      @for (r of list.items(); track r.repository) {
        <tr>
          <th scope="row">
            <a [routerLink]="repositoryLink(r)" translate="no">{{ r.repository }}</a>
            <span class="secondary"><span translate="no">{{ r.format }}</span> · {{ classLabel(r.class) }}</span>
          </th>
          <td>
            @for (p of r.pipelines; track p.key) {
              <span class="pipeline-line">
                <a [routerLink]="[]" [queryParams]="{ tab: 'pipelines', repository: r.repository }" translate="no">{{ name(p) }}</a>
                <span class="secondary"><span translate="no">{{ p.issuer }}</span> · <span translate="no">{{ actions(p.actions) }}</span></span>
              </span>
            }
            @if (r.pipelineCount > r.pipelines.length) {
              <a class="whole" [routerLink]="[]" [queryParams]="{ tab: 'pipelines', repository: r.repository }" i18n="@@ci.reach.all-pipelines"
                >{r.pipelineCount, plural, =1 {The pipeline} other {All {{ r.pipelineCount }}&nbsp;pipelines}}</a
              >
            }
            @if (r.everyPrivateCiToken) {
              <span class="pipeline-line">
                <span class="every"><span i18n="@@ci.reach.every-token">Every token of your own CI: read</span><quader-help [text]="everyHelp" [about]="everyName" /></span>
              </span>
            }
            @if (r.pipelines.length === 0 && !r.everyPrivateCiToken) {
              <quader-no-value />
            }
          </td>
          <td>
            @if (r.actions.length > 0) {
              <span translate="no">{{ actions(r.actions) }}</span>
            } @else if (r.everyPrivateCiToken) {
              <span translate="no">read</span>
            } @else {
              <quader-no-value />
            }
          </td>
        </tr>
      }
    </quader-data-table>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    th {
      overflow-wrap: anywhere;
    }
    :is(th, td) .secondary {
      margin-block-start: var(--quader-space-2);
    }
    .pipeline-line {
      display: block;
      overflow-wrap: anywhere;
    }
    .pipeline-line + .pipeline-line,
    .pipeline-line + .whole,
    .whole + .pipeline-line {
      margin-block-start: var(--quader-space-3);
    }
    .whole {
      display: block;
    }
    .every {
      white-space: nowrap;
    }
  `,
})
export class RepositoryReachList {
  /** A filter the page's link sets (`?pipeline=`): a pipeline's row links to all its repositories. */
  readonly linked = input<RepositoryLinkFilters>({});

  private readonly api = inject(CiApi);

  protected readonly list = new PagedResource<CiViewRepository>((r) => r.repository, 50);
  protected readonly panelOpen = signal(false);
  protected readonly issuers = signal<readonly CiIssuer[]>([]);
  protected readonly issuersError = signal<ApiError | null>(null);
  protected readonly issuer = signal('');
  protected readonly project = signal('');
  protected readonly writesOnly = signal(false);
  private readonly pipeline = signal('');
  private readonly q = signal('');
  protected readonly applied = signal<CiViewFilters>({});

  protected readonly searchLabel = $localize`:@@ci.reach.search:Filter repositories`;
  protected readonly caption = $localize`:@@ci.reach.caption:Repositories and the pipelines that reach them`;
  protected readonly noRepository = $localize`:@@ci.reach.empty-none:No pipeline reaches a repository.`;
  protected readonly noMatch = $localize`:@@ci.reach.empty:No repository matches.`;
  protected readonly everyName = $localize`:@@ci.reach.every-token:Every token of your own CI: read`;
  protected readonly everyHelp = $localize`:@@ci.reach.every-help:The repository is internal: every token of your organization's own CI reads it, whatever its mappings grant; a token of a public CI, such as gitlab.com or github.com, does not. Make it private to keep it from the pipelines a policy does not name.`;
  protected readonly filtered = computed(() => Object.values(this.applied()).some((v) => v !== undefined && v !== '' && v !== false));
  protected readonly columns: readonly TableColumn[] = [
    { id: 'repository', label: $localize`:@@ci.reach.col.repository:Repository` },
    {
      id: 'pipelines',
      label: $localize`:@@ci.reach.col.pipelines:Pipelines`,
      prefer: true,
      help: $localize`:@@ci.reach.col.pipelines-help:The pipelines whose mappings give something here, with what each may do.`,
    },
    { id: 'actions', label: $localize`:@@ci.reach.col.actions:Together` },
  ];
  protected readonly issuerOptions = computed<readonly SelectOption[]>(() => [
    { value: '', label: $localize`:@@ci.view.f.any:Any` },
    ...this.issuers().map((i) => ({ value: i.name, label: i.name })),
  ]);
  protected readonly chips = computed<readonly ListChip[]>(() => {
    const a = this.applied();
    const out: ListChip[] = [];
    if (a.pipeline) out.push({ key: 'pipeline', label: $localize`:@@ci.reach.f.pipeline:Pipeline`, value: pipelineKeyLabel(a.pipeline) });
    if (a.issuer) out.push({ key: 'issuer', label: $localize`:@@ci.view.f.issuer:Issuer`, value: a.issuer });
    if (a.project) out.push({ key: 'project', label: $localize`:@@ci.view.f.project:Project`, value: a.project });
    if (a.writes) out.push({ key: 'writes', label: $localize`:@@ci.view.f.writes:Writes only`, value: $localize`:@@ci.view.f.yes:Yes` });
    return out;
  });

  protected readonly name = (p: CiViewPipelineReach): string => pipelineName(p);
  protected readonly actions = actionsText;

  constructor() {
    effect(() => {
      const l = this.linked();
      untracked(() => {
        this.pipeline.set(l.pipeline ?? '');
        void this.apply();
      });
    });
    void this.api.listIssuers().then(
      (list) => this.issuers.set(list),
      (e: unknown) => this.issuersError.set(asApiError(e)),
    );
    live({ reload: () => this.list.refresh(), every: () => LIVE_SLOW_MS });
  }

  protected classLabel(c: CiViewRepository['class']): string {
    switch (c) {
      case 'remote':
        return $localize`:@@ci.reach.remote:remote`;
      case 'virtual':
        return $localize`:@@ci.reach.virtual:virtual`;
      default:
        return $localize`:@@ci.reach.local:local`;
    }
  }

  protected repositoryLink(r: CiViewRepository): string[] {
    const [project = '', key = ''] = r.repository.split('/');
    // The upstream project's repositories have their page in the administration (R-REPO-071).
    return project === 'upstream' ? ['/admin', 'upstream', key] : ['/projects', project, 'repositories', key];
  }

  protected async apply(): Promise<void> {
    const t = (s: string): string | undefined => s.trim() || undefined;
    const filters: CiViewFilters = {
      pipeline: t(this.pipeline()),
      issuer: t(this.issuer()),
      project: t(this.project()),
      writes: this.writesOnly() || undefined,
      q: t(this.q()),
    };
    this.applied.set(filters);
    await this.list.start(this.api.viewRepositories(filters));
  }

  protected searchFor(text: string): void {
    this.restage();
    this.q.set(text);
    void this.apply();
  }

  protected restage(): void {
    const a = this.applied();
    this.issuer.set(a.issuer ?? '');
    this.project.set(a.project ?? '');
    this.writesOnly.set(a.writes === true);
  }

  protected removeChip(chip: ListChip): void {
    this.restage();
    if (chip.key === 'pipeline') this.pipeline.set('');
    if (chip.key === 'issuer') this.issuer.set('');
    if (chip.key === 'project') this.project.set('');
    if (chip.key === 'writes') this.writesOnly.set(false);
    void this.apply();
  }

  protected clear(): void {
    this.pipeline.set('');
    this.issuer.set('');
    this.project.set('');
    this.writesOnly.set(false);
    void this.apply();
  }
}
