import { Component, computed, inject, input } from '@angular/core';
import { Router } from '@angular/router';
import { PageHeader } from '../../shared/ui/page-header';
import { TabContent, TabGroup, TabPage } from '../../shared/ui/tabs';
import { IssuancesPage } from './issuances-page';
import { IssuerList } from './issuer-list';
import { PipelineLinkFilters, PipelineList } from './pipeline-list';
import { ProviderList } from './provider-list';
import { RepositoryLinkFilters, RepositoryReachList } from './repository-reach-list';

/** The tabs of the CI view, in this order; the query parameter `tab` names the open one. */
export const CI_VIEW_TABS = ['pipelines', 'repositories', 'issuers', 'issuances', 'providers'] as const;
export type CiViewTab = (typeof CI_VIEW_TABS)[number];

/**
 * The CI view (R-CI-036, R-UI-279), the owner's "Es muss eine CI-Sicht geben, bei der man Instanzweit sehen kann, welche Befugnisse in
 * welchen Pipelines freigeschaltet sind": every pipeline with what its mappings give, every repository with the pipelines that reach it,
 * and the issuers, the issued tokens and the provider connections beside them. The tab and a link's filter show in the address (`?tab=`, `?repository=`,
 * `?pipeline=`), so a link opens the tab filtered.
 */
@Component({
  selector: 'quader-ci-view',
  imports: [IssuancesPage, IssuerList, PageHeader, PipelineList, ProviderList, RepositoryReachList, TabContent, TabGroup, TabPage],
  template: `
    <quader-page-header heading="CI identity" i18n-heading="@@ci.issuers.heading" />
    <quader-tab-group [selectedIndex]="index()" (selectedIndexChange)="select($event)">
      <quader-tab label="Pipelines" i18n-label="@@ci.view.tab.pipelines">
        <ng-template quaderTabContent>
          <p class="hint" i18n="@@ci.view.hint">
            What the pipelines of every CI system may do: each mapping's policies, groups and inline grants resolved to the repositories they reach.
          </p>
          <quader-ci-pipeline-list [linked]="pipelineLink()" />
        </ng-template>
      </quader-tab>
      <quader-tab label="Repositories" i18n-label="@@ci.view.tab.repositories">
        <ng-template quaderTabContent>
          <p class="hint" i18n="@@ci.reach.hint">Who may read or write each repository from a pipeline.</p>
          <quader-ci-repository-reach-list [linked]="repositoryLink()" />
        </ng-template>
      </quader-tab>
      <quader-tab label="Issuers" i18n-label="@@ci.view.tab.issuers">
        <ng-template quaderTabContent>
          <quader-ci-issuer-list />
        </ng-template>
      </quader-tab>
      <quader-tab label="Issuances" i18n-label="@@ci.view.tab.issuances">
        <ng-template quaderTabContent>
          <quader-ci-issuances-page />
        </ng-template>
      </quader-tab>
      <quader-tab label="Provider connections" i18n-label="@@ci.view.tab.providers">
        <ng-template quaderTabContent>
          <quader-ci-provider-list />
        </ng-template>
      </quader-tab>
    </quader-tab-group>
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .hint {
      margin-block: var(--quader-space-4) var(--quader-space-3);
    }
  `,
})
export class CiView {
  /** Query parameter `tab`. */
  readonly tab = input<string | undefined>();
  /** Query parameter `repository`: the Pipelines tab filtered by a repository (a link of the Repositories tab). */
  readonly repository = input<string | undefined>();
  /** Query parameter `issuer`: the Pipelines tab filtered by an issuer. */
  readonly issuer = input<string | undefined>();
  /** Query parameter `pipeline`: the Repositories tab filtered by a pipeline (a link of a pipeline's row). */
  readonly pipeline = input<string | undefined>();

  private readonly router = inject(Router);

  protected readonly index = computed(() => Math.max(0, CI_VIEW_TABS.indexOf((this.tab() ?? 'pipelines') as CiViewTab)));
  protected readonly pipelineLink = computed<PipelineLinkFilters>(() => ({ repository: this.repository(), issuer: this.issuer() }));
  protected readonly repositoryLink = computed<RepositoryLinkFilters>(() => ({ pipeline: this.pipeline() }));

  /** A tab chosen by hand opens unfiltered: a link's filter belongs to the tab it was made for. */
  protected select(index: number): void {
    if (index === this.index()) return;
    void this.router.navigate([], { queryParams: { tab: CI_VIEW_TABS[index] }, replaceUrl: true });
  }
}
