import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Component, DestroyRef, computed, inject, input, output, signal, viewChild } from '@angular/core';
import { AgentForms } from '../../../shared/agent-fill';
import { firstValueFrom } from 'rxjs';
import { Notifier } from '../../../core/notifier';
import { isSystemRepositoryName } from '../../../core/upstream-project';
import { QuaderDialog } from '../../../shared/ui/dialog';
import { ContentShape, contentShapeOf } from '../../../views/repositories/content-shape';
import { FilePermissions, NO_FILE_PERMISSIONS, nameOf } from './file-paths';
import { ClientCommandMenu } from '../../../views/packages/client-command-menu';
import { FolderView } from '../../../views/files/folder-view';
import { Disclosure } from '../../../shared/ui/disclosure';
import { ItemPropertiesBlock } from '../../properties/item-properties';
import { FolderDialog, FolderDialogData } from './folder-dialog';
import { UploadDialog, UploadDialogData } from './upload-dialog';

/**
 * A folder of a repository's files at the main installation (R-UI-010, R-UI-052): the shared view of its entries
 * (views/files/folder-view.ts, R-UI-223) with the operations the caller may use here at the end of its toolbar (R-UI-011, Q-UI-512):
 * **Upload files** and **New folder** for a holder of `deploy` in a local repository that takes raw uploads, **Upload files** of a
 * generic repository with the chevron of the upload's commands for the folder (Q-UI-1334), and in the folder's menu **Copy to…**, **Move
 * to…** (R-UI-013) and **Delete folder**, which the page runs.
 * Under the entries, a folder below the root has the closed section **Details** with its properties (Q-UI-1840).
 */
@Component({
  selector: 'quader-repository-files',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, ClientCommandMenu, Disclosure, FolderView, ItemPropertiesBlock],
  template: `
    <quader-folder-view
      [repository]="repository()"
      [filesAddress]="filesAddress()"
      [path]="path()"
      [uploads]="permissions().deploy"
      [fill]="fill()"
      [revision]="revision()"
      [shape]="shape()"
      [generic]="generic()"
      [format]="format()"
      [disabled]="disabled()"
      [unlisted]="unlisted()"
      [searchFiles]="true"
    >
      @if (permissions().deploy || folderMenu()) {
        <div folderActs class="files-actions">
          @if (permissions().deploy && generic()) {
            <!-- The dialog is the main act; the chevron opens the upload's command for this folder in each client (R-GENERIC-017,
                 Q-UI-1334). -->
            <quader-client-command-menu
              size="page"
              format="generic"
              [name]="folderName()"
              version=""
              [repository]="repository()"
              [path]="path() + '/'"
              section="publish"
              [verb]="uploadVerb"
              [split]="true"
            >
              <button mainAct class="btn btn-default" type="button" (click)="upload()">
                <span class="material-icons" aria-hidden="true">upload</span>
                <ng-container i18n="@@files.upload">Upload files</ng-container>
              </button>
            </quader-client-command-menu>
          } @else if (permissions().deploy) {
            <button class="btn btn-default" type="button" (click)="upload()">
              <span class="material-icons" aria-hidden="true">upload</span>
              <ng-container i18n="@@files.upload">Upload files</ng-container>
            </button>
          }
          @if (permissions().deploy) {
            <button class="btn btn-default" type="button" (click)="newFolder()">
              <span class="material-icons" aria-hidden="true">create_new_folder</span>
              <ng-container i18n="@@files.new-folder">New folder</ng-container>
            </button>
          }
          @if (folderMenu()) {
            <!-- Rare, and Delete destructive: behind the folder's menu, not beside the upload (Q-UI-512); Copy to… and Move to… open the
                 copy and move dialog (R-UI-013), Delete folder stands last, after a divider. -->
            <button
              class="btn btn-default btn-icon"
              type="button"
              data-testid="folder-acts"
              [attr.aria-label]="folderActionsLabel"
              [cdkMenuTriggerFor]="folderMenu"
            >
              <span class="material-icons" aria-hidden="true">more_vert</span>
            </button>
            <ng-template #folderMenu>
              <div class="menu" cdkMenu>
                @if (copyable()) {
                  <button class="menu-item" cdkMenuItem type="button" data-testid="folder-copy" (cdkMenuItemTriggered)="copyTo.emit()" i18n="@@files.copy-to"
                    >Copy to…</button>
                }
                @if (movable()) {
                  <button class="menu-item" cdkMenuItem type="button" data-testid="folder-move" (cdkMenuItemTriggered)="moveTo.emit()" i18n="@@files.move-to"
                    >Move to…</button>
                }
                @if (permissions().delete) {
                  @if (copyable() || movable()) {
                    <div class="menu-divider" role="separator"></div>
                  }
                  <button class="menu-item" cdkMenuItem type="button" (cdkMenuItemTriggered)="remove.emit()" i18n="@@files.delete-folder"
                    >Delete folder</button>
                }
              </div>
            </ng-template>
          }
        </div>
      }
    </quader-folder-view>
    <!-- The folder's properties in its closed section Details (R-STOR-020, Q-UI-1840): a detail on demand, read once it is open. The
         root has no item and no properties; a virtual repository holds only what it generates, a system repository only what Quader
         writes. -->
    @if (path() !== '' && !virtual() && !system()) {
      <quader-disclosure
        class="details folder-details"
        remember="folder.details"
        i18n-heading="@@files.details"
        heading="Details"
        [hint]="detailsHint"
        (expandedChange)="detailsOpen.set($event)"
      >
        <div class="fact-groups">
          <quader-item-properties [repository]="repository()" [path]="path()" [title]="title()" [folder]="true" [shown]="detailsOpen()" />
        </div>
      </quader-disclosure>
    }
  `,
  styleUrl: '../../../views/repositories/repository-lists.scss',
  // The folder's Details at the end of the page, as a file's (file-view.scss).
  styles: `
    .folder-details {
      display: block;
      margin-block-start: var(--quader-space-6);
    }
  `,
})
export class RepositoryFiles {
  private readonly dialog = inject(QuaderDialog);
  private readonly notifier = inject(Notifier);
  private readonly view = viewChild.required(FolderView);

  /** The qualified name of the repository. */
  readonly repository = input.required<string>();
  /**
   * The repository's address for downloads by path (its raw files address, R-REPO-002), as the page has
   * it from the server's addresses or the format catalog; empty while it is not known.
   */
  readonly filesAddress = input<string>('');
  /** The folder shown; '' is the root. */
  readonly path = input<string>('');
  /** What the caller may do here, as the page decided it (Q-UI-512). */
  readonly permissions = input<FilePermissions>(NO_FILE_PERMISSIONS);
  /**
   * What the empty root says fills the repository for a caller the toolbar offers no upload (R-UI-144, Q-UI-555): `publisher`,
   * `other` or `none` (a disabled repository).
   */
  readonly fill = input<'publisher' | 'other' | 'none'>('other');
  /** Changes when the folder changed by something the list did not do itself (a delete job that ended): the list reloads. */
  readonly revision = input(0);
  /** Delete this folder: the page asks and deletes (R-UI-011). */
  readonly remove = output<void>();
  /** The folder's menu offers **Copy to…** and **Move to…**, as the page decided (R-UI-013); never at the root. */
  readonly copyable = input(false);
  readonly movable = input(false);
  /** Copy or move this folder: the page opens the dialog (R-UI-013). */
  readonly copyTo = output<void>();
  readonly moveTo = output<void>();
  /** The words of the repository's files: a generic repository's, or a package format's raw files, by its class. */
  readonly shape = input<ContentShape>(contentShapeOf('generic'));
  /** The repository is disabled: it answers every download by path 404, so no file's row offers its address (Q-UI-965). */
  readonly disabled = input(false);
  /** The repository's format: it says which folders are named by a hash (shared/folder-names.ts). */
  readonly format = input('generic');
  /** What a question names the folder by where its own name is a hash (R-UI-283); else its own name. */
  readonly title = input<string>();
  /** A generic repository: a file's row and the folder's upload offer the clients' commands (R-GENERIC-017). */
  readonly generic = input(false);
  /** The repository is unlisted: a refused listing says what it is (R-GENERIC-018). */
  readonly unlisted = input(false);
  /** The repository is virtual: its folders hold what it generates and carry no properties (Q-STOR-626). */
  readonly virtual = input(false);

  /** A system repository: Quader writes its folders for its own work, and they carry no key a person sets (R-REPO-070, R-REPO-075). */
  protected readonly system = computed(() => isSystemRepositoryName(this.repository()));
  protected readonly detailsOpen = signal(false);
  protected readonly detailsHint = $localize`:@@files.folder-details-hint:The folder's properties.`;

  /** The verb of the upload's commands. */
  protected readonly uploadVerb = $localize`:@@files.upload-verb:Upload`;
  /** The folder's name for the panel of its upload: its last segment, or the repository at its root. */
  protected readonly folderName = computed(() => (this.path() === '' ? this.repository() : nameOf(this.path())));
  protected readonly folderActionsLabel = $localize`:@@files.folder-actions:More actions for this folder`;
  /** The folder's menu: below the root, for a holder of `delete` or where it may be copied or moved. */
  protected readonly folderMenu = computed(() => this.path() !== '' && (this.permissions().delete || this.copyable() || this.movable()));

  constructor() {
    // New folder opens for the assistant as by its button, where the caller may deploy (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'deployContent',
      () => (this.permissions().deploy ? void this.newFolder() : 'Only a caller who may deploy to the repository creates a folder in it.'),
      inject(DestroyRef),
    );
  }

  protected async upload(): Promise<void> {
    const data: UploadDialogData = {
      repository: this.repository(),
      folder: this.path(),
      canOverwrite: this.permissions().overwrite,
    };
    const ref = this.dialog.open<UploadDialog, UploadDialogData, number>(UploadDialog, { data, width: '40rem', maxWidth: '95vw' });
    const uploaded = (await firstValueFrom(ref.closed)) ?? 0;
    if (uploaded > 0) this.view().reload();
  }

  protected async newFolder(): Promise<void> {
    const data: FolderDialogData = { repository: this.repository(), parent: this.path() };
    const ref = this.dialog.open<FolderDialog, FolderDialogData, string>(FolderDialog, { data, width: '40rem', maxWidth: '95vw' });
    const created = await firstValueFrom(ref.closed);
    if (created) {
      this.notifier.status($localize`:@@files.folder-created:Folder ${created}:path: created.`);
      this.view().reload();
    }
  }
}
