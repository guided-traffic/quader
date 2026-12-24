import { Component, DestroyRef, computed, inject, input, resource } from '@angular/core';
import { AgentForms, rowConfirmation } from '../../shared/agent-fill';
import { QuaderDialog } from '../../shared/ui/dialog';
import { FileLinkDialog, FileLinkDialogData } from './file-link-dialog';
import { FileLinkReach } from './file-link-reach';
import { fileTitle } from '../../shared/blob-name';

/**
 * **Share by link** of one stored file (R-UI-278): a quiet button with the link's icon at the end of a row (`size="row"`), or a button
 * with its word among a file's acts on its page (`size="page"`), that opens the dialog of the file's links. Drawn only for a reader who
 * may create a link in the repository (`deploy`, FileLinkReach): absent, never disabled, for anyone else. The page decides that a link
 * can exist there at all (a local repository's stored file, never an image's).
 */
@Component({
  selector: 'quader-file-link-act',
  template: `
    @if (allowed.value()) {
      @if (size() === 'page') {
        <button class="btn btn-default on-line" type="button" data-testid="share-link" (click)="open()">
          <span class="material-icons" aria-hidden="true">link</span>
          <ng-container i18n="@@file-links.share">Share by link</ng-container>
        </button>
      } @else {
        <button
          class="btn btn-tertiary btn-icon on-line"
          type="button"
          data-testid="share-link"
          [attr.aria-label]="rowLabel()"
          [attr.title]="rowLabel()"
          (click)="open()"
        >
          <span class="material-icons" aria-hidden="true">link</span>
        </button>
      }
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
})
export class FileLinkAct {
  private readonly dialog = inject(QuaderDialog);
  private readonly reach = inject(FileLinkReach);

  /** The qualified name of the repository that holds the file. */
  readonly repository = input.required<string>();
  /** The file's path in that repository. */
  readonly path = input.required<string>();
  /** What names the file where its upstream names it by a content address (Q-UI-2625). */
  readonly label = input<string>();
  /** `row`: the icon at a row's end; `page`: the button with its word among the file's acts. */
  readonly size = input<'row' | 'page'>('row');

  protected readonly allowed = resource({
    params: () => this.repository(),
    loader: ({ params }) => this.reach.mayLink(params),
  });
  protected readonly rowLabel = computed(() => {
    const name = fileTitle(this.path(), this.label());
    return $localize`:@@file-links.share-file:Share ${name}:name: by link`;
  });

  constructor() {
    // On a file's page the links' dialog opens for the assistant as by the button; in a list each file's row has its own (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'createFileLink',
      () => {
        if (this.size() !== 'page') return rowConfirmation('file');
        return this.allowed.value() ? this.open() : 'Only a caller who may share the repository\'s files by link opens the dialog.';
      },
      inject(DestroyRef),
    );
  }

  protected open(): void {
    const data: FileLinkDialogData = { repository: this.repository(), path: this.path(), label: this.label() };
    this.dialog.open<FileLinkDialog, FileLinkDialogData>(FileLinkDialog, { data, width: '44rem', maxWidth: '95vw' });
  }
}
