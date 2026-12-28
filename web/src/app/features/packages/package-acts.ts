import { ChangeDetectionStrategy, Component, Provider, input, signal } from '@angular/core';
import { Sentence } from '../../shared/sentence';
import { gateActSlot } from '../../shared/signatures/gate-act';
import { CLEANUP_MARK_ACTS, FILE_LINK_ACT, GATE_ACT, PACKAGE_OWNERS_ACT, ROLE_UPLOAD_ACT, SIGNATURE_ADD_ACT, VERSION_IMPORT_LOG, VERSION_PROPERTIES, VSX_BLOCK_ACT } from '../../views/acts';
import { VersionPropertiesAct } from '../properties/version-properties-act';
import { CleanupMarkActs } from './cleanup-mark-acts';
import { conanDeleteAct } from './conan-delete-act';
import { FileLinkAct } from '../file-links/file-link-act';
import { collectionUpload } from '../repositories/content/ansible-upload-targets';
import { AnsibleImportLog } from './ansible-import-log';
import { PackageOwnersAct } from './package-owners';
import { SignatureAddAct } from './signature-add-act';
import { VsxBlockAct } from './vsx-block-act';

/**
 * **Upload collection** under a role's README note (R-ANS-061, Q-UI-1323, `ROLE_UPLOAD_ACT` of views/acts.ts): the project's Ansible
 * Galaxy repositories this reader may publish a collection into (ansible-upload-targets.ts); nothing where there is none.
 */
@Component({
  selector: 'quader-role-upload-act',
  imports: [Sentence],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (targets().length > 0) {
      <p class="role-upload">
        <button class="btn btn-default" type="button" data-testid="role-upload" (click)="upload()">
          <span class="material-icons" aria-hidden="true">upload</span>
          <ng-container i18n="@@pkg.role.upload">Upload collection</ng-container>
        </button>
      </p>
    } @else if (elsewhere(); as sentence) {
      <p class="role-upload" data-testid="upload-elsewhere"><quader-sentence [text]="sentence" /></p>
    }
  `,
  styles: `
    /* A line of the role's note (ansible-role.ts). */
    :host {
      display: contents;
    }
  `,
})
export class RoleUploadAct {
  /** The project of the page: where a collection with the role would be published. */
  readonly project = input('');

  private readonly uploads = collectionUpload(() => this.project() || undefined);
  protected readonly targets = this.uploads.targets;
  protected readonly elsewhere = this.uploads.elsewhere;

  protected upload(): void {
    this.uploads.open();
  }
}

/**
 * The acts the package pages of the main installation offer in their views (R-UI-223, views/acts.ts): the signature gate's release and
 * withdrawal, Add signature to a refused version, a role's Upload collection, an Ansible collection's Import log, Share by link of a
 * version's file, Keep of a version scheduled for deletion, the properties of a version's lead file, a VS Code extension's Block this
 * extension and Block this publisher, and Delete of a Conan recipe revision or binary. A page lists them in its `providers`.
 */
export function providePackageActs(): Provider[] {
  return [
    { provide: GATE_ACT, useFactory: gateActSlot },
    // Add signature to a version refused for want of one (Q-ANS-145); the act draws itself only for its format and a reader who may deploy.
    { provide: SIGNATURE_ADD_ACT, useValue: { component: SignatureAddAct, offered: signal(true) } },
    { provide: ROLE_UPLOAD_ACT, useValue: { component: RoleUploadAct, offered: signal(true) } },
    { provide: VERSION_IMPORT_LOG, useValue: { component: AnsibleImportLog, offered: signal(true) } },
    // Share by link of a version's file a local repository holds (R-UI-278); the act draws itself only for a reader who may deploy there.
    { provide: FILE_LINK_ACT, useValue: { component: FileLinkAct, offered: signal(true) } },
    // The rule's link and Keep beside a version's Deletion scheduled (storage.md R-STOR-041, Q-UI-2153), each for a reader who may.
    cleanupMarkActs(),
    // The properties of the version's lead file in its tab Details (Q-UI-1840); Edit properties only for a holder of annotate.
    { provide: VERSION_PROPERTIES, useValue: { component: VersionPropertiesAct, offered: signal(true) } },
    // Block this extension and Block this publisher in a VS Code extension's details (Q-VSX-77); only for a holder of manage.
    { provide: VSX_BLOCK_ACT, useValue: { component: VsxBlockAct, offered: signal(true) } },
    // Delete of a Conan recipe revision or binary on a version's tab Revisions (Q-CONAN-76); only for a holder of delete there.
    conanDeleteAct(),
  ];
}

/**
 * **Owners** in a package's Details (R-API-048): the package's owners in each local repository that checks them, their changes and who
 * may publish the next version; the act draws nothing where no repository holding the package has ownership.
 */
export function packageOwnersAct(): Provider {
  return { provide: PACKAGE_OWNERS_ACT, useValue: { component: PackageOwnersAct, offered: signal(true) } };
}

/** The rule's link and Keep of a version or a file a cleanup rule scheduled for deletion (R-STOR-041, Q-UI-2153). */
export function cleanupMarkActs(): Provider {
  return { provide: CLEANUP_MARK_ACTS, useValue: { component: CleanupMarkActs, offered: signal(true) } };
}
