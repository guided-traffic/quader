import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { ClaimsApi, RepositoryAutoClaims, RepositoryClaim, RepositoryClaims } from '../../api/claims-api';
import { ApiError, FieldProblem } from '../../api/problem';
import { Versioned } from '../../api/repositories-api';
import { LIVE_SLOW_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { repositoryCommands } from '../../core/project-links';
import { SessionStore } from '../../core/session-store';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { AgentMark } from '../../shared/agent-fill';
import { agentFill, principals } from '../../shared/agent-fill-map';
import { ConflictResolver } from '../../shared/conflict-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { ErrorSummary, SummaryItem, fieldMessage } from '../../shared/field-errors';
import { formatCount } from '../../shared/format-count';
import { asApiError } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { FormatName, perFormat } from '../../shared/per-format';
import { Loading } from '../../shared/ui/loading';
import { PrincipalField, choiceFromRef } from '../../shared/ui/principal-field';
import { AutomaticNames, newestFirst } from './automatic-names';
import { NameRow, RowField, holdsGlobal, holdsWithheld, inputOf, newRow, rowFieldOf, rowsOf, sameClaims } from './names-model';
import { ownerPicker } from './owner-picker';
import { ownerChoice } from '../packages/owners-model';
import { repositoryWarningText } from './repository-warnings';
import { ShadowingConfirm } from './shadowing-dialog';

/** How many of the names a first publish claimed the section lists; the whole list is a page of its own (R-UI-215). */
const NEWEST = 8;

/** The example of a pattern per format (R-REPO-023): what a team's prefix looks like there; null where the format has no claims. */
const EXAMPLES: Readonly<Record<FormatName, string | null>> = {
  npm: '@acme/*',
  nuget: 'Acme.*',
  oci: 'team/**',
  ansible: 'acme.*',
  deb: 'acme-*',
  generic: null,
  clamav: null,
  terraform: 'acme/**',
  huggingface: 'acme/*',
  ollama: 'acme/*',
  pypi: 'acme-*',
  helm: 'acme-*',
  go: 'git.example.com/acme/**',
  maven: 'org.acme:*',
  apk: 'acme-*',
  conda: 'acme-*',
  rpm: 'acme-*',
  cargo: 'acme_*',
  composer: 'acme/*',
  rubygems: 'acme-*',
  pub: 'acme_*',
  conan: 'acme-*',
  // An R name takes letters, digits and dots (formats/cran.md R-CRAN-003).
  cran: 'acme*',
  vsx: 'acme.*',
  // A Hex name takes lower-case letters, digits and underscores (formats/hex.md R-HEX-003).
  hex: 'acme_*',
};

/** The sentence of a refused owner or reservation, in the screen's language (R-UI-214); else the field's message. */
export function ownerProblemText(problem: FieldProblem): string {
  if (problem.code === 'required') return $localize`:@@repo.names.problem.no-owner:A new reservation needs an owner.`;
  if (problem.reason === 'refused' && problem.problem === 'principal_not_allowed') {
    return $localize`:@@repo.names.problem.not-allowed:This kind of principal cannot own names.`;
  }
  switch (problem.reason) {
    case 'not_for_kind':
      return $localize`:@@repo.names.problem.ownership-off:A reservation needs package ownership, and it is off in this repository.`;
    case 'unknown':
      return $localize`:@@repo.names.problem.unknown:This owner does not exist.`;
    case 'outside_project':
      return $localize`:@@repo.names.problem.outside-project:A service account of another project cannot own names here.`;
    case 'outside_repository':
      return $localize`:@@repo.names.problem.outside-repository:A service account of another repository cannot own names here.`;
    default:
      return fieldMessage(problem);
  }
}

/**
 * The closed section **Names** of a local repository's settings (R-UI-087, Q-UI-1730), after **Access details**, for every format with
 * claims: the manual claims of the repository as rows, each its pattern, where it applies and **Reserved for**, the people, groups,
 * service accounts and CI mappings that alone may start a new name under it (R-AUTHZ-018 rule 1, Q-AUTHZ-344). Below them the newest
 * names a first publish claimed, each with **Remove**, with their number and the link to all of them (Q-UI-143400); at the repository's
 * limit a warning says that a new name is claimed no longer, and that a prefix claimed by hand protects it (Q-REPO-747). The address's fragment `#names` opens it. It reads the claims when first opened and again while open (R-UI-213); one save writes
 * every manual claim with the loaded `ETag`, through the shadowing confirmation (R-REPO-048) and recent authentication. A 412 that only
 * a publish's automatic claim caused is written again on the new tag; any other opens the conflict dialog. Editable for a holder of
 * `manage`, and only by a holder of `repositories:write-config` while a claim applies in every virtual repository.
 */
@Component({
  selector: 'quader-repository-names',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AgentMark, AutomaticNames, Busy, Disclosure, ErrorNotice, ErrorSummary, Loading, PrincipalField, RouterLink, SelectField, TextField],
  template: `
    <quader-disclosure
      i18n-heading="@@repo.names.heading"
      heading="Names"
      i18n-hint="@@repo.names.hint"
      hint="The names this repository claims, and who may publish a new name under them."
      [note]="dirty() ? unsavedNote : ''"
      [(expanded)]="expanded"
    >
      <form data-agent-form="putRepositoryClaims" (submit)="save($event)" novalidate data-testid="repo-names">
        @if (loadFailure(); as e) {
          <quader-error-notice [error]="e" (retry)="load()" />
        } @else if (claims() === null) {
          <!-- Only while the first read runs: a closed section that has read nothing shows no spinner, which would turn forever. -->
          @if (loading()) {
            <quader-loading i18n="@@repo.names.loading">Loading the names.</quader-loading>
          }
        } @else {
          @if (ownership() === 'off') {
            <!-- Why a reservation is not offered, nothing to act on here: no icon, as ⓘ is the help sign alone (Q-UI-1628). -->
            <p class="banner-warning" role="note" data-testid="names-ownership-off">
              <span i18n="@@repo.names.ownership-off">A reservation needs package ownership; it is off here.</span>
            </p>
          }
          @if (globalLocked()) {
            <p class="hint" data-testid="names-global-locked" i18n="@@repo.names.global-locked">
              A claim here applies in every virtual repository, so only an administrator changes the names of this repository.
            </p>
          }
          @if (canEdit() && withheld()) {
            <p class="hint withheld" role="status" data-testid="names-withheld">
              <span i18n="@@repo.names.withheld">The owners of a reservation could not be shown just now, so the names cannot be changed.</span>
              <button
                class="btn btn-default btn-sm"
                type="button"
                (click)="load()"
                [disabled]="loading()"
                [quaderBusy]="loading()"
                i18n="@@repo.names.withheld-again"
                >Load again</button
              >
            </p>
          }
          @if (autoFull()) {
            <p class="banner-warning" role="status" data-testid="names-auto-full">
              <span class="material-icons inline warn" aria-hidden="true">warning</span>
              <span>{{ autoFullLine() }}</span>
            </p>
          }
          @for (w of warnings(); track w) {
            <p class="banner-warning" role="status">
              <span class="material-icons inline warn" aria-hidden="true">warning</span>
              <span>{{ w }}</span>
            </p>
          }
          @if (summary().length > 0) {
            <quader-error-summary [items]="summary()" [error]="failure()" />
          } @else if (failure(); as e) {
            <quader-error-notice [error]="e" />
          }

          @if (rows().length === 0) {
            <p class="empty-line" data-testid="names-none" i18n="@@repo.names.none">No name or prefix is claimed by hand yet.</p>
          } @else {
            @if (editable()) {
              <p class="hint pattern-hint">{{ patternHint() }}</p>
            }
            <ul class="rows" data-testid="names-rows">
              @for (r of rows(); track r.id; let i = $index) {
                <li>
                  <fieldset class="row" [id]="rowId(r)" tabindex="-1" data-testid="names-row">
                    <legend class="visually-hidden">{{ rowLegend(r, i) }}</legend>
                    <div class="row-fields">
                      <quader-text-field
                        width="full"
                        i18n-label="@@repo.names.pattern"
                        label="Name or prefix"
                        [name]="'claim-pattern-' + i"
                        [value]="r.pattern"
                        (valueChange)="setPattern(r.id, $event)"
                        [readonly]="!editable()"
                        [error]="emptyPattern(r)"
                        [refusal]="failure()"
                        [pointer]="'/claims/' + i + '/pattern'"
                      />
                      @if (scopeShown(r)) {
                        @if (editable()) {
                          <quader-select-field
                            i18n-label="@@repo.names.scope"
                            label="Applies"
                            [name]="'claim-scope-' + i"
                            [options]="scopeOptions"
                            [value]="r.scope"
                            (valueChange)="setScope(r.id, $event)"
                            [help]="scopeHelp"
                            [refusal]="failure()"
                            [pointer]="'/claims/' + i + '/scope'"
                          />
                        } @else {
                          <quader-text-field width="name" i18n-label="@@repo.names.scope" label="Applies" [value]="scopeText(r)" [readonly]="true" />
                        }
                      }
                    </div>
                    @if (reservationShown(r)) {
                      <quader-principal-field
                        i18n-label="@@repo.names.reserved-for"
                        label="Reserved for"
                        [name]="'claim-owners-' + i"
                        [multiple]="true"
                        [kinds]="ownerKinds()"
                        [project]="project()"
                        [source]="ownerSource()"
                        [described]="storedOwners()"
                        [value]="r.owners"
                        (valueChange)="setOwners(r.id, $event)"
                        [readonly]="!editable()"
                        [refusal]="failure()"
                        [pointer]="'/claims/' + i + '/reservation'"
                        [words]="ownerWords"
                        [help]="reservedHelp"
                      />
                    }
                    @if (r.withheld) {
                      <p class="hint" data-testid="names-row-withheld" i18n="@@repo.names.row-withheld">Reserved; for whom is not shown.</p>
                    }
                    @if (r.closed && r.owners.length === 0) {
                      <p class="hint closed" data-testid="names-closed">
                        <ng-container i18n="@@repo.names.closed">No owner is left: only those who manage the repository publish a new name under it.</ng-container>
                        @if (editable()) {
                          &ngsp;<button class="link" type="button" (click)="lift(r.id)" i18n="@@repo.names.lift">Lift the reservation</button>
                        }
                      </p>
                    }
                    @if (editable()) {
                      <div class="row-tools">
                        <button class="btn btn-tertiary btn-sm" type="button" (click)="remove(r.id)">
                          <span class="material-icons" aria-hidden="true">delete</span>
                          <ng-container i18n="@@repo.names.remove">Remove</ng-container>
                          <span class="visually-hidden"> {{ rowLegend(r, i) }}</span>
                        </button>
                      </div>
                    }
                  </fieldset>
                </li>
              }
            </ul>
          }
          <quader-agent-mark [on]="marks.has('claims')" />
          @if (editable()) {
            <p class="add">
              <button class="btn btn-default" type="button" (click)="add()" data-testid="names-add">
                <span class="material-icons" aria-hidden="true">add</span>
                <ng-container i18n="@@repo.names.add">Add a name</ng-container>
              </button>
            </p>
          }
          @if (editable()) {
            <div class="actions">
              <button class="btn btn-confirm" type="submit" [disabled]="!dirty() || saving()" [quaderBusy]="saving()">
                <ng-container i18n="@@repo.settings.save">Save changes</ng-container>
                <span class="visually-hidden"> ({{ heading }})</span>
              </button>
              @if (dirty()) {
                <button class="btn btn-tertiary" type="button" (click)="discard()" i18n="@@repo.edit.reset">Discard changes</button>
              }
            </div>
          }
        }
      </form>
      @if (claims() !== null && auto().count > 0) {
        <div class="auto">
          <!-- At the limit the warning above the rows says the number. -->
          @if (!autoFull()) {
            <p class="hint" data-testid="names-auto">{{ autoLine() }}</p>
          }
          <quader-automatic-names [repository]="ref()" [names]="newest()" [removable]="editable()" (removed)="again()" />
          @if (automatic().length > newest().length) {
            <p class="whole"><a [routerLink]="allNames()" data-testid="names-auto-all">{{ allLine() }}</a></p>
          }
        </div>
      }
    </quader-disclosure>
  `,
  styles: `
    .hint {
      margin: 0 0 var(--quader-space-3);
    }
    .withheld {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2) var(--quader-space-3);
    }
    .empty-line {
      margin: 0 0 var(--quader-space-3);
    }
    .rows {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-3);
      margin: 0 0 var(--quader-space-3);
      padding: 0;
      list-style: none;
    }
    .row {
      min-inline-size: 0;
      margin: 0;
      padding: var(--quader-space-3) var(--quader-space-3) 0;
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-m);
    }
    .row:focus-visible {
      outline: var(--quader-focus-ring);
    }
    /* The pattern takes the row's width (a pattern's field, Q-UI-334); where it applies stands under it. */
    .row-fields {
      display: block;
    }
    .closed {
      margin-block-start: calc(-1 * var(--quader-space-2));
    }
    .link {
      padding: 0;
      border: 0;
      background: none;
      color: var(--quader-link);
      font: inherit;
      text-decoration: underline;
      cursor: pointer;
    }
    .row-tools {
      display: flex;
      justify-content: flex-end;
      margin-block: calc(-1 * var(--quader-space-2)) var(--quader-space-2);
    }
    .add {
      margin: 0 0 var(--quader-space-3);
    }
    .auto {
      margin-block-start: var(--quader-space-4);
    }
    .whole {
      margin: var(--quader-space-2) 0 0;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
  `,
})
export class RepositoryNamesSection {
  private readonly api = inject(ClaimsApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly shadowing = inject(ShadowingConfirm);
  private readonly conflicts = inject(ConflictResolver);

  readonly project = input.required<string>();
  /** The repository's key within the project. */
  readonly repository = input.required<string>();
  readonly format = input('');
  /** `local.packageOwnership` of the stored document or of the reduced view of R-REPO-010 (Q-API-572). */
  readonly ownership = input<'enforce' | 'off' | null>(null);
  /** The caller holds `manage` on the repository, and it is not being deleted. */
  readonly canEdit = input(false);

  protected readonly heading = $localize`:@@repo.names.heading:Names`;
  protected readonly unsavedNote = $localize`:@@repo.settings.unsaved:Unsaved changes`;
  protected readonly reservedHelp = $localize`:@@repo.names.reserved-help:Only these may publish a new name under the pattern; names that already have owners keep them.`;
  protected readonly scopeHelp = $localize`:@@repo.names.scope-help:The virtual repositories in which the claim keeps the name for this repository.`;
  protected readonly scopeOptions: readonly SelectOption[] = [
    { value: 'members', label: $localize`:@@repo.names.scope.members:Where this repository is a member` },
    { value: 'global', label: $localize`:@@repo.names.scope.global:In every virtual repository` },
  ];

  protected readonly expanded = signal(false);
  protected readonly ref = computed(() => `${this.project()}/${this.repository()}`);
  /** The manual claims as last read; null until the first read. */
  protected readonly claims = signal<readonly RepositoryClaim[] | null>(null);
  /** The number of automatic claims as last read, and the most the repository takes. */
  protected readonly auto = signal<RepositoryAutoClaims>({ count: 0, limit: 0 });
  /** The automatic claims, the newest first, and the tag they were read at: read again only when it moved, as there may be many. */
  protected readonly automatic = signal<readonly RepositoryClaim[]>([]);
  private automaticAt: string | null = null;
  protected readonly newest = computed(() => this.automatic().slice(0, NEWEST));
  protected readonly allNames = computed(() => [...repositoryCommands(this.ref()), 'names']);
  protected readonly allLine = computed(() => $localize`:@@repo.names.auto-all:All names claimed by a first publish (${formatCount(this.automatic().length)}:count:)`);
  /** The rows as stored when the person began to edit, and the tag of that read. */
  private readonly base = signal<readonly NameRow[]>([]);
  private etag = '';
  protected readonly rows = signal<readonly NameRow[]>([]);
  protected readonly loadFailure = signal<ApiError | null>(null);
  /** The first read (or a Retry of it) runs. */
  protected readonly loading = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly saving = signal(false);
  protected readonly warnings = signal<readonly string[]>([]);
  /** Rows the screen refuses before any call: an empty pattern. */
  private readonly emptyPatterns = signal<ReadonlySet<number>>(new Set());

  readonly dirty = computed(() => this.claims() !== null && !sameClaims(this.base(), this.rows()));
  protected readonly canGlobal = computed(() => this.session.has('repositories:write-config'));
  /** A claim of scope `global` is stored and the caller may not keep it: every write would be refused (R-REPO-023). */
  protected readonly globalLocked = computed(() => this.canEdit() && !this.canGlobal() && holdsGlobal(this.claims() ?? []));
  /** The server did not tell the owners of a reservation here, which a write would replace (Q-API-629): nothing is edited. */
  protected readonly withheld = computed(() => holdsWithheld(this.rows()));
  protected readonly editable = computed(() => this.canEdit() && !this.globalLocked() && !this.withheld());
  /** The repository holds as many automatic claims as it takes: a first publish claims its name no longer (Q-REPO-106). */
  protected readonly autoFull = computed(() => this.auto().count > 0 && this.auto().count >= this.auto().limit);
  private readonly example = computed(() => perFormat(EXAMPLES, this.format(), null) ?? EXAMPLES.npm!);
  protected readonly patternHint = computed(
    () => $localize`:@@repo.names.pattern-hint:A name, or the start of names followed by * or **, such as ${this.example()}:example:.`,
  );

  /**
   * The person field of **Reserved for** (Q-UI-1731): the project's lookup for its Owner and `identities:read`, else the project's
   * members. The owners of the stored claims carry their display names and avatars themselves, for their chips (Q-AUTHZ-9100).
   */
  private readonly picker = ownerPicker(() => this.project());
  protected readonly ownerKinds = this.picker.kinds;
  protected readonly storedOwners = computed(() => (this.claims() ?? []).flatMap((c) => c.reservation?.owners ?? []).map((o) => ownerChoice(o)));
  protected readonly ownerSource = this.picker.source;

  protected readonly autoLine = computed(() => {
    const n = this.auto().count;
    return n === 1
      ? $localize`:@@repo.names.auto-one:1\u00a0name was claimed by its first publish.`
      : $localize`:@@repo.names.auto-many:${formatCount(n)}:count:\u00a0names were claimed by their first publish.`;
  });
  /** What happens at the limit and what protects a name then, true for whoever may not change the claims too. */
  protected readonly autoFullLine = computed(
    () =>
      $localize`:@@repo.names.auto-full:The first publish of a new name no longer claims it: this repository already holds ${formatCount(this.auto().count)}:count:\u00a0such names, the most it takes. A prefix claimed by hand, such as ${this.example()}:example:, protects every name under it.`,
  );

  /** Every field problem of the last write, as the summary's lines; a pointer outside the rows stays with the notice. */
  protected readonly summary = computed<readonly SummaryItem[]>(() => {
    const rows = this.rows();
    const items: SummaryItem[] = [];
    const failure = this.failure();
    rows.forEach((r, i) => {
      for (const field of ['pattern', 'scope', 'reservation'] as const) {
        const label = `${this.rowLegend(r, i)}, ${this.fieldLabel(field)}`;
        const own = field === 'pattern' ? this.emptyPattern(r) : null;
        if (own) {
          items.push({ label, message: own, targetId: this.rowId(r) });
          continue;
        }
        // The answer's problem carries its pointer: a change in the row settles it, and the line leaves (Q-UI-2558).
        const found = [...(failure?.fieldErrors ?? [])].find(([p]) => {
          const at = rowFieldOf(p);
          return at?.index === i && at.field === field;
        });
        if (found) {
          const message = field === 'reservation' ? ownerProblemText(found[1]) : fieldMessage(found[1]);
          items.push({ label, message, targetId: this.rowId(r), pointer: found[0] });
        }
      }
    });
    return items;
  });

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly fragment = toSignal(inject(ActivatedRoute).fragment, { initialValue: null });

  constructor() {
    // The section reads its claims when it is first opened (R-UI-087: a closed section whose content is read from the server).
    effect(() => {
      if (!this.expanded()) return;
      untracked(() => {
        if (this.claims() === null && this.loadFailure() === null && !this.loading()) void this.load();
      });
    });
    // The client setup's line about a publisher's name leads here with `#names` (formats/vsx.md R-VSX-034): the section opens and comes into view.
    effect(() => {
      if (this.fragment() !== 'names') return;
      untracked(() => {
        this.expanded.set(true);
        queueMicrotask(() => this.host.nativeElement.scrollIntoView?.({ block: 'start' }));
      });
    });
    // A publish claims a name, another person changes the claims: read again while the section is open (R-UI-213).
    live({
      reload: () => this.read(),
      every: () => (this.claims() !== null ? LIVE_SLOW_MS : null),
      when: () => this.expanded(),
    });
  }

  /** The first read, when the section is first opened; again by the notice's Retry, whose notice stays while it reads (R-UI-216). */
  /** The manual claims take a fill as a whole, as the save writes them; the section opens for it (R-AGENT-011). */
  protected readonly marks = agentFill(
    'putRepositoryClaims',
    { claims: { read: () => inputOf(this.rows())?.claims ?? [], write: (v) => this.fillClaims(v) } },
    {
      values: () => inputOf(this.rows()) ?? {},
      closed: () =>
        !this.canEdit()
          ? 'Only a manager of the repository changes its names.'
          : this.globalLocked()
            ? 'A claim here applies in every virtual repository, so only an administrator changes the names of this repository.'
            : this.withheld()
              ? 'For whom a name here is reserved is not shown, so the names cannot be changed.'
              : null,
      missing: (m) => (m === 'removeAuto' ? 'The names a first publish claimed are removed one by one, each by the button in its row.' : `The section has no field for ${m}.`),
      // A fill replaces the stored claims as the save writes them, so the section opens and reads them first.
      ready: () => this.readForFill(),
    },
  );

  /** Opens the section and reads the stored claims, where it has not yet; a read already running is waited for. */
  private async readForFill(): Promise<void> {
    if (this.claims() !== null || !this.canEdit()) return;
    this.expanded.set(true);
    if (!this.loading()) await this.load();
    while (this.loading()) await new Promise((resolve) => setTimeout(resolve, 20));
  }

  /** The rows a fill names, checked as the fields check them; the rows the section shows are replaced only when every claim fits. */
  private fillClaims(v: unknown): string | null {
    if (this.claims() === null) {
      this.expanded.set(true);
      return 'The section Names has not read the stored claims yet: fill the claims again once it shows them.';
    }
    if (!Array.isArray(v)) return 'a list of claims, each with pattern, scope and reservation';
    const rows: NameRow[] = [];
    for (const [i, c] of v.entries()) {
      const claim = (c ?? {}) as { pattern?: unknown; scope?: unknown; reservation?: { owners?: unknown } | null };
      const pattern = typeof claim.pattern === 'string' ? claim.pattern.trim() : '';
      if (pattern === '') return `Claim ${i + 1} has no pattern: each claim names a name or a prefix.`;
      const scope = claim.scope ?? 'members';
      if (scope !== 'members' && scope !== 'global') return `The scope of claim ${i + 1} is members or global.`;
      if (scope === 'global' && !this.canGlobal()) return 'Only an administrator makes a claim that applies in every virtual repository.';
      const stored = this.base().find((r) => r.pattern === pattern);
      const owners = signal<readonly string[]>([]);
      const asked = claim.reservation?.owners;
      if (asked !== undefined) {
        if (this.ownership() === 'off' && Array.isArray(asked) && asked.length > 0) return 'A reservation needs package ownership; it is off in this repository.';
        const wrong = principals(owners, () => this.ownerKinds()).write(asked);
        if (wrong !== null) return `The owners of claim ${i + 1} are ${wrong}.`;
        if (owners().length === 0 && !stored?.closed) return `Claim ${i + 1} reserves for nobody: an empty list keeps only a reservation already stored.`;
      }
      rows.push({ ...newRow(), pattern, scope, owners: owners(), closed: asked !== undefined && owners().length === 0 });
    }
    this.expanded.set(true);
    this.rows.set(rows);
    this.failure.set(null);
    this.emptyPatterns.set(new Set());
    return null;
  }

  protected async load(): Promise<void> {
    this.loading.set(true);
    try {
      await this.read();
      this.loadFailure.set(null);
    } catch (e) {
      this.loadFailure.set(asApiError(e));
    } finally {
      this.loading.set(false);
    }
  }

  /**
   * Reads the claims. Without unsaved edits the rows and the tag take what is stored; with them the rows stay, and the save meets what
   * changed by its tag.
   */
  private async read(): Promise<void> {
    const read = await this.api.get(this.ref());
    if (read.etag !== this.automaticAt) {
      this.automatic.set(read.value.auto.count === 0 ? [] : newestFirst(await this.api.auto(this.ref())));
      this.automaticAt = read.etag;
    }
    if (!this.dirty() && !this.saving()) this.adopt(read);
    else this.stored(read.value);
  }

  /** After a removal: the claims as they stand; unsaved rows stay, and their save takes the new tag (`write`). */
  protected async again(): Promise<void> {
    try {
      await this.read();
    } catch {
      // The next live read shows them.
    }
  }

  private stored(value: RepositoryClaims): void {
    this.claims.set(value.claims);
    this.auto.set(value.auto);
  }

  private adopt(read: Versioned<RepositoryClaims>): void {
    const rows = rowsOf(read.value.claims);
    this.stored(read.value);
    this.base.set(rows);
    this.rows.set(rows);
    this.etag = read.etag;
    this.emptyPatterns.set(new Set());
  }

  protected rowId(r: NameRow): string {
    return `names-row-${r.id}`;
  }

  protected rowLegend(r: NameRow, i: number): string {
    const pattern = r.pattern.trim();
    return pattern ? pattern : $localize`:@@repo.names.row-new:New name ${i + 1}:n:`;
  }

  private fieldLabel(field: RowField): string {
    switch (field) {
      case 'pattern':
        return $localize`:@@repo.names.pattern:Name or prefix`;
      case 'scope':
        return $localize`:@@repo.names.scope:Applies`;
      case 'reservation':
        return $localize`:@@repo.names.reserved-for:Reserved for`;
    }
  }

  /** Where a row's scope stands: for a holder of `repositories:write-config`, and on a row of scope `global` for every reader. */
  protected scopeShown(r: NameRow): boolean {
    return this.canGlobal() || r.scope === 'global';
  }

  protected scopeText(r: NameRow): string {
    return this.scopeOptions.find((o) => o.value === r.scope)?.label ?? r.scope;
  }

  /**
   * **Reserved for** stands on an editable row where a reservation can be made, and on every row that holds one. Where package ownership
   * is off a new reservation is refused (Q-AUTHZ-344), so a row without one shows none.
   */
  protected reservationShown(r: NameRow): boolean {
    if (r.owners.length > 0) return true;
    return this.editable() && this.ownership() !== 'off' && !r.closed;
  }

  /** The form's own check of a row's pattern, after a save found it empty; a refused pattern stands at the field by its pointer. */
  protected emptyPattern(r: NameRow): string | null {
    return this.emptyPatterns().has(r.id) ? $localize`:@@repo.names.problem.empty:Enter a name or a prefix.` : null;
  }
  protected readonly ownerWords = ownerProblemText;

  private update(id: number, change: (r: NameRow) => NameRow): void {
    this.rows.update((rows) => rows.map((r) => (r.id === id ? change(r) : r)));
  }

  protected setPattern(id: number, pattern: string): void {
    this.update(id, (r) => ({ ...r, pattern }));
    if (pattern.trim() !== '') this.emptyPatterns.update((s) => new Set([...s].filter((v) => v !== id)));
  }

  protected setScope(id: number, scope: string): void {
    this.update(id, (r) => ({ ...r, scope: scope === 'global' ? 'global' : 'members' }));
  }

  /** Naming an owner of a closed reservation reopens it to them; removing the last owner of one lifts it (an empty field: not reserved). */
  protected setOwners(id: number, owners: readonly string[]): void {
    this.update(id, (r) => ({ ...r, owners, closed: owners.length > 0 ? false : r.closed }));
  }

  protected lift(id: number): void {
    this.update(id, (r) => ({ ...r, closed: false }));
  }

  protected add(): void {
    this.rows.update((rows) => [...rows, newRow()]);
  }

  protected remove(id: number): void {
    this.rows.update((rows) => rows.filter((r) => r.id !== id));
  }

  protected discard(): void {
    this.rows.set(this.base());
    this.failure.set(null);
    this.emptyPatterns.set(new Set());
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    if (!this.dirty() || this.saving() || !this.editable()) return;
    const rows = this.rows();
    const empty = new Set(rows.filter((r) => r.pattern.trim() === '').map((r) => r.id));
    this.emptyPatterns.set(empty);
    this.failure.set(null);
    this.warnings.set([]);
    if (empty.size > 0) return;
    this.saving.set(true);
    try {
      const saved = await this.write(rows);
      if (saved) {
        this.adopt(saved);
        this.marks.clear();
        this.warnings.set((saved.value.warnings ?? []).map((w) => repositoryWarningText(w)));
        this.notifier.status($localize`:@@repo.names.saved:Names saved.`);
      }
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.saving.set(false);
    }
  }

  /**
   * Writes the rows with the loaded tag, through the shadowing confirmation (R-REPO-048). A 412 reads again: where the manual claims
   * are still those the person began with, only a publish's automatic claim moved the tag, and the write goes again on the new tag;
   * otherwise the conflict dialog of R-UI-042 decides. Null when the person cancelled or took the stored claims.
   */
  private async write(rows: readonly NameRow[]): Promise<Versioned<RepositoryClaims> | null> {
    const input = inputOf(rows);
    if (input === null) return null;
    let etag = this.etag;
    for (let attempt = 0; ; attempt++) {
      try {
        return await this.shadowing.run((confirm) => this.api.put(this.ref(), input, etag, confirm), 'claims');
      } catch (e) {
        const error = asApiError(e);
        if (error.status !== 412 || attempt > 0) throw e;
        const theirs = await this.api.get(this.ref());
        const stored = rowsOf(theirs.value.claims);
        if (holdsWithheld(stored)) throw e; // what is stored cannot be compared
        if (sameClaims(stored, this.base())) {
          etag = theirs.etag;
          continue;
        }
        const decision = await this.conflicts.resolve({
          mine: { claims: rows.map((r) => this.rowText(r)) },
          theirs: { claims: stored.map((r) => this.rowText(r)) },
          fields: { '/claims': this.heading },
        });
        if (decision === 'overwrite') {
          etag = theirs.etag;
          continue;
        }
        if (decision === 'reload') this.adopt(theirs);
        return null;
      }
    }
  }

  /** A row as the conflict dialog lists it: the pattern, where it applies when that is every virtual repository, its owners. */
  private rowText(r: NameRow): string {
    const parts = [r.pattern.trim()];
    if (r.scope === 'global') parts.push(this.scopeText(r));
    const names = r.owners.map((o) => choiceFromRef(o, true).name).join(', ');
    if (r.owners.length > 0) parts.push($localize`:@@repo.names.conflict-reserved:Reserved for ${names}:owners:`);
    else if (r.closed) parts.push($localize`:@@repo.names.conflict-closed:Reserved, no owner left`);
    return parts.join(' · ');
  }
}
