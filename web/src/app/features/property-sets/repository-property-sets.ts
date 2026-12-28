import { ChangeDetectionStrategy, Component, computed, inject, input, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { PropertiesApi, RepositoryPropertySet } from '../../api/properties-api';
import { ApiError } from '../../api/problem';
import { LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Checkbox } from '../../shared/ui/checkbox';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill } from '../../shared/agent-fill-map';

interface SetsRead {
  /** The sets assigned to the repository. */
  readonly assigned: readonly RepositoryPropertySet[];
  /** Every set the reader may see: all of the installation's for who chooses here or reads them all, else the assigned ones. */
  readonly offered: readonly RepositoryPropertySet[];
  /** Whether `offered` is every set of the installation. */
  readonly all: boolean;
}

/**
 * The repository settings' closed section **Property sets** (storage.md R-STOR-021, Q-UI-1843): the sets whose keys the editor
 * of this repository's properties offers, each a box with its keys, and **Save changes** for a holder of `manage`. Every set of the
 * installation is listed to who chooses here (Q-STOR-51500) and to a reader of them all (`repositories:read-config`); anyone else sees the
 * assigned ones.
 * A detail on demand: read once it is opened, never a step of the creation flow.
 */
@Component({
  selector: 'quader-repository-property-sets',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AgentMark, Busy, Checkbox, Disclosure, ErrorNotice, Loading, RouterLink],
  template: `
    <quader-disclosure
      i18n-heading="@@repo.propsets.heading"
      heading="Property sets"
      i18n-hint="@@repo.propsets.hint"
      hint="The keys the editor of this repository's properties offers."
      [note]="note()"
      [expanded]="open()"
      (expandedChange)="open.set($event)"
    >
      @if (failure(); as f) {
        <quader-error-notice [error]="f" (retry)="failure.retry()" />
      } @else if (value(); as v) {
        @if (v.offered.length === 0) {
          <p class="hint" data-testid="repo-propsets-none">
            @if (v.all) {
              <ng-container i18n="@@repo.propsets.none">No property set exists yet.</ng-container>
            } @else {
              <ng-container i18n="@@repo.propsets.none-assigned">This repository has no property sets.</ng-container>
            }
            @if (v.all && canDefine()) {
              &ngsp;<a routerLink="/admin/settings/property-sets/new" i18n="@@repo.propsets.define">New property set</a>
            }
          </p>
        } @else {
          <form data-agent-form="setRepositoryPropertySets" (submit)="save($event)" novalidate>
            <div class="sets" role="group" [attr.aria-label]="groupLabel">
              @for (s of v.offered; track s.name) {
                <div class="set">
                  <quader-checkbox [checked]="chosen().has(s.name)" [disabled]="!canChange()" (checkedChange)="toggle(s.name, $event)"
                    ><span translate="no">{{ s.name }}</span></quader-checkbox
                  >
                  <p class="set-detail">
                    @if (s.description) {
                      <span>{{ s.description }}</span>&ngsp;
                    }
                    @for (p of s.properties; track p.property) {
                      <code translate="no">{{ p.property }}</code>&ngsp;
                    }
                  </p>
                </div>
              }
              <quader-agent-mark [on]="marks.has('sets')" />
            </div>
            @if (!v.all) {
              <p class="hint" data-testid="repo-propsets-assigned-only" i18n="@@repo.propsets.assigned-only">
                Only the sets of this repository are listed.
              </p>
            }
            @if (saveFailure(); as f) {
              <quader-error-notice [error]="f" />
            }
            @if (canChange()) {
              <button class="btn btn-confirm" type="submit" data-testid="repo-propsets-save" [disabled]="busy() || !dirty()" [quaderBusy]="busy()">
                <ng-container i18n="@@repo.propsets.save">Save changes</ng-container><span class="visually-hidden"> ({{ headingText }})</span>
              </button>
            }
          </form>
        }
      } @else if (open()) {
        <quader-loading i18n="@@repo.propsets.loading">Loading the property sets.</quader-loading>
      }
    </quader-disclosure>
  `,
  styles: `
    .sets {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      margin-block-end: var(--quader-space-3);
    }
    .set-detail {
      margin: 0 0 0 calc(1rem + var(--quader-space-2));
      color: var(--quader-text-muted);
      overflow-wrap: anywhere;
    }
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
  `,
})
export class RepositoryPropertySets {
  private readonly api = inject(PropertiesApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);

  /** `<project>/<key>` of a local or a remote repository. */
  readonly repository = input.required<string>();
  /** The reader holds `manage` on the repository. */
  readonly canChange = input(false);

  protected readonly open = signal(false);
  protected readonly canDefine = computed(() => this.session.has('repositories:write-config'));
  private readonly readsAll = computed(() => this.session.has('repositories:read-config'));

  private readonly params = computed(() => (this.open() ? { repository: this.repository(), chooses: this.canChange(), all: this.readsAll() } : undefined));
  private readonly load = async (p: { readonly repository: string; readonly chooses: boolean; readonly all: boolean }): Promise<SetsRead> => {
    const offered = p.chooses ? this.api.availableSets(p.repository) : p.all ? this.api.sets() : Promise.resolve(null);
    const [assigned, every] = await Promise.all([this.api.repositorySets(p.repository), offered]);
    return { assigned, offered: every ?? assigned, all: every !== null };
  };
  protected readonly read = resource({ params: () => this.params(), loader: ({ params }) => this.load(params) });
  protected readonly value = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);

  /** The boxes as the person ticked them; null while they show what is stored. */
  private readonly edited = signal<ReadonlySet<string> | null>(null);
  private readonly stored = computed<ReadonlySet<string>>(() => new Set((this.value()?.assigned ?? []).map((s) => s.name)));
  protected readonly chosen = computed(() => this.edited() ?? this.stored());
  protected readonly dirty = computed(() => {
    const a = this.chosen();
    const b = this.stored();
    return a.size !== b.size || [...a].some((n) => !b.has(n));
  });
  protected readonly busy = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);
  /** The assistant's fill of the sets the repository offers (R-AGENT-011): the section opens; the person saves. */
  protected readonly marks = agentFill(
    'setRepositoryPropertySets',
    {
      sets: {
        read: () => [...this.chosen()].sort(),
        write: (v) => {
          if (!Array.isArray(v) || !v.every((n) => typeof n === 'string')) return 'a list of the names of property sets';
          const offered = this.value()?.offered.map((s) => s.name);
          const unknown = offered ? (v as string[]).filter((n) => !offered.includes(n)) : [];
          if (unknown.length > 0) return `The repository is offered no property set named ${unknown.join(', ')}; the sets are ${offered!.join(', ')}.`;
          this.open.set(true);
          this.edited.set(new Set(v as string[]));
          return null;
        },
      },
    },
    { closed: () => (this.canChange() ? null : 'Only a manager of the repository chooses its property sets.') },
  );

  protected readonly headingText = $localize`:@@repo.propsets.heading:Property sets`;
  protected readonly groupLabel = $localize`:@@repo.propsets.heading:Property sets`;
  /** The title line names the sets while the section is closed, once they were read. */
  protected readonly note = computed(() => {
    const v = this.value();
    if (!v) return '';
    return v.assigned.length === 0 ? $localize`:@@repo.propsets.note-none:None` : v.assigned.map((s) => s.name).join(', ');
  });

  private readonly live = live({
    reload: () => {
      const p = this.params();
      return p ? refreshResource(this.read, () => this.load(p)) : undefined;
    },
    every: () => LIVE_SLOW_MS,
    when: () => this.open() && !this.dirty(),
  });

  protected toggle(name: string, on: boolean): void {
    const next = new Set(this.chosen());
    if (on) next.add(name);
    else next.delete(name);
    this.edited.set(next);
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy() || !this.dirty()) return;
    this.busy.set(true);
    this.saveFailure.set(null);
    try {
      await this.api.setRepositorySets(this.repository(), [...this.chosen()].sort());
      const p = this.params();
      if (p) await refreshResource(this.read, () => this.load(p));
      this.edited.set(null);
      this.marks.clear();
      this.notifier.status($localize`:@@repo.propsets.saved:The property sets of the repository are saved.`);
    } catch (e) {
      this.saveFailure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
