import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { CiApi, CiIssuer, CiMapping, CiViewFilters, CiViewGrant, CiViewMapping, CiViewPipeline } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { AgentForms, rowConfirmation } from '../../shared/agent-fill';
import { Confirm } from '../../shared/confirm-dialog';
import { managedConfirmLine, withManagedLine } from '../../shared/managed-by';
import { ErrorNotice } from '../../shared/error-notice';
import { PagedResource, asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Checkbox } from '../../shared/ui/checkbox';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { QuaderDialog } from '../../shared/ui/dialog';
import { FilterPanel } from '../../shared/ui/filter-panel';
import { Help } from '../../shared/ui/help';
import { ListChip, ListHead } from '../../shared/ui/list-head';
import { NoValue } from '../../shared/ui/no-value';
import { TimeAgo } from '../../shared/ui/time-ago';
import { UnconfirmedNote, unconfirmedNoteText } from './ci-common';
import { tierLabel } from './ci-model';
import { ciKindLabel } from './ci-system-names';
import { InlineActionsDialog, InlineActionsData, MappingEditorData, MappingEditorDialog, saveMapping } from './ci-view-dialogs';
import { actionsText, derivedNotes, grantSource, mappingInputOf, pipelineName, pipelinePins, reachText, withoutGrant, withoutSelector } from './ci-view-model';

/** The pipelines of one issuer, as one table of the tab. */
interface IssuerGroup {
  readonly issuer: string;
  readonly kind: string;
  readonly items: readonly CiViewPipeline[];
}

/** The filters a link may set: the Repositories tab links a repository's pipelines here (R-UI-279). */
export interface PipelineLinkFilters {
  readonly repository?: string;
  readonly issuer?: string;
}

/**
 * The tab Pipelines of the CI view (R-CI-036, R-UI-279): every mapping of every issuer grouped into the pipelines its condition pins,
 * one table per issuer whose columns line up with the others' (R-UI-277). A row says what its grants give together and on how many
 * repositories; opened, it lists each mapping with each grant, its actions and the first repositories, and links to the whole in the
 * tab Repositories. The edits are the mappings' own: enable, disable and delete at the row's end, an inline grant's actions, a repository
 * of it and a grant at the grant's end, the full editor as a dialog, each the PUT or DELETE with the ETag the row was read with. The list
 * reads itself again while it is seen (R-UI-213).
 */
@Component({
  selector: 'quader-ci-pipeline-list',
  imports: [
    Busy,
    CdkMenu,
    CdkMenuItem,
    CdkMenuTrigger,
    Checkbox,
    DataTable,
    ErrorNotice,
    FilterPanel,
    Help,
    ListHead,
    NoValue,
    RouterLink,
    SelectField,
    TextField,
    TimeAgo,
    UnconfirmedNote,
  ],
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
      <quader-text-field width="name" i18n-label="@@ci.view.f.repository" label="Repository" name="repository" [(value)]="repository" />
      <quader-checkbox [checked]="writesOnly()" (checkedChange)="writesOnly.set($event)" i18n="@@ci.view.f.writes">Writes only</quader-checkbox>
    </quader-filter-panel>

    @if (actionError(); as e) {
      <quader-error-notice [error]="e" />
    }
    @if (list.error(); as e) {
      <quader-error-notice [error]="e" (retry)="list.reload()" />
    }
    @if (groups().length === 0) {
      <quader-data-table
        [caption]="caption"
        [columns]="columns()"
        [loaded]="list.loaded()"
        [loading]="list.loading() && !list.error()"
        loadingText="Loading the pipelines."
        i18n-loadingText="@@ci.view.loading"
        [empty]="true"
        [emptyText]="filtered() ? noMatch : noPipeline"
      />
    } @else {
      @for (g of groups(); track g.issuer; let last = $last) {
        <section class="issuer-group" [attr.aria-labelledby]="'ci-view-' + g.issuer">
          <h3 [id]="'ci-view-' + g.issuer">
            <a [routerLink]="['/admin/ci', g.issuer]" translate="no">{{ g.issuer }}</a>
            <span class="kind">{{ kindLabel(g.kind) }}</span>
          </h3>
          <quader-data-table
            group="ci-pipelines"
            [caption]="captionOf(g)"
            [columns]="columns()"
            [loaded]="true"
            [loading]="last && list.loading()"
            loadingText="Loading the pipelines."
            i18n-loadingText="@@ci.view.loading"
            [empty]="false"
            [hasMore]="last && list.hasMore()"
            (more)="list.more()"
          >
            @for (p of g.items; track p.key) {
              <tr>
                <th scope="row">
                  <div class="name-cell">
                    <button
                      type="button"
                      class="btn btn-tertiary btn-icon on-line"
                      [attr.aria-expanded]="isOpen(p)"
                      [attr.aria-controls]="rowId(p)"
                      [attr.aria-label]="openLabel(p)"
                      (click)="toggle(p)"
                    >
                      <span class="material-icons expand-chevron" aria-hidden="true">expand_more</span>
                    </button>
                    <span class="name-text">
                      <span translate="no">{{ name(p) }}</span>
                      @if (pins(p); as pins) {
                        <span class="secondary" translate="no">{{ pins }}</span>
                      }
                    </span>
                  </div>
                </th>
                <td>
                  @for (m of p.mappings; track m.mapping.tier + m.mapping.name) {
                    <span class="mapping-line">
                      <span translate="no">{{ mappingName(m) }}</span>
                      @if (!m.mapping.enabled) {
                        <span class="badge"><span class="material-icons" aria-hidden="true">block</span><ng-container i18n="@@ci.mappings.disabled">Disabled</ng-container></span>
                      }
                      @if (m.mapping.suspended) {
                        <span class="badge"><span class="material-icons" aria-hidden="true">pause_circle</span><ng-container i18n="@@ci.mappings.suspended">Suspended</ng-container></span>
                      }
                      @if (m.mapping.unconfirmedProtection; as note) {
                        <span class="badge"
                          ><span class="help-anchor" i18n="@@ci.view.unconfirmed">Unconfirmed</span
                          ><quader-help [text]="noteText(note)" [about]="unconfirmedName"
                        /></span>
                      }
                    </span>
                  }
                </td>
                <td>
                  @if (p.actions.length > 0) {
                    <span translate="no">{{ actions(p.actions) }}</span>
                  } @else {
                    <quader-no-value />
                  }
                  <span class="secondary">{{ reach(p.repositoryCount, p.templated) }}</span>
                </td>
                <td>
                  @if (p.lastExchangeAt; as at) {
                    <quader-time-ago [at]="at" absolute="title" />
                  } @else {
                    <quader-no-value />
                  }
                </td>
                @if (writable()) {
                  <td class="actions">
                    <button quaderBusy class="btn btn-tertiary btn-icon" type="button" [attr.aria-label]="actionsLabel(p)" [cdkMenuTriggerFor]="rowMenu">
                      <span class="material-icons" aria-hidden="true">more_vert</span>
                    </button>
                    <ng-template #rowMenu>
                      <div class="menu" cdkMenu>
                        @for (m of p.mappings; track m.mapping.tier + m.mapping.name; let first = $first) {
                          @if (p.mappings.length > 1) {
                            <div class="menu-heading" [class.divided]="!first" translate="no">{{ mappingName(m) }}</div>
                          }
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="edit(m)" i18n="@@ci.view.edit">Edit</button>
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="setEnabled(m, !m.mapping.enabled)">
                            @if (m.mapping.enabled) {
                              <ng-container i18n="@@ci.view.disable">Disable</ng-container>
                            } @else {
                              <ng-container i18n="@@ci.view.enable">Enable</ng-container>
                            }
                          </button>
                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="remove(m)" i18n="@@ci.mappings.delete">Delete</button>
                        }
                      </div>
                    </ng-template>
                  </td>
                }
              </tr>
              <tr class="expansion">
                <td [attr.colspan]="columns().length">
                  <div [id]="rowId(p)" class="collapse-region" [class.open]="isOpen(p)">
                    <div>
                      @if (isOpen(p)) {
                        <div class="fold">
                          @for (m of p.mappings; track m.mapping.tier + m.mapping.name) {
                            <section class="mapping-block" [attr.aria-label]="mappingName(m)">
                              <p class="mapping-head">
                                <span translate="no">{{ mappingName(m) }}</span>
                                <span class="secondary">{{ tier(m.mapping.tier) }} · <ng-container i18n="@@ci.view.priority">priority {{ m.mapping.priority }}</ng-container></span>
                              </p>
                              @if (m.mapping.unconfirmedProtection; as note) {
                                <quader-ci-unconfirmed-note [note]="note" />
                              }
                              @if (m.mapping.options.allowUnprotectedRefs) {
                                <p class="note-line"><span class="material-icons" aria-hidden="true">warning</span><span i18n="@@ci.view.unprotected">Writes from unprotected refs too.</span></p>
                              }
                              <!-- What follows the job's subject (R-CI-024): the view counts none of it and says so. -->
                              @for (note of derived(m.mapping.grants); track note) {
                                <p class="note-line" data-testid="ci-view-derived"><span class="material-icons" aria-hidden="true">person</span><span>{{ note }}</span></p>
                              }
                              <ul class="grant-list">
                                @for (g of m.grants; track g.kind + (g.policy ?? '') + (g.group ?? '') + (g.ordinal ?? '') + g.actions.join()) {
                                  <li class="grant-row">
                                    <span class="grant-text">
                                      <span><span translate="no">{{ source(g) }}</span>: <span translate="no">{{ actions(g.actions) }}</span></span>
                                      <span class="secondary">
                                        @if (g.templated) {
                                          <span translate="no">{{ g.selectors.join(', ') }}</span> ·
                                        }
                                        @if (g.repositories.length > 0) {
                                          <span translate="no">{{ repositoryNames(g) }}</span>
                                          @if (g.repositoryCount > g.repositories.length) {
                                            <ng-container i18n="@@ci.view.and-more">and {{ g.repositoryCount - g.repositories.length }}&nbsp;more</ng-container>
                                          }
                                        } @else {
                                          {{ reach(g.repositoryCount, g.templated) }}
                                        }
                                        @if (g.narrowed) {
                                          · <ng-container i18n="@@ci.view.narrowed">some packages or paths</ng-container>
                                        }
                                      </span>
                                    </span>
                                    @if (writable()) {
                                      <button class="btn btn-tertiary btn-icon on-line" type="button" [attr.aria-label]="grantActionsLabel(m, g)" [cdkMenuTriggerFor]="grantMenu">
                                        <span class="material-icons" aria-hidden="true">more_vert</span>
                                      </button>
                                      <ng-template #grantMenu>
                                        <div class="menu" cdkMenu>
                                          @if (g.kind === 'inline') {
                                            <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="changeActions(m, g)" i18n="@@ci.view.change-actions">Change actions</button>
                                            @if (g.selectors.length > 1) {
                                              @for (sel of g.selectors; track sel) {
                                                <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="removeSelector(m, g, sel)"
                                                  ><ng-container i18n="@@ci.view.remove-repository">Remove</ng-container>&ngsp;<span translate="no">{{ sel }}</span></button
                                                >
                                              }
                                            }
                                          }
                                          <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="removeGrant(m, g)" i18n="@@ci.view.remove-grant">Remove grant</button>
                                        </div>
                                      </ng-template>
                                    }
                                  </li>
                                } @empty {
                                  <li class="grant-row muted" i18n="@@ci.view.no-grant">No grant reaches a repository.</li>
                                }
                              </ul>
                            </section>
                          }
                          @if (p.repositoryCount > 0) {
                            <a class="whole" [routerLink]="[]" [queryParams]="{ tab: 'repositories', pipeline: p.key }" i18n="@@ci.view.all-repositories"
                              >{p.repositoryCount, plural, =1 {The repository of this pipeline} other {All {{ p.repositoryCount }}&nbsp;repositories of this pipeline}}</a
                            >
                          }
                        </div>
                      }
                    </div>
                  </div>
                </td>
              </tr>
            }
          </quader-data-table>
        </section>
      }
    }
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .issuer-group + .issuer-group {
      margin-block-start: var(--quader-space-6);
    }
    h3 {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: var(--quader-space-2);
      margin: var(--quader-space-4) 0 var(--quader-space-2);
      font: var(--quader-type-title-small);
      overflow-wrap: anywhere;
    }
    h3 .kind {
      color: var(--quader-text-muted);
      font: var(--quader-type-body-medium);
    }
    .name-cell {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    .name-cell > .btn {
      flex: none;
    }
    .name-text {
      min-inline-size: 0;
      overflow-wrap: break-word;
    }
    /* A cell's second line: muted, a space below the first. */
    :is(th, td) .secondary {
      margin-block-start: var(--quader-space-2);
    }
    .mapping-line {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1) var(--quader-space-2);
      overflow-wrap: break-word;
    }
    .mapping-line + .mapping-line {
      margin-block-start: var(--quader-space-2);
    }
    .badge {
      white-space: nowrap;
    }
    tr.expansion > td {
      padding: 0;
      border-block-end: 0;
    }
    .fold {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-4);
      padding: var(--quader-space-2) var(--quader-space-4) var(--quader-space-4) var(--quader-space-8);
    }
    .mapping-head {
      margin: 0 0 var(--quader-space-2);
      font-weight: 600;
      overflow-wrap: anywhere;
    }
    .mapping-head .secondary {
      font-weight: 400;
    }
    .note-line {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin: 0 0 var(--quader-space-2);
      color: var(--quader-text-muted);
    }
    .note-line .material-icons {
      font-size: 1.125rem;
    }
    .grant-list {
      margin: 0;
      padding: 0;
      list-style: none;
      border-block-start: 1px solid var(--quader-border);
    }
    .grant-row {
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: var(--quader-space-3);
      padding: var(--quader-space-2) 0;
      border-block-end: 1px solid var(--quader-border);
    }
    .grant-row > .btn {
      flex: none;
    }
    .grant-text {
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
    .menu-heading {
      padding: var(--quader-space-2) var(--quader-space-3) var(--quader-space-1);
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
      overflow-wrap: anywhere;
    }
    .menu-heading.divided {
      border-block-start: 1px solid var(--quader-border);
      margin-block-start: var(--quader-space-1);
    }
    @media (max-width: 40rem) {
      .fold {
        padding-inline-start: var(--quader-space-4);
      }
    }
  `,
})
export class PipelineList {
  /** A filter the page's link sets (`?repository=`, `?issuer=`): the Repositories tab's link to the whole. */
  readonly linked = input<PipelineLinkFilters>({});

  private readonly api = inject(CiApi);
  private readonly dialog = inject(QuaderDialog);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly session = inject(SessionStore);
  private readonly router = inject(Router);

  protected readonly list = new PagedResource<CiViewPipeline>((p) => p.key, 50);
  protected readonly panelOpen = signal(false);
  protected readonly actionError = signal<ApiError | null>(null);
  protected readonly issuers = signal<readonly CiIssuer[]>([]);
  protected readonly issuer = signal('');
  protected readonly project = signal('');
  protected readonly repository = signal('');
  protected readonly writesOnly = signal(false);
  private readonly q = signal('');
  protected readonly applied = signal<CiViewFilters>({});
  private readonly open = signal<ReadonlySet<string>>(new Set());

  protected readonly writable = computed(() => this.session.has('ci:write'));
  protected readonly searchLabel = $localize`:@@ci.view.search:Filter pipelines`;
  protected readonly caption = $localize`:@@ci.view.caption:Pipelines`;
  protected readonly noPipeline = $localize`:@@ci.view.empty-none:No mapping yet, so no pipeline receives a token.`;
  protected readonly noMatch = $localize`:@@ci.view.empty:No pipeline matches.`;
  protected readonly filtered = computed(() => Object.values(this.applied()).some((v) => v !== undefined && v !== '' && v !== false));
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    {
      id: 'pipeline',
      label: $localize`:@@ci.view.col.pipeline:Pipeline`,
      prefer: true,
      help: $localize`:@@ci.view.col.pipeline-help:What the mappings pin: a repository, every repository of a group, organisation or workspace, or nothing. Mappings that pin the same repository, ref and environment are one pipeline.`,
    },
    { id: 'mappings', label: $localize`:@@ci.view.col.mappings:Mappings`, wrap: true },
    {
      id: 'grants',
      label: $localize`:@@ci.view.col.grants:Grants`,
      wrap: true,
      help: $localize`:@@ci.view.col.grants-help:What the mappings give together, through their policies, their groups and their inline grants, and on how many repositories.`,
    },
    { id: 'last', label: $localize`:@@ci.view.col.last:Last exchange`, wrap: true },
    ...(this.writable() ? [{ id: 'actions', label: $localize`:@@ci.view.col.actions:Actions`, hideLabel: true }] : []),
  ]);
  protected readonly issuerOptions = computed<readonly SelectOption[]>(() => [
    { value: '', label: $localize`:@@ci.view.f.any:Any` },
    ...this.issuers().map((i) => ({ value: i.name, label: i.name })),
  ]);
  protected readonly chips = computed<readonly ListChip[]>(() => {
    const a = this.applied();
    const out: ListChip[] = [];
    if (a.issuer) out.push({ key: 'issuer', label: $localize`:@@ci.view.f.issuer:Issuer`, value: a.issuer });
    if (a.project) out.push({ key: 'project', label: $localize`:@@ci.view.f.project:Project`, value: a.project });
    if (a.repository) out.push({ key: 'repository', label: $localize`:@@ci.view.f.repository:Repository`, value: a.repository });
    if (a.writes) out.push({ key: 'writes', label: $localize`:@@ci.view.f.writes:Writes only`, value: $localize`:@@ci.view.f.yes:Yes` });
    return out;
  });
  /** The rows in the order of the list, one group per issuer (the list is sorted by issuer). */
  protected readonly groups = computed<readonly IssuerGroup[]>(() => {
    const out: { issuer: string; kind: string; items: CiViewPipeline[] }[] = [];
    for (const p of this.list.items()) {
      const last = out[out.length - 1];
      if (last?.issuer === p.issuer) last.items.push(p);
      else out.push({ issuer: p.issuer, kind: p.issuerKind, items: [p] });
    }
    return out;
  });

  protected readonly kindLabel = ciKindLabel;
  protected readonly name = pipelineName;
  protected readonly pins = pipelinePins;
  protected readonly actions = actionsText;
  protected readonly reach = reachText;
  protected readonly source = grantSource;
  protected readonly tier = tierLabel;
  protected readonly noteText = unconfirmedNoteText;
  protected readonly derived = derivedNotes;
  protected readonly unconfirmedName = $localize`:@@ci.view.unconfirmed:Unconfirmed`;

  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    forms.registerOpener('deleteCiMapping', () => rowConfirmation('mapping'), destroyed);
    forms.registerOpener('deleteProjectCiMapping', () => rowConfirmation('mapping'), destroyed);
    const byRow = (): string => "Each mapping has Edit in the menu of its row, which opens the editor for it: tell the user which row's menu to use.";
    forms.registerOpener('replaceCiMapping', byRow, destroyed);
    forms.registerOpener('replaceProjectCiMapping', byRow, destroyed);
    effect(() => {
      const l = this.linked();
      untracked(() => {
        this.issuer.set(l.issuer ?? '');
        this.repository.set(l.repository ?? '');
        void this.apply();
      });
    });
    void this.api.listIssuers().then(
      (list) => this.issuers.set(list),
      (e: unknown) => this.actionError.set(asApiError(e)),
    );
    // Other administrators and the Owners of projects change mappings and policies: the rows are read again in place (R-UI-213).
    live({ reload: () => this.list.refresh(), every: () => LIVE_SLOW_MS });
  }

  protected captionOf(g: IssuerGroup): string {
    return $localize`:@@ci.view.caption-of:Pipelines of ${g.issuer}:issuer:`;
  }
  protected rowId(p: CiViewPipeline): string {
    return `ci-pipeline-${this.list.items().indexOf(p)}`;
  }
  protected isOpen(p: CiViewPipeline): boolean {
    return this.open().has(p.key);
  }
  protected toggle(p: CiViewPipeline): void {
    this.open.update((s) => {
      const next = new Set(s);
      if (!next.delete(p.key)) next.add(p.key);
      return next;
    });
  }
  protected openLabel(p: CiViewPipeline): string {
    return $localize`:@@ci.view.open:Grants of ${pipelineName(p)}:pipeline:`;
  }
  protected actionsLabel(p: CiViewPipeline): string {
    return $localize`:@@ci.view.actions-of:Actions for ${pipelineName(p)}:pipeline:`;
  }
  protected grantActionsLabel(m: CiViewMapping, g: CiViewGrant): string {
    return $localize`:@@ci.view.grant-actions-of:Actions for ${grantSource(g)}:grant: of ${m.mapping.name}:mapping:`;
  }
  protected mappingName(m: CiViewMapping): string {
    return m.mapping.project ? `${m.mapping.project}/${m.mapping.name}` : m.mapping.name;
  }
  protected repositoryNames(g: CiViewGrant): string {
    return g.repositories.map((r) => r.repository).join(', ');
  }

  protected async apply(): Promise<void> {
    const t = (s: string): string | undefined => s.trim() || undefined;
    const filters: CiViewFilters = {
      issuer: t(this.issuer()),
      project: t(this.project()),
      repository: t(this.repository()),
      writes: this.writesOnly() || undefined,
      q: t(this.q()),
    };
    this.applied.set(filters);
    await this.list.start(this.api.viewPipelines(filters));
  }

  protected searchFor(text: string): void {
    this.restage();
    this.q.set(text);
    void this.apply();
  }

  /** The drawer's fields back to the filters the list shows: it closed without **Apply**. */
  protected restage(): void {
    const a = this.applied();
    this.issuer.set(a.issuer ?? '');
    this.project.set(a.project ?? '');
    this.repository.set(a.repository ?? '');
    this.writesOnly.set(a.writes === true);
  }

  protected removeChip(chip: ListChip): void {
    this.restage();
    if (chip.key === 'issuer') this.issuer.set('');
    if (chip.key === 'project') this.project.set('');
    if (chip.key === 'repository') this.repository.set('');
    if (chip.key === 'writes') this.writesOnly.set(false);
    void this.apply();
  }

  protected clear(): void {
    this.issuer.set('');
    this.project.set('');
    this.repository.set('');
    this.writesOnly.set(false);
    void this.apply();
  }

  /* ---- the edits: each is the mapping's own PUT or DELETE with the ETag the row was read with ---- */

  protected edit(m: CiViewMapping): void {
    // The every-job mapping has an editor of its own, the issuer's section Every job (R-CI-039, R-UI-035).
    if (m.mapping.tier === 'every-job') {
      void this.router.navigate(['/admin/ci', m.mapping.issuer], { queryParams: { tab: 'mappings' } });
      return;
    }
    // A provisioning choice is chosen on its own screen (R-CI-040, Q-UI-1914), not edited as a mapping.
    if (m.mapping.tier === 'provisioning') {
      void this.router.navigate(['/admin/ci/provisioning']);
      return;
    }
    const data: MappingEditorData = { issuer: m.mapping.issuer, name: m.mapping.name, project: m.mapping.project ?? null };
    const ref = this.dialog.open<MappingEditorDialog, MappingEditorData, boolean>(MappingEditorDialog, { data, width: '60rem', maxWidth: '60rem' });
    void firstValueFrom(ref.closed).then(() => this.list.refresh());
  }

  protected async setEnabled(m: CiViewMapping, enabled: boolean): Promise<void> {
    // Switching off a mapping a pipeline manages asks first (Q-TFP-12): its next run switches it on again.
    if (!enabled && m.mapping.managedBy) {
      const answer = await this.confirmer.ask({
        agentForm: ['replaceCiMapping', 'replaceProjectCiMapping'],
        title: $localize`:@@ci.view.disable-managed-title:Disable mapping ${m.mapping.name}:name:?`,
        lines: [managedConfirmLine(m.mapping.managedBy)],
        confirmLabel: $localize`:@@ci.view.disable-managed-confirm:Disable mapping`,
      });
      if (answer === null) return;
    }
    await this.write(
      () => saveMapping(this.api, m.mapping, mappingInputOf(m.mapping, { enabled }), m.etag),
      enabled ? $localize`:@@ci.view.enabled:Mapping enabled.` : $localize`:@@ci.view.disabled:Mapping disabled.`,
    );
  }

  protected async remove(m: CiViewMapping): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: ['deleteCiMapping', 'deleteProjectCiMapping'],
      title: $localize`:@@ci.mappings.delete-title:Delete mapping ${m.mapping.name}:name:?`,
      lines: withManagedLine(
        [
          $localize`:@@ci.mappings.delete-text:The tokens issued through this mapping are revoked at once, and its principal is deleted with the grants that policies gave it. A mapping created later under the same name inherits nothing.`,
        ],
        m.mapping.managedBy,
      ),
      confirmLabel: $localize`:@@ci.mappings.delete-confirm:Delete mapping`,
      typeToConfirm: m.mapping.name,
    });
    if (answer === null) return;
    const del = (): Promise<unknown> =>
      m.mapping.tier === 'every-job'
        ? this.api.deleteEveryJob(m.mapping.issuer, m.etag)
        : m.mapping.tier === 'provisioning'
          ? this.api.deleteProvisioning(m.mapping.issuer, m.mapping.name, m.etag)
          : this.api.deleteMapping(m.mapping.issuer, m.mapping.name, m.mapping.project ?? null);
    await this.write(del, $localize`:@@ci.mappings.deleted:Mapping deleted.`);
  }

  protected changeActions(m: CiViewMapping, g: CiViewGrant): void {
    const data: InlineActionsData = { mapping: m.mapping, etag: m.etag, grant: g };
    const ref = this.dialog.open<InlineActionsDialog, InlineActionsData, boolean>(InlineActionsDialog, { data, maxWidth: '32rem' });
    void firstValueFrom(ref.closed).then((saved) => {
      if (saved) this.notifier.status($localize`:@@ci.view.saved:Mapping saved.`);
      return this.list.refresh();
    });
  }

  protected async removeSelector(m: CiViewMapping, g: CiViewGrant, selector: string): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: ['replaceCiMapping', 'replaceProjectCiMapping'],
      title: $localize`:@@ci.view.remove-repository-title:Remove ${selector}:repository: from inline grant ${(g.ordinal ?? 0) + 1}:number:?`,
      lines: withManagedLine([$localize`:@@ci.view.remove-text:The tokens the mapping gave lose what it no longer gives.`], m.mapping.managedBy),
      confirmLabel: $localize`:@@ci.view.remove-confirm:Remove`,
    });
    if (answer === null) return;
    await this.write(() => this.save(m.mapping, m.etag, withoutSelector(m.mapping, g.ordinal ?? -1, selector)), $localize`:@@ci.view.saved:Mapping saved.`);
  }

  protected async removeGrant(m: CiViewMapping, g: CiViewGrant): Promise<void> {
    const answer = await this.confirmer.ask({
      agentForm: ['replaceCiMapping', 'replaceProjectCiMapping'],
      title: $localize`:@@ci.view.remove-grant-title:Remove ${grantSource(g)}:grant: from ${m.mapping.name}:mapping:?`,
      lines: withManagedLine([$localize`:@@ci.view.remove-text:The tokens the mapping gave lose what it no longer gives.`], m.mapping.managedBy),
      confirmLabel: $localize`:@@ci.view.remove-confirm:Remove`,
    });
    if (answer === null) return;
    await this.write(() => this.save(m.mapping, m.etag, withoutGrant(m.mapping, g)), $localize`:@@ci.view.saved:Mapping saved.`);
  }

  private save(m: CiMapping, etag: string, input: ReturnType<typeof mappingInputOf>): Promise<unknown> {
    return saveMapping(this.api, m, input, etag);
  }

  /** Runs a write, says it was done and reads the rows again; a refusal (a stale ETag's 412 among them) stays above the list. */
  private async write(run: () => Promise<unknown>, done: string): Promise<void> {
    this.actionError.set(null);
    try {
      await run();
      this.notifier.status(done);
    } catch (e) {
      this.actionError.set(asApiError(e));
    }
    await this.list.refresh();
  }
}
