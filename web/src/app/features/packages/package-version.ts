import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Component, DestroyRef, computed, inject, input, resource, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { AgentForms } from '../../shared/agent-fill';
import { firstValueFrom } from 'rxjs';
import { PackageDeprecation, PackageSummary, PackageVersion, PackageYank, PackagesApi } from '../../api/packages-api';
import { ApiError } from '../../api/problem';
import { Breadcrumbs } from '../../core/breadcrumbs';
import { FormatCatalog } from '../../core/format-names';
import { repositoryCommands } from '../../core/project-links';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { asApiError, valueOf } from '../../shared/paged-resource';
import { QuaderDialog } from '../../shared/ui/dialog';
import { PackageVersionView } from '../../views/packages/package-version-view';
import { rubygemsYankedPlatforms } from '../../views/packages/rubygems-facts';
import { deprecationActs, yankActs } from './act-words';
import { DeprecationDialog, DeprecationDialogData } from './deprecation-dialog';
import { modelDownloads } from './model-downloads';
import { providePackageActs } from './package-acts';
import { PackageMemory } from './package-memory';
import { YankDialog, YankDialogData } from './yank-dialog';
import { CopyDialog, CopyDialogData, CopyDialogResult } from '../repositories/content/copy-dialog';
import { Notifier } from '../../core/notifier';

/**
 * The page of one version (R-UI-111) as the main installation shows it: the view of the version (views/packages/package-version-view.ts,
 * R-UI-223) with the main installation's acts. The page records the package in "recently opened" and names it in the breadcrumb, offers
 * **Copy to…** (R-STOR-119, R-UI-013), the deprecation and the yank in the view's head (R-API-085, Q-UI-1301, Q-UI-2016) and their
 * refusal above the tabs, and provides the
 * acts the view's places draw
 * (package-acts.ts): the signature gate's release, a role's Upload collection, an Ansible collection's Import log.
 */
@Component({
  selector: 'quader-package-version',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, ErrorNotice, PackageVersionView, RouterLink],
  // The acts of the view, and the read of a model's background downloads (formats/huggingface.md R-HF-014).
  providers: [...providePackageActs(), modelDownloads()],
  template: `
    <quader-package-version-view
      [project]="project()"
      [format]="format()"
      [name]="name()"
      [version]="version()"
      [tab]="tab()"
      [doc]="doc()"
      [q]="q()"
      [severity]="severity()"
      [signedIn]="signedIn()"
      (packageOpened)="opened($event)"
      (versionShown)="shown($event)"
    >
      <!-- The version's acts for those who may change it (R-API-085, Q-UI-1301, Q-UI-2016): a menu at the end of the head, as a
           repository's; the deprecation where the format carries one, the yank where the format's versions are yanked. -->
      <ng-container versionActs>
        @if ((mayAct() || mayCopy()) && detail()) {
          <button class="btn btn-default btn-icon" type="button" data-testid="version-acts" [attr.aria-label]="actsLabel" [cdkMenuTriggerFor]="actsMenu">
            <span class="material-icons" aria-hidden="true">more_vert</span>
          </button>
          <ng-template #actsMenu>
            <div class="menu" cdkMenu>
              <!-- Copy to… (R-STOR-119, R-UI-013): the promotion of the version into another repository, first; the version's own
                   acts below it. -->
              @if (mayCopy()) {
                <button class="menu-item" cdkMenuItem type="button" data-testid="version-copy" (cdkMenuItemTriggered)="openCopy()" i18n="@@pkg.acts.copy-to">
                  Copy to…
                </button>
                @if (mayAct()) {
                  <div class="menu-divider" role="separator"></div>
                }
              }
              @if (mayDeprecate()) {
                <!-- The act in the format's words (act-words.ts): set, or changed and taken back. -->
                @if (deprecated()) {
                  <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="openDeprecation()">{{ deprecationWords().change }}</button>
                  <button class="menu-item" cdkMenuItem type="button" [disabled]="actBusy()" (cdkMenuItemTriggered)="undoDeprecation()">{{ deprecationWords().undo }}</button>
                } @else {
                  <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="openDeprecation()">{{ deprecationWords().set }}</button>
                }
              }
              @if (mayYank()) {
                @if (mayDeprecate()) {
                  <div class="menu-divider" role="separator"></div>
                }
                @if (yanked()) {
                  <button class="menu-item" cdkMenuItem type="button" data-testid="version-change-yank" (cdkMenuItemTriggered)="openYank()">{{ yankWords().change }}</button>
                  <button class="menu-item" cdkMenuItem type="button" [disabled]="actBusy()" (cdkMenuItemTriggered)="undoYank()">{{ yankWords().undo }}</button>
                } @else {
                  <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="openYank()">{{ yankWords().set }}</button>
                  <!-- A gem's platform yanked alone (R-GEMS-012): the version is not yanked, and the act lists every platform again. -->
                  @if (platformYanked()) {
                    <button class="menu-item" cdkMenuItem type="button" [disabled]="actBusy()" (cdkMenuItemTriggered)="undoYank()">{{ yankWords().undo }}</button>
                  }
                }
              }
            </div>
          </ng-template>
        }
      </ng-container>
      <ng-container versionNotices>
        @if (actFailure(); as f) {
          <quader-error-notice [error]="f" />
        }
        <!-- A version a virtual repository shows, whose acts stand in another: the sentence says in which one (Q-UI-2425). -->
        @if (changedIn(); as r) {
          <p class="hint" data-testid="changed-in">
            @if (r.class === 'local') {
              <ng-container i18n="@@pkg.acts.changed-in-local">This version can be retracted, and its package discontinued, only in <a [routerLink]="r.link" translate="no">{{ r.key }}</a>.</ng-container>
            } @else {
              <ng-container i18n="@@pkg.acts.changed-in-remote">A retraction and a discontinuation come from the upstream of <a [routerLink]="r.link" translate="no">{{ r.key }}</a>.</ng-container>
            }
          </p>
        }
      </ng-container>
    </quader-package-version-view>
  `,
})
export class PackageVersionPage {
  private readonly api = inject(PackagesApi);
  private readonly memory = inject(PackageMemory);
  private readonly breadcrumbs = inject(Breadcrumbs);
  private readonly session = inject(SessionStore);
  private readonly dialog = inject(QuaderDialog);
  private readonly catalog = inject(FormatCatalog);
  private readonly notifier = inject(Notifier);

  /** Route parameters: the project, then the matcher's format, name and version. */
  readonly project = input.required<string>();
  readonly format = input.required<string>();
  readonly name = input.required<string>();
  /** The version of the address; absent on a package's own address, which shows its newest version (R-UI-218, Q-UI-1242). */
  readonly version = input<string | undefined>();
  /** Query parameters: the open tab, the open page of the Documentation tab and its search text (R-UI-060), the severity filter. */
  readonly tab = input<string | undefined>();
  readonly doc = input<string | undefined>();
  readonly q = input<string | undefined>();
  readonly severity = input<string | undefined>();

  private readonly view = viewChild.required(PackageVersionView);
  /**
   * The reader has a session: a visitor without one reads the tab Vulnerabilities from the report's own findings, each linking to its
   * advisory, and is offered no link into a screen that needs a session (R-UI-224).
   */
  protected readonly signedIn = computed(() => this.session.authenticated());

  /** Opening the page records the package in "recently opened" (R-UI-007) and names it in the trail. */
  protected opened(s: PackageSummary): void {
    this.memory.addRecent({ format: s.format, name: s.name, ...(s.key && s.key !== s.name ? { key: s.key } : {}) });
    // The trail names the package by its name where the address holds its key (a role, Q-UI-1317).
    this.breadcrumbs.name(this.name(), s.name);
  }

  /**
   * The view shows a version: the page keeps it for the acts, and the trail names it as the heading does, a model's commit by its
   * branches and tags, an image's commit tag as "Commit tag" also where the version cannot be read, never by the hash of the address
   * (R-UI-283, formats/huggingface.md R-HF-014, formats/oci.md Q-OCI-356).
   */
  protected shown(d: PackageVersion | null): void {
    this.detail.set(d);
    const version = this.version();
    const named = this.view().versionName();
    if (version && named && named !== version) this.breadcrumbs.name(version, named);
  }

  // ---- Deprecating and yanking the version, or deprecating an Ansible collection or a Composer package as a whole (R-API-085, Q-UI-1301, Q-UI-2016) ----

  /** The version the view shows; null until it has answered. */
  protected readonly detail = signal<PackageVersion | null>(null);
  /** The version's deprecation, its own or its package's (R-API-085). */
  protected readonly deprecated = computed<PackageDeprecation | null>(() => this.detail()?.deprecation ?? null);
  /** The version's yank (R-API-085, Q-UI-2016). */
  protected readonly yanked = computed<PackageYank | null>(() => this.detail()?.yanked ?? null);
  /** A platform of the version is yanked while the version is not (a gem's, Q-GEMS-12791). */
  protected readonly platformYanked = computed(() => rubygemsYankedPlatforms(this.detail()?.metadata ?? {}).length > 0);
  /** The format's protocol carries a deprecation Quader sets (npm, NuGet, Ansible Galaxy, Helm, Composer's abandoned, pub's discontinued). */
  protected readonly deprecates = computed(() => ['npm', 'nuget', 'ansible', 'helm', 'composer', 'pub'].includes(this.detail()?.format ?? ''));
  private readonly formats = resource({ loader: () => this.catalog.formats() });
  /** The format's versions are yanked (`yanks` of the format list, the format's `Yanker`); until the formats answer, no act. */
  protected readonly yanks = computed(() => (valueOf(this.formats) ?? []).some((f) => f.name === this.detail()?.format && f.yanks));
  /** The local repositories that hold the version, for a format with one of the acts. */
  private readonly actHolders = computed(
    () => {
      const d = this.detail();
      if (!d || !(this.deprecates() || this.yanks())) return undefined;
      const held = d.repositories.filter((r) => r.class === 'local');
      const copies = held.filter((r) => r.upstreamCopy).map((r) => r.key);
      return held.length > 0 ? { name: d.name, keys: held.map((r) => r.key), copies } : undefined;
    },
    {
      equal: (a, b) =>
        a?.name === b?.name &&
        (a?.keys ?? []).join('\n') === (b?.keys ?? []).join('\n') &&
        (a?.copies ?? []).join('\n') === (b?.copies ?? []).join('\n'),
    },
  );
  /**
   * Those of them in which the reader may change the package (`deploy`), and of these the ones in which they may change the version's own
   * marks: where it is a copy of an upstream's version, these take `manage` too (Q-REPO-233980). The acts stand only for them, the server
   * decides again.
   */
  private readonly actRepositories = resource({
    params: () => this.actHolders(),
    loader: async ({ params: { name, keys, copies } }) => {
      const allowed = await this.session.check([
        ...keys.map((repository) => ({ repository, action: 'deploy' as const, package: name })),
        ...copies.map((repository) => ({ repository, action: 'manage' as const, package: name })),
      ]);
      const ofPackage = keys.filter((_, i) => allowed[i]);
      const unmanaged = copies.filter((_, i) => !allowed[keys.length + i]);
      return { ofPackage, ofVersion: ofPackage.filter((k) => !unmanaged.includes(k)) };
    },
  });
  /** The repositories the version is yanked in, and those the deprecation is set in: the version's, or the package's as a whole. */
  private readonly yankRepositories = computed(() => (this.yanks() && valueOf(this.actRepositories)?.ofVersion) || []);
  private readonly deprecationRepositories = computed(() => {
    const may = valueOf(this.actRepositories);
    return (this.deprecates() && (this.deprecatesPackage() ? may?.ofPackage : may?.ofVersion)) || [];
  });
  protected readonly mayYank = computed(() => this.yankRepositories().length > 0);
  protected readonly mayDeprecate = computed(() => this.deprecationRepositories().length > 0);
  protected readonly mayAct = computed(() => this.mayYank() || this.mayDeprecate());

  /** Whether the reader may publish the package through a virtual repository that shows this pub version (R-PUB-019). */
  private readonly publishesThrough = resource({
    params: () => {
      const d = this.detail();
      const keys = d?.format === 'pub' ? d.repositories.filter((r) => r.class === 'virtual').map((r) => r.key) : [];
      return d && keys.length > 0 ? { name: d.name, keys } : undefined;
    },
    loader: async ({ params }) =>
      (await this.session.check(params.keys.map((repository) => ({ repository, action: 'deploy', package: params.name })))).includes(true),
  });

  /**
   * The repository a pub version a virtual repository shows is retracted in (formats/pub.md Q-PUB-53, Q-UI-2425): the acts change a local
   * repository and no virtual one, so one who publishes through the virtual repository and has none of them here is told where the version
   * is changed, with a link to the repository, which they read: a version's details name no other. A reader who publishes nowhere is told
   * nothing. Null while the acts are offered or a right is not yet decided.
   */
  protected readonly changedIn = computed(() => {
    const held = this.detail()?.repositories ?? [];
    if (!valueOf(this.publishesThrough) || this.mayAct() || (this.actHolders() && !this.actRepositories.hasValue())) return null;
    const holder = held.find((r) => r.class === 'local') ?? held.find((r) => r.class === 'remote');
    return holder ? { key: holder.key, class: holder.class, link: repositoryCommands(holder.key) } : null;
  });

  // ---- Copying the version into another repository (R-STOR-119, R-UI-013) ----

  /**
   * The repositories the version is copied from: those that hold it, a local one before a remote's cache; a virtual repository holds
   * no items and is no source (Q-STOR-755).
   */
  protected readonly copySources = computed(
    () => {
      const d = this.detail();
      if (!d) return [];
      const holders = d.repositories.filter((r) => r.class !== 'virtual');
      return [...holders.filter((r) => r.class === 'local'), ...holders.filter((r) => r.class === 'remote')].map((r) => r.key);
    },
    { equal: (a, b) => a.join('\n') === b.join('\n') },
  );
  /**
   * **Copy to…** for a signed-in reader of a version some repository holds, where the format copies its versions (`copies` of the format
   * list); whether a target exists the dialog finds out, by the reader's `deploy` (R-UI-005).
   */
  protected readonly mayCopy = computed(
    () =>
      this.signedIn() &&
      this.copySources().length > 0 &&
      (valueOf(this.formats) ?? []).some((f) => f.name === this.detail()?.format && f.copies),
  );

  protected async openCopy(): Promise<void> {
    const d = this.detail();
    if (!d) return;
    // The version as the page's heading names it, in the dialog and its notice: a commit by its name, never by its hash (R-UI-283).
    const versionName = this.view().versionName() ?? d.version;
    const data: CopyDialogData = {
      source: { kind: 'version', repositories: this.copySources(), format: d.format, name: d.name, version: d.version, versionName },
    };
    const ref = this.dialog.open<CopyDialog, CopyDialogData, CopyDialogResult>(CopyDialog, { data, width: '40rem' });
    const done = await firstValueFrom(ref.closed);
    if (!done?.changed) return;
    if (done.pending) this.notifier.status($localize`:@@pkg.copy.pending:The copy goes on in the background.`);
    else if (!done.reported) this.notifier.status($localize`:@@pkg.copy.done:${d.name}:name: ${versionName}:version: copied to ${done.target}:target:.`);
    this.view().changed();
  }
  /** Ansible Galaxy deprecates the collection, Composer abandons and pub discontinues the package, not the version. */
  protected readonly deprecatesPackage = computed(() => ['ansible', 'composer', 'pub'].includes(this.format()));
  protected readonly deprecationWords = computed(() => deprecationActs(this.format()));
  protected readonly yankWords = computed(() => yankActs(this.format()));
  protected readonly actsLabel = $localize`:@@pkg.acts.label:More actions`;
  protected readonly actBusy = signal(false);
  protected readonly actFailure = signal<ApiError | null>(null);

  constructor() {
    // The dialogs of the version's menu, opened for the assistant as by the menu (R-AGENT-011).
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    const unable =
      'Only a caller who may deploy in a local repository that holds the version changes it, and only where its format carries it. ' +
      'Where the version is a copy of an upstream version, its yank and its deprecation take the right to manage the repository.';
    forms.registerOpener('setPackageDeprecation', () => (this.mayDeprecate() ? void this.openDeprecation() : unable), destroyed);
    forms.registerOpener('setPackageYank', () => (this.mayYank() ? void this.openYank() : unable), destroyed);
  }

  protected async openDeprecation(): Promise<void> {
    const d = this.detail();
    if (!d) return;
    const data: DeprecationDialogData = {
      format: d.format, name: d.name, version: d.version, repositories: this.deprecationRepositories(), current: this.deprecated(),
    };
    const ref = this.dialog.open<DeprecationDialog, DeprecationDialogData, PackageDeprecation>(DeprecationDialog, { data, width: '40rem' });
    if (await firstValueFrom(ref.closed)) this.view().changed();
  }

  /** **Undo deprecation**: the same act, without a dialog; its refusal is shown above the tabs, whole (R-UI-216). */
  protected undoDeprecation(): Promise<void> {
    return this.act(this.deprecationRepositories(), (repository, d) => this.api.clearDeprecation(repository, d.name, this.deprecatesPackage() ? undefined : d.version));
  }

  /** **Yank version** and **Change reason**: the small dialog of the reason (Q-UI-2016). */
  protected async openYank(): Promise<void> {
    const d = this.detail();
    if (!d) return;
    const data: YankDialogData = {
      format: d.format, name: d.name, version: d.version, repositories: this.yankRepositories(), current: this.yanked(),
    };
    const ref = this.dialog.open<YankDialog, YankDialogData, PackageYank>(YankDialog, { data, width: '40rem' });
    if (await firstValueFrom(ref.closed)) this.view().changed();
  }

  /** **Undo yank**: without a dialog, as Undo deprecation. */
  protected undoYank(): Promise<void> {
    return this.act(this.yankRepositories(), (repository, d) => this.api.clearYank(repository, d.name, d.version));
  }

  /** Runs an act without a dialog in the first repository the reader may do it in; the view shows its result at once (R-UI-213). */
  private async act(repositories: readonly string[], run: (repository: string, d: PackageVersion) => Promise<void>): Promise<void> {
    const d = this.detail();
    const repository = repositories[0];
    if (!d || !repository || this.actBusy()) return;
    this.actBusy.set(true);
    this.actFailure.set(null);
    try {
      await run(repository, d);
      this.view().changed();
    } catch (e) {
      this.actFailure.set(asApiError(e));
    } finally {
      this.actBusy.set(false);
    }
  }
}
