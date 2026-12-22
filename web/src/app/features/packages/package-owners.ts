import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, resource, signal } from '@angular/core';
import { AgentForms, AgentMark, rowConfirmation } from '../../shared/agent-fill';
import { agentFill, principals } from '../../shared/agent-fill-map';
import { RouterLink } from '@angular/router';
import { newIdempotencyKey } from '../../api/client';
import { EffectivePermissions, OwnershipApi, PackageOwner, PackageOwners } from '../../api/ownership-api';
import { collectAll } from '../../api/pagination';
import { ApiError } from '../../api/problem';
import { splitRef } from '../../api/refs';
import { RepositoriesApi } from '../../api/repositories-api';
import { FormatCatalog } from '../../core/format-names';
import { LIVE_IDLE_MS, live, refreshResource } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { noneOnRefusal } from '../../shared/none-on-refusal';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { PrincipalChoice, PrincipalField } from '../../shared/ui/principal-field';
import { PrincipalLine } from '../../shared/ui/principal-line';
import { ownerProblemText } from '../repositories/repository-names';
import { ownerPicker } from '../repositories/owner-picker';
import { choiceOfPrincipal, ownerChoice, ownsAny } from './owners-model';
import { PublishersTable } from './publishers-table';
import { ExplainWhy } from '../permissions/explain-why';
import { ExplainRequest } from '../../api/explain-api';

/** The owners of the package in one repository that holds it, as the read answered them. */
export interface HeldOwners {
  readonly repository: string;
  readonly owners: PackageOwners;
}

/**
 * The owners of a package in one local repository (R-API-048, R-AUTHZ-019): each owner as a row (avatar, name, username or kind), the
 * reservation the name lies under, and for whoever may change them **Add owner** with the person field (R-UI-150), **Remove** and, for a
 * holder of `manage`, **Release** of the last owner. Then, for a caller the effective read admits (`policies:read`, or `manage` on the
 * package), **Who may publish the next version**, a table read when it is opened (R-AUTHZ-024). The server decides every change; a
 * refusal shows everything its answer carried (R-UI-216).
 */
@Component({
  selector: 'quader-package-owners-of',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AgentMark, Busy, Disclosure, ErrorNotice, ExplainWhy, PrincipalField, PrincipalLine, PublishersTable, RouterLink],
  template: `
    <div class="block" data-testid="package-owners" [attr.data-repository]="repository()">
      @if (several()) {
        <p class="repo">
          <a [routerLink]="repositoryLink()" translate="no">{{ repository() }}</a>
        </p>
      }
      @if (failure(); as e) {
        <quader-error-notice [error]="e" />
      }
      @if (owners().owners.length === 0) {
        <p class="line" data-testid="owners-none" i18n="@@owners.none">Nobody owns the name: its next version needs someone who manages the repository.</p>
      } @else {
        <ul class="rows" [attr.aria-label]="listLabel()">
          @for (o of owners().owners; track o.owner) {
            <li class="row" data-testid="owner-row">
              <quader-principal-line [choice]="choiceOf(o)" />
              @if (removable()) {
                <button
                  class="btn btn-tertiary btn-sm"
                  type="button"
                  [disabled]="busy()"
                  [quaderBusy]="busy() === o.owner"
                  (click)="remove(o)"
                  [attr.data-testid]="last() ? 'owner-release' : 'owner-remove'"
                >
                  @if (last()) {
                    <ng-container i18n="@@owners.release">Release</ng-container>
                  } @else {
                    <ng-container i18n="@@owners.remove">Remove</ng-container>
                  }
                  <span class="visually-hidden" translate="no"> {{ nameOf(o) }}</span>
                </button>
              }
            </li>
          }
        </ul>
      }
      @if (owners().reservation; as res) {
        <p class="line secondary" data-testid="owners-reservation">
          <ng-container i18n="@@owners.reservation">Under the reservation <code translate="no">{{ res.pattern }}</code> of {{ res.repository }}: a new name under it belongs to the reservation's owners.</ng-container>
        </p>
      }
      @if (verdict(); as v) {
        <!-- The reader's own verdict, for whoever may deploy in the repository (R-UI-028): /authz/check decides the line, the explainer
             says why when it is opened. -->
        <div class="verdict" data-testid="owners-verdict" [attr.data-may]="v === 'can'">
          <p class="line">
            <span class="material-icons" [class.ok]="v === 'can'" [class.bad]="v === 'cannot'" aria-hidden="true">{{ v === 'can' ? 'check_circle' : 'block' }}</span>
            @if (v === 'can') {
              <ng-container i18n="@@owners.verdict.can">You can publish the next version here.</ng-container>
            } @else {
              <ng-container i18n="@@owners.verdict.cannot">You cannot publish the next version here.</ng-container>
            }
          </p>
          <quader-explain-why [question]="whyQuestion()" />
        </div>
      }
      @if (canChange()) {
        <form data-agent-form="addPackageOwner" class="add" (submit)="add($event)" novalidate data-testid="owner-add">
          <quader-principal-field
            i18n-label="@@owners.add-label"
            label="Add an owner"
            name="owner"
            [kinds]="picker.kinds()"
            [project]="project()"
            [local]="picker.source()"
            [described]="described()"
            [exclude]="ownerRefs()"
            [value]="chosen()"
            (valueChange)="chosen.set($event)"
            [error]="ownerTaken()"
            [refusal]="addFailure()"
            pointer="/owner"
            [words]="ownerWords"
          />
          <button class="btn btn-default" type="submit" [disabled]="chosen().length === 0 || !!busy()" [quaderBusy]="busy() === 'add'" i18n="@@owners.add">
            Add owner
          </button>
          <quader-agent-mark [on]="marks.has('owner')" />
        </form>
      }
      @if (mayList()) {
        <quader-disclosure
          class="publishers"
          [inline]="true"
          i18n-heading="@@owners.publishers.heading"
          heading="Who may publish the next version"
          [(expanded)]="listOpen"
        >
          @if (listOpen()) {
            <quader-publishers-table [repository]="repository()" target="package" [name]="name()" (loaded)="listed.set($event)" />
          }
        </quader-disclosure>
      }
    </div>
  `,
  styles: `
    :host {
      display: block;
    }
    .block {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
    }
    .repo {
      margin: 0;
      font-weight: 600;
    }
    .line {
      margin: 0;
    }
    .secondary {
      color: var(--quader-text-muted);
    }
    .rows {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      margin: 0;
      padding: 0;
      list-style: none;
    }
    /* The owner and its button on one line; the name takes the room and breaks before it pushes the button off the line. The button
       stands on the middle of the name's first line (R-UI-175), not of the name and the username under it. */
    .row {
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      gap: var(--quader-space-3);
    }
    .row > .btn {
      flex: none;
      margin-block-start: calc((var(--quader-line) - 1.5rem) / 2);
    }
    .verdict {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
    }
    .verdict .line {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
    }
    .verdict .material-icons {
      flex: none;
      font-size: 1.25rem;
    }
    .verdict .ok {
      color: var(--quader-status-ok);
    }
    .verdict .bad {
      color: var(--quader-status-bad);
    }
    .add {
      display: flex;
      flex-wrap: wrap;
      align-items: flex-end;
      gap: 0 var(--quader-space-2);
    }
    .add quader-principal-field {
      inline-size: auto;
      flex: 0 1 20rem;
      min-inline-size: 0;
    }
    /* The button on the field's line, not on its margin below. */
    .add > .btn {
      margin-block-end: var(--quader-space-3);
    }
  `,
})
export class PackageOwnersOf {
  private readonly api = inject(OwnershipApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);

  /** `<project>/<key>` of the local repository. */
  readonly repository = input.required<string>();
  /** The package's normalized name. */
  readonly name = input.required<string>();
  readonly owners = input.required<PackageOwners>();
  /** The package lies in more than one repository that names owners: each block names its repository. */
  readonly several = input(false);
  /** Called after a change: the owners are read again. */
  readonly changed = input<() => Promise<void> | void>(() => undefined);

  protected readonly project = computed(() => splitRef(this.repository()).project);
  protected readonly repositoryLink = computed(() => ['/projects', this.project(), 'repositories', splitRef(this.repository()).key]);

  /** What the session may do here, asked once per package and repository (R-AUTHZ-023, cached for a minute). */
  private readonly rights = resource({
    params: () => ({ repository: this.repository(), name: this.name() }),
    loader: async ({ params }) => {
      const [manage, deploy, deployHere] = await this.session.check([
        { repository: params.repository, action: 'manage', package: params.name },
        { repository: params.repository, action: 'deploy', package: params.name },
        { repository: params.repository, action: 'deploy' },
      ]);
      return { manage, deploy, deployHere };
    },
  });
  /** `manage` on the package, or `content:bypass`: changes every owner and releases the last (R-AUTHZ-019). */
  private readonly manages = computed(() => (valueOf(this.rights)?.manage ?? false) || this.session.has('content:bypass'));
  /** An owner, itself or through a group, who may publish the name changes its owners too (R-AUTHZ-019). */
  private readonly ownsIt = computed(() => ownsAny(this.session.me()?.principals ?? [], this.owners().owners));
  protected readonly canChange = computed(
    () => this.manages() || (this.ownsIt() && (valueOf(this.rights)?.deploy ?? false)),
  );
  /**
   * The reader's own line (R-UI-028): for whoever may deploy in the repository, whether its next version of this name is theirs to
   * publish, which the check of R-AUTHZ-023 decides with the name's owners; null for a reader who publishes nothing here.
   */
  protected readonly verdict = computed<'can' | 'cannot' | null>(() => {
    const r = valueOf(this.rights);
    if (!r?.deployHere) return null;
    return r.deploy ? 'can' : 'cannot';
  });
  /** The question of **Why?**: the caller itself, `deploy` of this name. */
  protected readonly whyQuestion = computed<ExplainRequest>(() => ({ repository: this.repository(), package: this.name(), actions: ['deploy'] }));
  /** The last owner is released by a holder of `manage` alone; anyone else keeps it (409 `last_owner`). */
  protected readonly last = computed(() => this.owners().owners.length === 1);
  protected readonly removable = computed(() => this.canChange() && (!this.last() || this.manages()));
  /** The effective read admits `policies:read` and `manage` on the coordinate (R-AUTHZ-024). */
  protected readonly mayList = computed(() => this.session.has('policies:read') || this.manages());

  /** The person field reads the project's members for whoever may change the owners (Q-UI-1731). */
  protected readonly picker = ownerPicker(
    () => this.project(),
    () => this.canChange(),
  );
  /** The principals of the table, once read: their avatars and display names for the owners' rows. */
  protected readonly listed = signal<EffectivePermissions | null>(null);
  protected readonly described = computed<readonly PrincipalChoice[]>(() => [
    ...this.picker.members(),
    ...(this.listed()?.principals ?? []).map(choiceOfPrincipal),
  ]);
  private readonly known = computed(() => new Map(this.described().map((c) => [c.ref, c])));
  protected readonly ownerRefs = computed(() => this.owners().owners.map((o) => o.owner));

  protected readonly listOpen = signal(false);
  protected readonly chosen = signal<readonly string[]>([]);
  /** `add`, the identity being removed, or null. */
  protected readonly busy = signal<string | null>(null);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly addFailure = signal<ApiError | null>(null);
  /** The assistant's fill of the owner to add, by its reference (R-AGENT-011); the person adds it. */
  protected readonly marks = agentFill(
    'addPackageOwner',
    { owner: principals(this.chosen, () => this.picker.kinds(), { single: true }) },
    { closed: () => (this.canChange() ? null : 'Only an owner of the name or a manager of the repository changes its owners.') },
  );

  constructor() {
    // Removing an owner is asked from the owner's row (R-AGENT-011).
    inject(AgentForms).registerOpener('removePackageOwner', () => rowConfirmation('owner'), inject(DestroyRef));
  }
  /**
   * A conflict of the owner chosen: the answer names no field, so the sentence stands at the field until the choice changes (the field
   * settles `/owner` on its edit). A refused owner stands there by its pointer, in the owner's words (`ownerProblemText`).
   */
  protected readonly ownerTaken = computed(() => {
    const e = this.addFailure();
    return e?.code === 'already_exists' && !e.settled('/owner') ? $localize`:@@owners.problem.already:Already an owner.` : null;
  });
  protected readonly ownerWords = ownerProblemText;

  protected listLabel(): string {
    return $localize`:@@owners.list:Owners in ${this.repository()}:repository:`;
  }

  protected choiceOf(o: PackageOwner): PrincipalChoice {
    return ownerChoice(o, this.known());
  }

  protected nameOf(o: PackageOwner): string {
    return this.choiceOf(o).name;
  }

  protected async add(event: Event): Promise<void> {
    event.preventDefault();
    const owner = this.chosen()[0];
    if (!owner || this.busy()) return;
    this.busy.set('add');
    this.addFailure.set(null);
    this.failure.set(null);
    try {
      await this.api.addOwner(this.repository(), this.name(), owner, newIdempotencyKey());
      this.chosen.set([]);
      this.marks.clear();
      this.notifier.status($localize`:@@owners.added:Owner added.`);
      await this.changed()();
    } catch (e) {
      const error = asApiError(e);
      // A refused owner stands at the field; a refusal of the change itself (403, recent authentication) above the owners.
      if (error.code === 'already_exists' || error.fieldErrors.has('/owner')) this.addFailure.set(error);
      else this.failure.set(error);
    } finally {
      this.busy.set(null);
    }
  }

  /** Removes an owner; the last one is released, after a confirmation that says what a release means (R-AUTHZ-018 rule 3). */
  protected async remove(o: PackageOwner): Promise<void> {
    if (this.busy()) return;
    const release = this.last();
    if (release) {
      const answer = await this.confirm.ask({
        agentForm: 'removePackageOwner',
        title: $localize`:@@owners.release.title:Release ${this.name()}:name:?`,
        lines: [
          $localize`:@@owners.release.line:${this.nameOf(o)}:owner: is its last owner in ${this.repository()}:repository:. Released, the name has no owner: its next version needs someone who manages the repository, whose publish makes them its owners.`,
        ],
        confirmLabel: $localize`:@@owners.release:Release`,
      });
      if (answer === null) return;
    }
    this.busy.set(o.owner);
    this.failure.set(null);
    try {
      await this.api.removeOwner(this.repository(), this.name(), o.owner, release);
      this.notifier.status(release ? $localize`:@@owners.released:Name released.` : $localize`:@@owners.removed:Owner removed.`);
      await this.changed()();
    } catch (e) {
      this.failure.set(asApiError(e));
    } finally {
      this.busy.set(null);
    }
  }
}

/**
 * **Owners** in a package's Details (R-API-048, `PACKAGE_OWNERS_ACT` of views/acts.ts): the owners in each repository that holds the
 * package and has ownership, read when the Details show, again while they are seen (R-UI-213). Only a local repository of a format
 * whose names are claimed (`pinsAndClaims`, R-AUTHZ-018) keeps owners: a remote or virtual repository and the system's repository
 * of the ClamAV definitions would answer 404, so they are never asked. Nothing is drawn where no repository has ownership.
 */
@Component({
  selector: 'quader-package-owners',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ErrorNotice, Loading, PackageOwnersOf],
  template: `
    @if (failure(); as e) {
      <section class="owners" aria-labelledby="pkg-owners-heading">
        <h3 id="pkg-owners-heading" i18n="@@owners.heading">Owners</h3>
        <quader-error-notice [error]="e" (retry)="failure.retry()" />
      </section>
    } @else if (!held.hasValue()) {
      <quader-loading class="owners" i18n="@@owners.loading">Reading the package's owners.</quader-loading>
    } @else if (blocks().length > 0) {
      <section class="owners" aria-labelledby="pkg-owners-heading">
        <h3 id="pkg-owners-heading" i18n="@@owners.heading">Owners</h3>
        @for (b of blocks(); track b.repository) {
          <quader-package-owners-of
            [repository]="b.repository"
            [name]="name()"
            [owners]="b.owners"
            [several]="blocks().length > 1"
            [changed]="reread"
          />
        }
      </section>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .owners {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-4);
      margin-block-start: var(--quader-space-4);
    }
    h3 {
      margin: 0;
      font-size: var(--quader-text-size);
      font-weight: 600;
    }
  `,
})
export class PackageOwnersAct {
  private readonly api = inject(OwnershipApi);
  private readonly repositoriesApi = inject(RepositoriesApi);
  private readonly catalog = inject(FormatCatalog);

  readonly name = input.required<string>();
  readonly repositories = input.required<readonly string[]>();

  /** By value, so that new inputs of the same package read nothing again and keep what the blocks show. */
  private readonly params = computed(() => ({ name: this.name(), repositories: this.repositories() }), {
    equal: (a, b) => a.name === b.name && a.repositories.join('\n') === b.repositories.join('\n'),
  });
  protected readonly held = resource({
    params: () => this.params(),
    loader: ({ params }) => this.read(params.name, params.repositories),
  });
  protected readonly failure = failureOf(this.held);
  protected readonly blocks = computed(() => valueOf(this.held) ?? []);

  /** After a change of the owners: read again at once, in place. */
  protected readonly reread = (): Promise<void> => refreshResource(this.held, () => this.read(this.name(), this.repositories()));

  constructor() {
    // Another person adds an owner, a first publish under a reservation claims the name: read again while it is seen (R-UI-213).
    live({ reload: () => this.reread(), every: () => (this.held.hasValue() ? LIVE_IDLE_MS : null) });
  }

  /** The owners in each repository that keeps them; one where ownership is off or one the reader may not read is left out. */
  private async read(name: string, repositories: readonly string[]): Promise<readonly HeldOwners[]> {
    const owning = await this.owningOf(repositories);
    const answers = await Promise.all(
      owning.map(async (repository) => {
        const owners = await noneOnRefusal(this.api.owners(repository, name));
        return owners ? { repository, owners } : null;
      }),
    );
    // Where package ownership is off its owners decide nothing (R-AUTHZ-018): such a repository names none.
    return answers.filter((a): a is HeldOwners => a !== null && a.owners.checked);
  }

  /** The repositories of the last {@link owningOf} and what it found; a repository's class and format do not change while it is seen. */
  private owning: { readonly key: string; readonly found: Promise<readonly string[]> } | null = null;

  /**
   * The repositories among `repositories` that keep owners, in their order: the local ones of a format whose names are claimed, by
   * the list of the named repositories (R-API-063, 50 names a request) and the formats. Read once per set of repositories; a failed
   * read is read again by the next call.
   */
  private owningOf(repositories: readonly string[]): Promise<readonly string[]> {
    const key = repositories.join('\n');
    if (this.owning?.key === key) return this.owning.found;
    const found = this.readOwning(repositories);
    this.owning = { key, found };
    found.catch(() => {
      if (this.owning?.found === found) this.owning = null;
    });
    return found;
  }

  private async readOwning(repositories: readonly string[]): Promise<readonly string[]> {
    if (repositories.length === 0) return [];
    const [formats, rows] = await Promise.all([
      this.catalog.formats(),
      (async () => {
        const out: { readonly project: string; readonly key: string; readonly format: string }[] = [];
        for (let i = 0; i < repositories.length; i += 50) {
          // A refused list leaves the owners out, as a refused read of them does.
          out.push(...((await noneOnRefusal(collectAll(this.repositoriesApi.list({ name: repositories.slice(i, i + 50), class: 'local' })))) ?? []));
        }
        return out;
      })(),
    ]);
    const claimed = new Set(formats.filter((f) => f.pinsAndClaims && !f.systemOnly).map((f) => f.name));
    const local = new Set(rows.filter((r) => claimed.has(r.format)).map((r) => `${r.project}/${r.key}`));
    return repositories.filter((r) => local.has(r));
  }
}
