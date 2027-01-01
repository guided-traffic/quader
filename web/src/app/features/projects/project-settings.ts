import { formatNumber } from '@angular/common';
import { TimePipe } from '../../shared/time-pipe';
import { Component, DestroyRef, LOCALE_ID, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';
import { ApiError } from '../../api/problem';
import { Project, ProjectsApi } from '../../api/projects-api';
import { RepositoriesApi, Versioned } from '../../api/repositories-api';
import { collectAll } from '../../api/pagination';
import { VisibilityApi, VisibilityChoices } from '../../api/visibility-api';
import {
  VISIBILITY_LEVELS,
  VisibilityLevel,
  VisibilityLevelControl,
  installationReasons,
  isMoreOpen,
  levelName,
  restrictedNotes,
} from '../../shared/ui/visibility-level';
import { Notifier } from '../../core/notifier';
import { ProjectContext } from '../../core/project-context';
import { SessionStore } from '../../core/session-store';
import { PicturesApi } from '../../api/pictures-api';
import { isUpstreamProject } from '../../core/upstream-project';
import { PictureCard } from '../../shared/picture/picture-card';
import { PictureSubject } from '../../shared/picture/picture-subject';
import { ProjectMark } from '../../shared/ui/project-mark';
import { Needs } from '../../shared/access/needs';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError } from '../../shared/paged-resource';
import { ConflictResolver } from '../../shared/conflict-dialog';
import { TextField } from '../../shared/access/fields';
import { Disclosure } from '../../shared/ui/disclosure';
import { formatSize } from '../packages/format-size';
import { projectRoleLabel } from './project-roles';
import { PageHeader } from '../../shared/ui/page-header';
import { ProjectLimitsSection } from '../limits/project-limits-section';
import { ProjectSignatureAnchors } from './project-signature-anchors';
import { Busy } from '../../shared/ui/busy';
import { Loading } from '../../shared/ui/loading';
import { LoadedProjectStorageQuota, StorageQuotaApi } from '../../api/storage-quota-api';
import { LIVE_IDLE_MS, live } from '../../core/live-refresh';
import { quotaFigure, quotaRatio, quotaTitle, quotaTone } from '../../shared/quota/quota-model';
import { StorageMeter } from '../settings/storage/storage-meter';
import { ManagedByNote } from '../../shared/ui/managed-by-note';
import { withManagedLine } from '../../shared/managed-by';
import { ProjectStorageQuotaSection } from './project-storage-quota';
import { AgentForms, AgentMark } from '../../shared/agent-fill';
import { agentFill, oneOf } from '../../shared/agent-fill-map';

/**
 * The settings of one project (R-UI-041, R-UI-054, Q-UI-129, Q-UI-215): the display name and the description edited in place by
 * an Owner and `projects:write` (`PUT` with `If-Match`; a 412 opens the conflict dialog of R-UI-042), the visibility level of the project
 * with a save of its own (an administrator only; lowering names the repositories it lowers and asks first, Q-UI-229), the facts of the project
 * in a section of their own, and delete for `projects:write` under Advanced. Delete is offered only for a project without repositories and
 * service accounts; its policies go with it, and a 409 `project_not_empty` that races it is explained. The members,
 * repositories, policies and service accounts have screens of their own in the project's sidebar.
 */
@Component({
  selector: 'quader-project-settings',
  imports: [
    AgentMark,
    Loading,
    Busy,
    PageHeader,
    PictureCard,
    ProjectMark,
    TimePipe,
    ErrorNotice,
    Needs,
    Disclosure,
    ProjectLimitsSection,
    ProjectSignatureAnchors,
    ProjectStorageQuotaSection,
    StorageMeter,
    TextField,
    VisibilityLevelControl,
    ManagedByNote,
  ],
  template: `
    <quader-page-header heading="Settings" i18n-heading="@@project.settings" />
    <quader-managed-by-note [by]="record()?.managedBy" />

    @if (loadError(); as e) {
      <quader-error-notice [error]="e" (retry)="load()" />
    }
    @if (actionError(); as e) {
      <quader-error-notice [error]="e" />
    }

    @if (record(); as p) {
      <div class="settings">
        <form data-agent-form="replaceProject" (submit)="save($event)" novalidate>
          <div class="row">
            <quader-text-field
              width="name"
              i18n-label="@@project-dialog.display-name"
              label="Display name"
              name="displayName"
              [(value)]="displayName"
              [required]="true"
              [readonly]="!canEdit()"
              [error]="displayNameError()"
              [refusal]="saveError()"
              pointer="/displayName"
            />
            <quader-agent-mark [on]="marks.has('displayName')" />
            <quader-text-field width="name" i18n-label="@@project.key" label="Key" name="key" [value]="p.key" [readonly]="true" />
          </div>
          <quader-text-field
            width="name"
            i18n-label="@@project.description-optional"
            label="Description (optional)"
            name="description"
            type="textarea"
            [(value)]="description"
            [readonly]="!canEdit()"
            [refusal]="saveError()"
            pointer="/description"
          />
          <quader-agent-mark [on]="marks.has('description')" />
          @if (canEdit()) {
            <button class="btn btn-confirm" type="submit" [disabled]="busy() || !dirty()" [quaderBusy]="busy()" i18n="@@project.save-changes">Save changes</button>
          } @else {
            <quader-needs capability="projects:write" [project]="p.key" />
          }
        </form>

        <!-- The project's own icon (R-UI-051); upstream has none (R-AUTHZ-041). -->
        @if (canSetIcon()) {
          <section class="icon" aria-labelledby="project-icon">
            <h2 id="project-icon" i18n="@@picture.heading.icon">Icon</h2>
            <quader-picture-card [subject]="iconSubject()" [url]="p.avatarUrl" [access]="iconAccess()" (changed)="iconChanged($event)">
              <quader-project-mark size="large" [key]="p.key" [name]="p.displayName" [imageUrl]="p.avatarUrl" />
            </quader-picture-card>
          </section>
        }

        <quader-disclosure
          i18n-heading="@@project.visibility"
          heading="Visibility"
          [hint]="visibilitySummary()"
          [(expanded)]="visibilityOpen"
        >
          <form data-agent-form="setProjectVisibility" (submit)="saveVisibility($event)" novalidate>
            @if (choicesError(); as e) {
              <quader-error-notice [error]="e" (retry)="readChoices()" />
            }
            @if (visibilityError(); as e) {
              <quader-error-notice [error]="e" />
            }
            <quader-visibility-level
              i18n-label="@@project.visibility-level"
              label="Visibility level"
              subject="project"
              [value]="level()"
              (valueChange)="level.set($event)"
              [reasons]="levelReasons()"
              [notes]="levelNotes()"
              [disabled]="!canWrite()"
            />
            <quader-agent-mark [on]="levelMarks.has('level')" />
            @if (canWrite()) {
              <button class="btn btn-confirm" type="submit" [disabled]="busy() || !visibilityDirty()" [quaderBusy]="busy()">
                <ng-container i18n="@@project.save-changes">Save changes</ng-container>
                <span class="visually-hidden" i18n="@@project.save-visibility"> (visibility)</span>
              </button>
            } @else {
              <p class="muted" i18n="@@project.visibility-read-only">Only an administrator of Quader sets the visibility of a project.</p>
            }
          </form>
        </quader-disclosure>

        <quader-disclosure
          remember="project-settings.details"
          i18n-heading="@@project.details"
          heading="Details"
          [hint]="detailsHint()"
          class="first"
        >
          <dl class="facts">
            <!-- No line where the caller is not told the Owners (null, Q-AUTHZ-470): "None yet." says that there is none. -->
            @if (p.owners; as owners) {
              <dt i18n="@@project.owners">Owners</dt>
              <dd>
                @if (owners.length === 0) {
                  <span i18n="@@project.no-owners">None yet.</span>
                } @else {
                  <ul class="plain">
                    @for (a of owners; track a) {
                      <li translate="no">{{ a }}</li>
                    }
                  </ul>
                }
              </dd>
            }
            <dt i18n="@@project.your-role">Your role</dt>
            <dd>{{ p.role ? roleText(p.role) : '–' }}</dd>
            <dt i18n="@@project.counts">Contents</dt>
            <!-- Every count but the repositories comes only to a caller who may list what it counts (R-AUTHZ-026). -->
            <dd class="counts">
              @if (p.members !== undefined) {
                <span i18n="@@project.count-members">{p.members, plural, =1 {1&nbsp;member} other {{{ p.members }}&nbsp;members}}</span>
              }
              <span i18n="@@project.count-repositories">{p.repositories, plural, =1 {1&nbsp;repository} other {{{ p.repositories }}&nbsp;repositories}}</span>
              @if (p.policies !== undefined) {
                <span i18n="@@project.count-policies">{p.policies, plural, =1 {1&nbsp;policy} other {{{ p.policies }}&nbsp;policies}}</span>
              }
              @if (p.serviceAccounts !== undefined) {
                <span i18n="@@project.count-service-accounts"
                  >{p.serviceAccounts, plural, =1 {1&nbsp;service account} other {{{ p.serviceAccounts }}&nbsp;service accounts}}</span
                >
              }
            </dd>
            <dt i18n="@@project.size">Size</dt>
            <!-- With a storage quota the figure against it and its meter (R-STOR-029), from the quota's read where the caller may
                 read it, which counts every repository of the project; the exact bytes its title. -->
            <dd [attr.title]="exactBytes(used())">
              @if (quotaBytes(); as q) {
                <span class="meter-line"
                  ><quader-storage-meter [ratio]="quotaRatio()" [tone]="quotaTone()" [label]="quotaTitle()" /><span class="figure">{{
                    quotaFigure()
                  }}</span></span
                >
                @if (quotaRatio() >= 1) {
                  <!-- The state as the status badge of a line, then what it means, one line each (R-UI-044). -->
                  <span class="line"
                    ><span class="bad"
                      ><span class="material-icons" aria-hidden="true">error</span
                      ><ng-container i18n="@@project.quota.reached">Quota reached</ng-container></span
                    ></span
                  >
                  <span class="line" i18n="@@project.quota.refused">Uploads to the project's repositories are refused.</span>
                  <!-- A cache fill is never refused by a quota and counts (the owner's choice of 2026-12-06, R-STOR-029): say how much of
                       the figure the remote repositories' caches hold. -->
                  @if (cached(); as c) {
                    <span class="line" i18n="@@project.quota.cached">{{ c }} of it is cached content of the project's remote repositories, which a quota does not refuse.</span>
                  }
                }
              } @else {
                {{ size(used()) }}
              }
            </dd>
            <!-- A quota an administrator set, for whoever may not change it; nothing where there is none (R-STOR-029). -->
            @if (!canSetQuota() && quotaBytes(); as q) {
              <dt i18n="@@project.quota.field">Storage quota</dt>
              <dd i18n="@@project.quota.set-by-admin">{{ size(q) }}, set by an administrator</dd>
            }
            <dt i18n="@@project.updated">Last changed</dt>
            <dd>{{ p.updatedAt | time }}</dd>
          </dl>
        </quader-disclosure>

        <!-- The project's storage quota, set by an instance administrator (R-STOR-029). -->
        @if (canSetQuota()) {
          <quader-project-storage-quota [project]="p.key" [loaded]="quota()" (changed)="quota.set($event)" />
        }

        <!-- The project's trust anchors while the administrator allows them (R-SIG-037). -->
        <quader-project-signature-anchors [project]="p.key" />

        <!-- >>> W-26 limits -->
        @if (limitsShown()) {
          <quader-project-limits [project]="p.key" />
        }
        <!-- <<< W-26 limits -->

        @if (canWrite()) {
          <quader-disclosure
            i18n-heading="@@project.advanced"
            heading="Advanced"
            i18n-hint="@@project.advanced-hint"
            hint="Delete this project."
          >
            <p id="project-delete-note" class="muted">
              @if (empty()) {
                <ng-container i18n="@@project.delete-note-empty">The project's policies are deleted with it.</ng-container>
              } @else {
                <ng-container i18n="@@project.delete-note"
                  >A project can be deleted when no repository and no service account belongs to it. Move or delete the repositories and delete the service accounts first.</ng-container
                >
              }
            </p>
            <button
              class="btn btn-danger"
              type="button"
              [disabled]="busy() || !empty()" [quaderBusy]="busy()"
              aria-describedby="project-delete-note"
              (click)="remove()"
              i18n="@@project.delete"
            >
              Delete project
            </button>
          </quader-disclosure>
        }
      </div>
    } @else if (!loadError()) {
      <quader-loading size="page" i18n="@@settings.loading">Loading the settings.</quader-loading>
    }
  `,
  styleUrl: '../../shared/access/access.scss',
  styles: `
    .settings {
      max-inline-size: var(--quader-settings-measure);
    }
    form {
      padding-block-end: var(--quader-space-6);
    }
    .row {
      display: grid;
      grid-template-columns: minmax(0, 5fr) minmax(0, 4fr);
      gap: var(--quader-space-6);
    }
    @media (max-width: 40rem) {
      .row {
        grid-template-columns: minmax(0, 1fr);
      }
    }
    /* An open section among the closed ones: their line above it, their heading. */
    .icon {
      padding-block: var(--quader-space-3) var(--quader-space-5);
      border-block-start: 1px solid var(--quader-border);
      h2 {
        margin-block: 0 var(--quader-space-3);
        font-size: var(--quader-text-size);
        font-weight: 600;
      }
    }
    .plain {
      margin: 0;
      padding: 0;
      list-style: none;
    }
    /* The size against a storage quota: the meter, then the figure, on the text's line (the box's top on the line's top, so the figure
       stands where a plain size stands); the reached quota's lines under it. */
    .meter-line {
      display: inline-flex;
      vertical-align: top;
      align-items: flex-start;
      gap: var(--quader-space-2);
    }
    .figure {
      font-variant-numeric: tabular-nums;
      white-space: nowrap;
    }
    .line {
      display: block;
      margin-block-start: var(--quader-space-1);
    }
    /* The counts the caller may read, one after the other: "3 members, 2 repositories". */
    .counts > span + span::before {
      content: ', ';
    }
  `,
})
export class ProjectSettings {
  /** Route parameter `:project`. */
  readonly project = input.required<string>();

  private readonly locale = inject(LOCALE_ID);
  private readonly api = inject(ProjectsApi);
  private readonly conflicts = inject(ConflictResolver);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly router = inject(Router);
  private readonly context = inject(ProjectContext);
  private readonly session = inject(SessionStore);
  private readonly repositories = inject(RepositoriesApi);
  private readonly visibilityApi = inject(VisibilityApi);
  private readonly quotas = inject(StorageQuotaApi);

  private readonly versioned = signal<Versioned<Project> | null>(null);
  protected readonly record = computed(() => this.versioned()?.value ?? null);
  protected readonly displayName = signal('');
  protected readonly description = signal('');
  private readonly attempted = signal(false);
  private readonly saveError = signal<ApiError | null>(null);
  protected readonly dirty = computed(() => {
    const p = this.record();
    return p !== null && (this.displayName().trim() !== p.displayName || this.description().trim() !== (p.description ?? ''));
  });
  protected readonly choicesError = signal<ApiError | null>(null);
  protected readonly loadError = signal<ApiError | null>(null);

  /** The chosen level; the stored one is `record().visibility`. */
  protected readonly level = signal<VisibilityLevel>('private');
  protected readonly visibilityError = signal<ApiError | null>(null);
  /** The caller's choices (R-API-076): Public is off while unavailable (R-UI-053), a restricted level for whom may not choose it
   * (R-UI-141), except the level the project has, which it keeps. */
  private readonly choices = signal<VisibilityChoices | null>(null);
  protected readonly visibilityDirty = computed(() => {
    const p = this.record();
    return p !== null && this.level() !== p.visibility;
  });
  /** For a reader who cannot change the level the group is read-only with its own sentence; the options carry no reasons. */
  protected readonly levelReasons = computed(() =>
    this.canWrite() ? installationReasons(this.choices(), this.record()?.visibility ?? null) : {},
  );
  protected readonly levelNotes = computed(() =>
    this.canWrite() ? restrictedNotes(this.choices(), this.record()?.visibility ?? null) : {},
  );
  protected readonly visibilitySummary = computed(() => {
    switch (this.record()?.visibility) {
      case 'internal':
        return $localize`:@@project.visibility-summary-internal:This project is internal.`;
      case 'public':
        return $localize`:@@project.visibility-summary-public:This project is public.`;
      default:
        return $localize`:@@project.visibility-summary-private:This project is private.`;
    }
  });
  /** The hint of **Details** announces the Owners only to who is told them (Q-AUTHZ-470). */
  protected readonly detailsHint = computed(() =>
    this.record()?.owners
      ? $localize`:@@project.details-hint:Who owns the project, your role in it and what it holds.`
      : $localize`:@@project.details-hint-reader:Your role in the project and what it holds.`,
  );
  protected readonly actionError = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  protected readonly visibilityOpen = signal(false);

  protected readonly canWrite = computed(() => this.session.has('projects:write'));
  /** Changing the display name and the description: `projects:write`, or the Owner role of the project (R-AUTHZ-026). */
  protected readonly canEdit = computed(() => this.canWrite() || this.session.isOwnerOf(this.project()));

  private readonly pictures = inject(PicturesApi);
  /** Whoever changes the name and the description sets the icon (R-AUTHZ-026); the project upstream takes none. */
  protected readonly canSetIcon = computed(() => this.canEdit() && !isUpstreamProject(this.project()));
  protected readonly iconSubject = computed<PictureSubject>(() => ({ kind: 'project', name: this.record()?.displayName || this.project() }));
  protected readonly iconAccess = computed(() => this.pictures.project(this.project()));
  /** The new icon on the page and on every mark of the project; the loaded `ETag` stays good, as a picture is no new version (Q-API-623). */
  protected iconChanged(avatarUrl: string | null): void {
    this.versioned.update((v) => (v ? { ...v, value: { ...v.value, avatarUrl } } : v));
    this.context.setPicture(this.project(), avatarUrl);
  }

  /** The assistant's fill of the name and the description (R-AGENT-011); the key is fixed, and the person saves (R-AGENT-004). */
  protected readonly marks = agentFill(
    'replaceProject',
    { displayName: this.displayName, description: this.description },
    {
      values: () => ({ key: this.project(), displayName: this.displayName().trim(), description: this.description().trim() }),
      closed: () => (this.canEdit() ? null : 'Only an Owner of the project or an administrator changes its name and description.'),
      missing: (member) =>
        member === 'key' ? 'The key of a project is fixed.' : `The section of ${member} is elsewhere on this page, or on the project's screen.`,
    },
  );
  /** The assistant's fill of the level; a lower level asks the person first, on the save (R-AGENT-011). */
  protected readonly levelMarks = agentFill(
    'setProjectVisibility',
    { level: oneOf(this.level, VISIBILITY_LEVELS, { open: () => this.visibilityOpen.set(true) }) },
    { closed: () => (this.canWrite() ? null : 'Only an administrator of Quader sets the visibility of a project.') },
  );
  /** The section **Download limits**: for an Owner and the holders of `limits:read` (R-UI-180). */
  protected readonly limitsShown = computed(() => this.session.has('limits:read') || this.session.isOwnerOf(this.project()));
  protected readonly roleText = projectRoleLabel;
  protected readonly size = formatSize;
  protected readonly empty = computed(() => {
    const p = this.record();
    return p !== null && p.repositories === 0 && p.serviceAccounts === 0;
  });

  /**
   * The project's storage quota as its read answered (R-STOR-029), with its `ETag`; null while unread and for a caller who may not read
   * it (no member and no `projects:read`), who sees the project's own figures.
   */
  protected readonly quota = signal<LoadedProjectStorageQuota | null>(null);
  /** Setting the quota: an instance administrator, `limits:write` (R-AUTHZ-040). */
  protected readonly canSetQuota = computed(() => this.session.has('limits:write'));
  /** The size: every repository of the project from the quota's read, else the project's figure for the caller (Q-STOR-545). */
  protected readonly used = computed(() => this.quota()?.value.usedBytes ?? this.record()?.logicalBytes ?? 0);
  protected readonly quotaBytes = computed(() => {
    const q = this.quota();
    return q ? q.value.quotaBytes : (this.record()?.quotaBytes ?? null);
  });
  protected readonly quotaRatio = computed(() => quotaRatio(this.used(), this.quotaBytes() ?? 0));
  /** The part of the size the caches of the project's remote repositories hold, from the quota's read; null for none or unread. */
  protected readonly cached = computed(() => {
    const bytes = this.quota()?.value.cachedBytes ?? 0;
    return bytes > 0 ? formatSize(bytes) : null;
  });
  protected readonly quotaTone = computed(() => quotaTone(this.quotaRatio()));
  protected readonly quotaTitle = computed(() => quotaTitle(this.used(), this.quotaBytes() ?? 0));
  protected readonly quotaFigure = computed(() => quotaFigure(this.used(), this.quotaBytes() ?? 0));

  /** The tooltip of the size: the exact bytes, gross (Q-STOR-155, R-STOR-049), and what the figure counts. */
  protected exactBytes(used: number): string {
    const bytes = formatNumber(used, this.locale, '1.0-0');
    return used === 1
      ? $localize`:@@project.size-title-one:1\u00a0byte, gross: every file in the project's repositories in full, also where the store keeps one copy for several.`
      : $localize`:@@project.size-title:${bytes}:bytes:\u00a0bytes, gross: every file in the project's repositories in full, also where the store keeps one copy for several.`;
  }

  constructor() {
    effect(() => {
      this.project();
      untracked(() => void this.load());
    });
    // The size changes with every upload: the quota's figures are read again while the page is seen (R-UI-213).
    live({ reload: () => this.readQuota(), every: () => (this.quota() ? LIVE_IDLE_MS : null) });
    // The delete's confirmation, opened for the assistant as by the section's button (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'deleteProject',
      () => {
        if (!this.canWrite()) return 'Only an administrator of Quader deletes a project.';
        if (!this.empty()) return 'The project still holds repositories or service accounts: they are moved or deleted first.';
        return void this.remove();
      },
      inject(DestroyRef),
    );
  }

  /**
   * The quota and the project's size. A caller who may not read it (403) keeps the project's own figures; another failure keeps what
   * was shown and is thrown, so that the live read waits longer (the section's figures are no view of their own).
   */
  private async readQuota(): Promise<void> {
    const key = this.project();
    try {
      const q = await this.quotas.project(key);
      if (key === this.project()) this.quota.set(q);
    } catch (e) {
      const failure = asApiError(e);
      if (failure.status === 403 || failure.status === 404) {
        if (key === this.project()) this.quota.set(null);
        return;
      }
      throw failure;
    }
  }

  protected async load(): Promise<void> {
    this.readChoices();
    void this.readQuota().catch(() => undefined);
    try {
      const keepEdits = this.dirty();
      const loaded = await this.api.get(this.project());
      // The failure stays until the answer, so the notice stays in place while it reads again (R-UI-216).
      this.loadError.set(null);
      this.show(loaded, keepEdits);
    } catch (e) {
      this.versioned.set(null);
      this.loadError.set(asApiError(e));
    }
  }

  /**
   * The levels the installation offers. Their failure is shown in the section and read again by its notice and with the page
   * (R-UI-216): without them every level read as open to choose, the restricted ones and public among them.
   */
  protected readChoices(): void {
    this.visibilityApi.choices().then(
      (c) => {
        this.choicesError.set(null);
        this.choices.set(c);
      },
      (e: unknown) => this.choicesError.set(asApiError(e)),
    );
  }

  private show(loaded: Versioned<Project>, keepEdits = false): void {
    this.versioned.set(loaded);
    if (!keepEdits) {
      this.displayName.set(loaded.value.displayName);
      this.description.set(loaded.value.description ?? '');
    }
    this.level.set(loaded.value.visibility);
  }

  /**
   * Saves the level with its own request (`PUT .../visibility`, R-API-057). Lowering lists the repositories it lowers and asks
   * first (Q-UI-229); raising asks nothing. The answer's `lowered` is part of the success message.
   */
  protected async saveVisibility(event: Event): Promise<void> {
    event.preventDefault();
    const current = this.versioned();
    const level = this.level();
    if (!current || level === current.value.visibility) return;
    this.busy.set(true);
    this.visibilityError.set(null);
    try {
      if (isMoreOpen(current.value.visibility, level) && !(await this.confirmLowering(current.value, level))) return;
      const result = await this.api.setVisibility(current.value.key, level, current.etag);
      this.show(result.project, true);
      this.levelMarks.clear();
      void this.context.refresh();
      this.notifier.status(
        result.lowered.length === 0
          ? $localize`:@@project.visibility-saved:Visibility saved.`
          : result.lowered.length === 1
            ? $localize`:@@project.visibility-saved-lowered-one:Visibility saved. 1\u00a0repository was lowered with it.`
            : $localize`:@@project.visibility-saved-lowered:Visibility saved. ${result.lowered.length}:count:\u00a0repositories were lowered with it.`,
      );
    } catch (e) {
      this.visibilityError.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  /** The repositories whose levels are above the new level, from the project's repository list. */
  private async confirmLowering(project: Project, level: VisibilityLevel): Promise<boolean> {
    const all = await collectAll(this.repositories.list({ project: project.key }));
    const lowered = all.filter((r) => isMoreOpen(r.visibility.artifacts, level) || isMoreOpen(r.visibility.wiki, level));
    const answer = await this.confirmer.ask({
      agentForm: 'setProjectVisibility',
      title: $localize`:@@project.lower-title:Lower project ${project.key}:key: to ${levelName(level)}:level:?`,
      lines: withManagedLine(
        [
          lowered.length === 0
            ? $localize`:@@project.lower-none:No repository is above the new level. Anyone who reads the project only through its visibility loses access.`
            : $localize`:@@project.lower-text:These repositories are lowered with the project. Anyone who reads them only through their visibility loses access.`,
        ],
        project.managedBy,
      ),
      items: lowered.map(
        (r) =>
          `${r.key}: ${levelName(r.visibility.artifacts)}` +
          (r.visibility.wiki === r.visibility.artifacts ? '' : ` / ${levelName(r.visibility.wiki)}`) +
          ` → ${levelName(isMoreOpen(r.visibility.artifacts, level) ? level : r.visibility.artifacts)}`,
      ),
      confirmLabel: $localize`:@@project.lower-confirm:Lower the visibility`,
    });
    return answer !== null;
  }

  /** The display name is required and at most 128 characters (R-UI-041); the server's refusal stands before it until the name changes. */
  protected displayNameError(): string | null {
    return this.attempted() && !this.displayNameValid()
      ? $localize`:@@project-dialog.display-name-invalid:The display name is required, 1 to 128\u00a0characters.`
      : null;
  }

  private displayNameValid(): boolean {
    const name = this.displayName().trim();
    return name.length >= 1 && name.length <= 128;
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    this.attempted.set(true);
    const current = this.versioned();
    if (!current || !this.dirty() || !this.displayNameValid()) return;
    const stored = current.value;
    const body = { displayName: this.displayName().trim(), description: this.description().trim() };
    const patch: Record<string, unknown> = {};
    if (body.displayName !== stored.displayName) patch['displayName'] = body.displayName;
    if (body.description !== (stored.description ?? '')) patch['description'] = body.description;
    this.busy.set(true);
    this.saveError.set(null);
    this.actionError.set(null);
    try {
      const result = await this.conflicts.save<Project>({
        etag: current.etag,
        patch,
        fields: {
          '/displayName': $localize`:@@project-dialog.display-name:Display name`,
          '/description': $localize`:@@project.description-optional:Description (optional)`,
        },
        send: (etag) => this.api.replace(stored.key, { key: stored.key, ...body }, etag),
        reload: () => this.api.get(stored.key),
      });
      if (result.outcome === 'dismissed') return;
      this.show(result.current);
      if (result.outcome === 'reloaded') return;
      this.attempted.set(false);
      this.marks.clear();
      void this.context.refresh();
      this.notifier.status($localize`:@@project.saved:Project saved.`);
    } catch (e) {
      const failure = asApiError(e);
      this.saveError.set(failure);
      this.actionError.set(failure);
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove(): Promise<void> {
    const p = this.record();
    if (!p) return;
    const answer = await this.confirmer.ask({
      agentForm: 'deleteProject',
      title: $localize`:@@project.delete-title:Delete project ${p.key}:key:?`,
      lines: [
        $localize`:@@project.delete-text:The project, its permission policies and its member entries are deleted. The policies stop granting at once on every replica. This cannot be undone.`,
      ],
      confirmLabel: $localize`:@@project.delete-confirm:Delete project`,
      typeToConfirm: p.key,
    });
    if (answer === null) return;
    this.busy.set(true);
    this.actionError.set(null);
    try {
      await this.api.delete(p.key);
      this.notifier.status($localize`:@@project.deleted:Project deleted.`);
      this.context.forget(p.key);
      void this.context.refresh();
      await this.router.navigate(['/projects']);
    } catch (e) {
      // 409 project_not_empty when a repository or an account arrived since the page was read.
      this.actionError.set(asApiError(e));
      void this.load();
    } finally {
      this.busy.set(false);
    }
  }
}
