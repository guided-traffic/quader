import { NgTemplateOutlet } from '@angular/common';
import { Component, DestroyRef, LOCALE_ID, booleanAttribute, computed, effect, inject, input, output, resource, signal, untracked } from '@angular/core';
import { AgentForms, AgentMark } from '../../shared/agent-fill';
import { agentFill, oneOf, text, unless } from '../../shared/agent-fill-map';
import { firstValueFrom } from 'rxjs';
import { newIdempotencyKey } from '../../api/client';
import { Job, JobReference } from '../../api/jobs-api';
import { ApiError } from '../../api/problem';
import { CacheInvalidation, CacheScope, RepositoriesApi, repoRef } from '../../api/repositories-api';
import { StorageQuotaApi } from '../../api/storage-quota-api';
import { docHref } from '../../core/help-topics';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { noticeBeside } from '../../shared/field-errors';
import { formatCount } from '../../shared/format-count';
import { JobProgress } from '../../shared/job-progress';
import { asApiError, valueOf } from '../../shared/paged-resource';
import { Busy } from '../../shared/ui/busy';
import { Checkbox } from '../../shared/ui/checkbox';
import { DIALOG_DATA, DialogClose, DialogRef, DialogTitle, QuaderDialog } from '../../shared/ui/dialog';
import { Disclosure } from '../../shared/ui/disclosure';
import { formatSize } from '../packages/format-size';
import { MemberState } from '../upstream/upstream-words';

/** The members of an invalidation that stand at a field of the dialog. */
export const INVALIDATE_FIELDS: readonly string[] = ['/path'];

/**
 * **Delete cache** of a project's disabled remote repository (repositories-and-proxy.md Q-REPO-505), in the section **Advanced** of its
 * settings after **Enable repository**. The parent places it only for a disabled remote; it shows itself to exactly whom the server
 * admits, a holder of `delete` on the repository or an administrator, by the server's own permission check. A caller who may not change
 * the settings (a holder of `delete` through a policy) gets it `alone`: in a section **Advanced** of its own, which holds nothing else.
 * A well-known registry of the project `upstream` is not a disabled repository to its reader: its words are the registry's state, as its
 * badge and its page in the admin area say them (`registry`, R-UI-190).
 * It reads what the cache holds (`usedBytes` of the repository's storage figures, R-STOR-049) once and shows nothing while it holds
 * nothing; a failed read keeps the action with a sentence without a figure.
 * The button asks first, then requests `DELETE …/cache` and follows the job `remote-cache-delete` in its place; a deletion that already
 * waits or runs (`cache_delete_running`) is followed the same way. When the job ends the figure is read again, so the line says what is
 * left.
 */
@Component({
  selector: 'quader-remote-cache',
  imports: [Busy, Disclosure, ErrorNotice, JobProgress, NgTemplateOutlet],
  template: `
    @if (shown()) {
      @if (alone()) {
        <quader-disclosure
          class="advanced"
          i18n-heading="@@repo.detail.advanced"
          heading="Advanced"
          [hint]="advancedHint()"
        >
          <ng-container *ngTemplateOutlet="act" />
        </quader-disclosure>
      } @else {
        <ng-container *ngTemplateOutlet="act" />
      }
    }
    <ng-template #act>
      <section class="advanced-action" id="cache" aria-labelledby="repo-cache">
        <h3 id="repo-cache" i18n="@@repo.cache.heading">Delete cache</h3>
        @if (job(); as id) {
          <quader-job-progress [jobId]="id" [label]="progressLabel" (finished)="ended($event)" />
        } @else {
          <p class="hint" data-testid="remote-cache-held">{{ held() }}</p>
          @if (failure(); as f) {
            <quader-error-notice [error]="f" />
          }
          <button class="btn btn-danger" type="button" [disabled]="busy()" [quaderBusy]="busy()" (click)="remove()" i18n="@@repo.cache.delete">
            Delete cache
          </button>
        }
      </section>
    </ng-template>
  `,
  styles: `
    .advanced-action {
      padding-block-end: var(--quader-space-4);
    }
    /* The page's .details h3 of the sections beside it, which does not reach into this component. */
    h3 {
      margin: 0 0 var(--quader-space-2);
      font-size: var(--quader-text-size);
      font-weight: 600;
    }
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
    quader-error-notice {
      display: block;
      margin-block-end: var(--quader-space-3);
    }
  `,
})
export class RemoteCacheSection {
  private readonly repositories = inject(RepositoriesApi);
  private readonly storage = inject(StorageQuotaApi);
  private readonly confirm = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly locale = inject(LOCALE_ID);
  private readonly session = inject(SessionStore);

  readonly project = input.required<string>();
  readonly repository = input.required<string>();
  /** In a section **Advanced** of its own, for a caller whose page has none. */
  readonly alone = input(false, { transform: booleanAttribute });
  /** The state of a well-known registry that is off, whose words the section uses; null for a project's repository. */
  readonly registry = input<MemberState | null>(null);
  protected readonly ref = computed(() => repoRef(this.project(), this.repository()));

  /** The server's answer to `delete` on the repository, the permission of `DELETE …/cache` (Q-REPO-505), or the administrator role. */
  private readonly allowed = resource({
    params: () => this.ref(),
    loader: async ({ params }) => (await this.session.check([{ repository: params, action: 'delete' }]))[0] || this.session.hasRole('admin'),
  });

  /** What the cache holds: the repository's gross size, its untrashed files (R-STOR-049); read only for a caller who may delete it. */
  private readonly figures = resource({
    params: () => (valueOf(this.allowed) === true ? { project: this.project(), key: this.repository() } : undefined),
    loader: ({ params }) => this.storage.repository(params.project, params.key),
  });
  /** The cache's bytes; null while unread or after a failed read. */
  private readonly bytes = computed(() => valueOf(this.figures)?.usedBytes ?? null);

  /** The deletion this page follows, while it waits or runs. */
  protected readonly job = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly progressLabel = $localize`:@@repo.cache.progress:Deleting the cache`;

  /** For a caller the server admits: while the deletion runs; else once the read says the cache holds something, or failed. */
  protected readonly shown = computed(
    () => valueOf(this.allowed) === true && (this.job() !== null || (this.bytes() ?? 0) > 0 || this.figures.error() != null),
  );

  /** The line under **Advanced** of its own: the repository's state in the words its page uses for it. */
  protected readonly advancedHint = computed(() => {
    switch (this.registry()) {
      case null:
        return $localize`:@@repo.cache.advanced-hint:Delete the cache of this disabled repository.`;
      case 'not-switched-on':
        return $localize`:@@repo.cache.advanced-hint-not-switched-on:Delete the cache of this registry, which is not switched on.`;
      case 'switched-off':
        return $localize`:@@repo.cache.advanced-hint-switched-off:Delete the cache of this registry, which is switched off.`;
      default:
        return $localize`:@@repo.cache.advanced-hint-off:Delete the cache of this registry, which is off.`;
    }
  });

  protected readonly held = computed(() => {
    const bytes = this.bytes();
    if (this.registry() !== null) {
      return bytes === null
        ? $localize`:@@repo.cache.registry-held-unknown:Its cache takes storage while the registry is off.`
        : $localize`:@@repo.cache.registry-held:Its cache holds ${formatSize(bytes, this.locale)}:size: that take storage while the registry is off.`;
    }
    return bytes === null
      ? $localize`:@@repo.cache.held-unknown:Its cache takes storage while the repository is disabled.`
      : $localize`:@@repo.cache.held:Its cache holds ${formatSize(bytes, this.locale)}:size: that take storage while the repository is disabled.`;
  });

  /** What the question says of the deletion: gone for good, fetched anew once the repository or the registry serves again. */
  private question(bytes: number | null): string {
    if (this.registry() !== null) {
      return bytes === null
        ? $localize`:@@repo.cache.registry-question-unknown:Everything it cached is deleted for good. Switched on, the registry fetches what a client asks for from its upstream anew.`
        : $localize`:@@repo.cache.registry-question:The ${formatSize(bytes, this.locale)}:size: it cached are deleted for good. Switched on, the registry fetches what a client asks for from its upstream anew.`;
    }
    return bytes === null
      ? $localize`:@@repo.cache.question-unknown:Everything it cached is deleted for good. Enabled again, the repository fetches what a client asks for from its upstream anew.`
      : $localize`:@@repo.cache.question:The ${formatSize(bytes, this.locale)}:size: it cached are deleted for good. Enabled again, the repository fetches what a client asks for from its upstream anew.`;
  }

  /** Asks first, naming what goes and that it does not come back from here; then queues the job and follows it. */
  constructor() {
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    // Deleting the cache, opened for the assistant as by its button (R-AGENT-011).
    forms.registerOpener('deleteRepositoryCache', () => (this.shown() && !this.job() ? void this.remove() : 'The cache of this repository cannot be deleted here now.'), destroyed);
  }

  protected async remove(): Promise<void> {
    if (this.busy() || this.job()) return;
    const bytes = this.bytes();
    const answer = await this.confirm.ask({
      agentForm: 'deleteRepositoryCache',
      title: $localize`:@@repo.cache.title:Delete the cache of ${this.ref()}:key:?`,
      lines: [this.question(bytes)],
      confirmLabel: $localize`:@@repo.cache.confirm:Delete cache`,
    });
    if (!answer) return;
    this.failure.set(null);
    this.busy.set(true);
    try {
      this.job.set((await this.repositories.deleteCache(this.ref(), newIdempotencyKey())).id);
    } catch (e) {
      const error = asApiError(e);
      const running = error.code === 'cache_delete_running' ? (error.problem?.['job'] as JobReference | undefined)?.id : undefined;
      if (running) this.job.set(running);
      else this.failure.set(error);
    } finally {
      this.busy.set(false);
    }
  }

  /**
   * The job ended: the figure is read again, so the line goes or says what is left. A job that stopped early (the repository serves
   * again, deletions are paused) or failed says so instead of "deleted".
   */
  protected ended(job: Job): void {
    this.job.set(null);
    this.figures.reload();
    const result = job.result as { paused?: boolean; enabled?: boolean } | null;
    if (job.state === 'succeeded' && !result?.paused && !result?.enabled) {
      this.notifier.status($localize`:@@repo.cache.done:The cache is deleted.`);
    } else {
      this.notifier.alert($localize`:@@repo.cache.stopped:The cache deletion stopped before its end. What is left stays in the cache.`);
    }
  }
}

/** What the dialog of **Invalidate cache** is about: the repository and whether it is virtual, whose cache is merged metadata only. */
export interface CacheInvalidateData {
  readonly ref: string;
  readonly virtual: boolean;
}

/**
 * The dialog of **Invalidate cache** (R-UI-011, Q-UI-2098): the question says what happens and what stays; the path prefix, and on a
 * remote what is invalidated, wait under **Advanced**, with the whole repository and both kinds of entry as the values in their fields.
 * It requests `POST …/cache/invalidate` itself, keeps a refusal in place (a bad prefix at its field) and closes with the count of the
 * cached metadata entries the invalidation covers.
 */
@Component({
  selector: 'quader-cache-invalidate-dialog',
  imports: [AgentMark, Busy, DialogClose, DialogTitle, Disclosure, ErrorNotice, SelectField, TextField],
  template: `
    <h2 quaderDialogTitle data-agent-form="invalidateRepositoryCache">{{ title }}</h2>
    <form data-agent-form="invalidateRepositoryCache" (submit)="submit($event)" novalidate>
      <div class="dialog-body">
        <p>{{ line }}</p>
        @if (notice(); as f) {
          <quader-error-notice [error]="f" />
        }
        <quader-disclosure [inline]="true" i18n-heading="@@repo.detail.advanced" heading="Advanced" [(expanded)]="advanced">
          <quader-text-field
            width="name"
            name="prefix"
            i18n-label="@@repo.cache.invalidate.prefix"
            label="Path prefix"
            i18n-hint="@@repo.cache.invalidate.prefix-hint"
            hint="Empty for the whole repository. A path or package name as whole segments: @acme covers @acme/util, not @acmecorp/util."
            [(value)]="prefix"
            [refusal]="failure()"
            pointer="/path"
          />
          <quader-agent-mark [on]="marks.has('path')" />
          @if (!data.virtual) {
            <quader-select-field
              name="scope"
              i18n-label="@@repo.cache.invalidate.scope"
              label="What is invalidated"
              [options]="scopes"
              [(value)]="scope"
            />
            <quader-agent-mark [on]="marks.has('scope')" />
          }
        </quader-disclosure>
      </div>
      <div class="dialog-actions">
        <button class="btn btn-tertiary" type="button" quaderDialogClose cdkFocusInitial i18n="@@repo.cache.invalidate.cancel">Cancel</button>
        <button class="btn btn-confirm" type="submit" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@repo.cache.invalidate.confirm">
          Invalidate cache
        </button>
      </div>
    </form>
  `,
  styles: `
    p {
      margin-block: 0 var(--quader-space-3);
    }
    quader-error-notice {
      display: block;
      margin-block-end: var(--quader-space-3);
    }
  `,
})
export class CacheInvalidateDialog {
  protected readonly data = inject<CacheInvalidateData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<number>>(DialogRef);
  private readonly repositories = inject(RepositoriesApi);

  protected readonly title = $localize`:@@repo.cache.invalidate.title:Invalidate the cache of ${this.data.ref}:key:?`;
  protected readonly line = this.data.virtual
    ? $localize`:@@repo.cache.invalidate.virtual-line:The next request for each package merges its metadata from the members again. The members' own caches are not touched.`
    : $localize`:@@repo.cache.invalidate.line:The next request for each package asks the upstream again. Cached files stay, and while the upstream cannot be reached the cached copy is still served.`;
  protected readonly scopes: readonly SelectOption[] = [
    { value: 'all', label: $localize`:@@repo.cache.invalidate.scope-all:Metadata and misses` },
    { value: 'metadata', label: $localize`:@@repo.cache.invalidate.scope-metadata:Metadata only: package lists and versions` },
    { value: 'negative', label: $localize`:@@repo.cache.invalidate.scope-negative:Misses only: what the upstream did not have` },
  ];
  protected readonly prefix = signal('');
  protected readonly scope = signal<string>('all');
  protected readonly advanced = signal(false);
  protected readonly busy = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  /** A refusal of the prefix stands at its field (by its pointer, until the prefix changes), so no notice beside it. */
  protected readonly notice = computed(() => noticeBeside(this.failure(), INVALIDATE_FIELDS));
  /** The prefix and the scope take a fill, under Advanced, which the fill opens (R-AGENT-011). */
  protected readonly marks = agentFill(
    'invalidateRepositoryCache',
    {
      path: text(this.prefix, { open: () => this.advanced.set(true) }),
      scope: unless(
        () => (this.data.virtual ? 'A virtual repository merges its metadata again whole: it has no scope to choose.' : null),
        oneOf(this.scope, ['all', 'metadata', 'negative'], { open: () => this.advanced.set(true) }),
      ),
    },
    { values: () => (this.data.virtual ? { path: this.prefix().trim() } : { path: this.prefix().trim(), scope: this.scope() }) },
  );

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    if (this.busy()) return;
    this.busy.set(true);
    this.failure.set(null);
    try {
      const path = this.prefix().trim();
      const body: CacheInvalidation = this.data.virtual ? { path } : { path, scope: this.scope() as CacheScope };
      this.ref.close(await this.repositories.invalidateCache(this.data.ref, body));
    } catch (e) {
      const error = asApiError(e);
      this.failure.set(error);
      if (error.fieldErrors.has('/path')) this.advanced.set(true);
    } finally {
      this.busy.set(false);
    }
  }
}

/**
 * **Invalidate cache** of a remote or virtual repository (R-UI-011, R-OPS-021, Q-UI-2098): a closed section of its settings, a detail
 * and never a step of a flow, for whoever may manage the repository; the parent places it only while the repository serves. The button
 * opens [CacheInvalidateDialog]; once it closed with a count, a status line says what happened. Nothing on the page shows the cache, so
 * nothing needs reading again.
 *
 * On the settings page of a remote whose format can pass artifacts through (`passThrough` of its format, repositories-and-proxy.md
 * R-REPO-044, Q-UI-2114), the section holds `remote.cache.storeArtifacts` above it: one check box, **Keep a copy of every downloaded
 * artifact**, checked by default and saved on its own with the page's `ETag` (`save`). What stops working without a copy is its help,
 * with the format's own cost where it has one (`costOf`, Q-UI-2177) while nothing holds the box; a gate that needs the copy (`fixedBy`:
 * the repository's malware or signature gate, the installation's malware switch, the image gate of an OCI remote, a mirror) holds it
 * checked and read-only, which is its tooltip. A link under the box opens the manual's page of a remote without a copy in a new tab. `storeArtifacts` null shows no box: the format stores every artifact, or the view is not
 * the settings page. What the cache holds is said in the format's words (`introOf`, Q-UI-2098).
 */
@Component({
  selector: 'quader-remote-cache-invalidation',
  imports: [Busy, Checkbox, Disclosure, ErrorNotice],
  template: `
    <quader-disclosure i18n-heading="@@repo.cache.invalidate.heading" heading="Cache" [hint]="hint()" [note]="dirty() ? unsavedNote : ''">
      @if (storeArtifacts() !== null) {
        <form data-agent-form="updateRepository" class="storage" (submit)="submit($event)" novalidate data-testid="cache-store">
          @if (failure(); as e) {
            <quader-error-notice [error]="e" />
          }
          <quader-checkbox
            [checked]="keep()"
            [disabled]="readOnly()"
            [unavailable]="whyFixed()"
            [help]="keepHelp()"
            [about]="keepName"
            (checkedChange)="keep.set($event)"
          >
            <ng-container i18n="@@repo.cache.store.keep">Keep a copy of every downloaded artifact</ng-container>
          </quader-checkbox>
          <!-- The manual's page of a remote without a copy: what it serves, what holds the box, each format's cost (Q-UI-2177). -->
          <p class="hint manual-link">
            <a class="external-link" [href]="manual" target="_blank" rel="noopener" data-testid="cache-store-manual"
              ><ng-container i18n="@@repo.cache.store.manual">What a repository without a copy serves</ng-container
              ><span class="material-icons" aria-hidden="true">open_in_new</span
              ><span class="visually-hidden" i18n="@@pkg.meta.new-tab">(opens in a new tab)</span></a
            >
          </p>
          @if (canChange() && !whyFixed()) {
            <div class="actions">
              <button class="btn btn-confirm" type="submit" [disabled]="!dirty() || saving()" [quaderBusy]="saving()">
                <ng-container i18n="@@repo.settings.save">Save changes</ng-container>
                <span class="visually-hidden" i18n="@@repo.cache.store.save-for"> (cache)</span>
              </button>
              @if (dirty()) {
                <button class="btn btn-tertiary" type="button" (click)="keep.set(storeArtifacts()!)" i18n="@@repo.edit.reset">Discard changes</button>
              }
            </div>
          }
        </form>
      }
      <p class="hint">{{ intro() }}</p>
      <button class="btn btn-default" type="button" (click)="open()" data-testid="cache-invalidate" i18n="@@repo.cache.invalidate.action">
        Invalidate cache
      </button>
    </quader-disclosure>
  `,
  styles: `
    .hint {
      margin-block: 0 var(--quader-space-3);
    }
    .storage {
      margin-block-end: var(--quader-space-5);
    }
    .manual-link {
      margin-block: var(--quader-space-1) 0;
    }
    quader-error-notice {
      display: block;
      margin-block-end: var(--quader-space-3);
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-4);
    }
  `,
})
export class RemoteCacheInvalidation {
  private readonly dialog = inject(QuaderDialog);
  private readonly notifier = inject(Notifier);
  private readonly locale = inject(LOCALE_ID);

  readonly project = input.required<string>();
  readonly repository = input.required<string>();
  /** A virtual repository, whose cache is the metadata merged from its members. */
  readonly virtual = input(false, { transform: booleanAttribute });
  /** `remote.cache.storeArtifacts` as stored, on the settings page of a remote whose format can pass through; null shows no box. */
  readonly storeArtifacts = input<boolean | null>(null);
  /** The caller may write the repository's settings, and the repository is not being deleted. */
  readonly canChange = input(false);
  /** The repository's format: what its cache holds and what passing its artifacts through costs are said in its words. */
  readonly format = input('');
  /** Why a stored copy is needed, so the box cannot be cleared: a gate of the repository or the mirror mode; empty when nothing holds it. */
  readonly fixedBy = input('');
  readonly saving = input(false);
  readonly failure = input<ApiError | null>(null);
  readonly save = output<boolean>();

  protected readonly keep = signal(true);
  /** Checked, and a gate that needs the copy holds it so: a box already cleared can always be checked again. */
  protected readonly whyFixed = computed(() => (this.storeArtifacts() === true ? this.fixedBy() : ''));
  protected readonly readOnly = computed(() => !this.canChange() || this.whyFixed() !== '' || this.saving());
  protected readonly dirty = computed(() => this.storeArtifacts() !== null && this.keep() !== this.storeArtifacts());
  protected readonly unsavedNote = $localize`:@@repo.settings.unsaved:Unsaved changes`;
  protected readonly keepName = $localize`:@@repo.cache.store.keep:Keep a copy of every downloaded artifact`;
  /** The manual's page of a remote that keeps no copy, beside the box (Q-UI-2177). */
  protected readonly manual = docHref('administer/remote-without-a-copy');
  /** What a cleared box costs, behind its help sign: every format's cost, and the format's own while nothing holds the box (Q-UI-2177). */
  protected readonly keepHelp = computed(() => {
    const every = $localize`:@@repo.cache.store.help:Without a copy, every download is fetched from the upstream again and streamed to the client: the upstream must answer each one, and the artifact is never scanned, counted or downloaded ahead.`;
    const own = this.whyFixed() === '' ? costOf(this.format()) : '';
    return own ? `${every} ${own}` : every;
  });

  constructor() {
    // Invalidate cache opens its dialog for the assistant as by the button (R-AGENT-011).
    inject(AgentForms).registerOpener('invalidateRepositoryCache', () => void this.open(), inject(DestroyRef));
    // The box follows what is stored, after the load and after a save.
    effect(() => {
      const stored = this.storeArtifacts();
      untracked(() => this.keep.set(stored ?? true));
    });
  }

  protected submit(event: Event): void {
    event.preventDefault();
    if (this.dirty() && !this.saving()) this.save.emit(this.keep());
  }

  protected readonly hint = computed(() =>
    this.virtual()
      ? $localize`:@@repo.cache.invalidate.virtual-hint:Merge the metadata from the members again.`
      : this.storeArtifacts() === false
        ? $localize`:@@repo.cache.store.hint-off:Downloaded artifacts are not kept. Ask the upstream again for what the repository cached.`
        : this.storeArtifacts() === true
          ? $localize`:@@repo.cache.store.hint-on:Downloaded artifacts are kept. Ask the upstream again for what the repository cached.`
          : $localize`:@@repo.cache.invalidate.hint:Ask the upstream again for what the repository cached.`,
  );
  protected readonly intro = computed(() =>
    this.virtual()
      ? $localize`:@@repo.cache.invalidate.virtual-intro:Quader keeps the metadata it merged from the members. Invalidate it when a client should see a member's change at once.`
      : introOf(this.format()),
  );

  protected async open(): Promise<void> {
    const ref = this.dialog.open<CacheInvalidateDialog, CacheInvalidateData, number>(CacheInvalidateDialog, {
      data: { ref: repoRef(this.project(), this.repository()), virtual: this.virtual() },
      width: '40rem',
    });
    const covered = await firstValueFrom(ref.closed);
    if (covered === undefined) return;
    this.notifier.status(this.done(covered));
  }

  /** What the status line says: the merged metadata, or the count of cached metadata entries the invalidation covers. */
  private done(covered: number): string {
    if (this.virtual()) return $localize`:@@repo.cache.invalidate.virtual-done:The merged metadata is invalidated.`;
    if (covered === 1) return $localize`:@@repo.cache.invalidate.done-one:The cache is invalidated: 1\u00a0cached metadata entry asks the upstream again.`;
    if (covered > 1) {
      return $localize`:@@repo.cache.invalidate.done:The cache is invalidated:\u00a0${formatCount(covered, this.locale)}:count:\u00a0cached metadata entries ask the upstream again.`;
    }
    return $localize`:@@repo.cache.invalidate.done-none:The cache is invalidated.`;
  }
}

/**
 * What passing a format's artifacts through costs beyond every format's (Q-UI-2177): what its clients then meet, read from what the format
 * answers only from a stored copy (repositories-and-proxy.md Q-REPO-595). Empty for a format whose clients meet nothing else.
 */
export function costOf(format: string): string {
  switch (format) {
    case 'huggingface':
      return $localize`:@@repo.cache.store.cost-huggingface:Files are then downloaded over HTTP, not through Xet, and huggingface_hub cannot download a file above 50\u00a0GB that way.`;
    case 'nuget':
      return $localize`:@@repo.cache.store.cost-nuget:A package's embedded icon, license and README then answer 404.`;
    case 'generic':
      return $localize`:@@repo.cache.store.cost-generic:Where the upstream has no checksum file, Quader then answers none of its own: the request is not found (404).`;
    case 'oci':
      return $localize`:@@repo.cache.store.cost-oci:An image's signatures are then not fetched from the upstream.`;
    case 'vsx':
      return $localize`:@@repo.cache.store.cost-vsx:An editor in a browser then cannot load an extension's files from this repository (404).`;
    default:
      return '';
  }
}

/**
 * What a remote's cache holds, in its format's words (Q-UI-2098): the documents it keeps for the cache period and what it did not find.
 * A generic remote's stored files follow the upstream by a period of their own (formats/generic.md R-GENERIC-021): a file stored within it
 * is not asked about, and a replica notices the invalidation of a file it compared within five minutes (`maxFreshNote` of revisit.go), later
 * where the last question had no answer.
 */
export function introOf(format: string): string {
  switch (format) {
    case 'oci':
      return $localize`:@@repo.cache.invalidate.intro-oci:Quader keeps what the upstream answered (tag lists, the manifest each tag names, and the images and tags it did not have) for the repository's cache period. Invalidate the cache when the upstream changed and clients should see it now.`;
    case 'ollama':
      return $localize`:@@repo.cache.invalidate.intro-ollama:Quader keeps what the upstream answered (the manifest each tag of a model names, and the models and tags it did not have) for the repository's cache period. Invalidate the cache when the upstream changed and clients should see it now.`;
    case 'huggingface':
      return $localize`:@@repo.cache.invalidate.intro-huggingface:Quader keeps what the upstream answered (a model's information, the commit each branch and tag names, and the models and files it did not have) for the repository's cache period. Invalidate the cache when the upstream changed and clients should see it now.`;
    case 'generic':
      return $localize`:@@repo.cache.invalidate.intro-generic:Quader keeps what the upstream answered (where it redirects a file within its own address, and the files it did not have) for the repository's cache period. Invalidate the cache when clients should see a change of these now. Stored files stay. While “Follow files the upstream changes” is on, a stored file is compared with the upstream's when it is read after the metadata period. Invalidating does not shorten that period for a newly stored file; one that was already compared is compared again when it is read, usually within five minutes.`;
    default:
      return $localize`:@@repo.cache.invalidate.intro:Quader keeps what the upstream answered (package lists, versions, and the packages it did not have) for the repository's cache period. Invalidate the cache when the upstream changed and clients should see it now.`;
  }
}
