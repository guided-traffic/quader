import { Component, DestroyRef, ElementRef, OnInit, computed, inject, input, output, signal, viewChild } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { AgentForms } from '../agent-fill';
import { Confirm } from '../confirm-dialog';
import { ErrorNotice } from '../error-notice';
import { asApiError } from '../paged-resource';
import { Busy } from '../ui/busy';
import { QuaderDialog } from '../ui/dialog';
import type { Avatar } from '../../api/identity-api';
import type { PictureAccess } from '../../api/pictures-api';
import type { PictureDialog, PictureDialogData } from './picture-dialog';
import { ChosenPicture, FileRefusal } from './picture-file';
import { PictureInput } from './picture-input';
import { fileRefusalText, pictureErrorText } from './picture-messages';
import { PictureSubject, cardTexts } from './picture-subject';

/**
 * The card of a picture (R-UI-051): the picture as it is now, projected by the page, which knows what stands there without one; what it
 * is for; **Choose image…**, or with a picture **Change…** and its removal. A chosen file opens the crop dialog, which is loaded only
 * then. The heading is the page's. `changed` says the new picture's address, null after a removal.
 *
 *   <quader-picture-card [subject]="{ kind: 'user' }" [url]="url()" [access]="access" (changed)="store.set($event)">
 *     <quader-avatar class="picture-now" [seed]="id" [imageUrl]="url()" />
 *   </quader-picture-card>
 */
@Component({
  selector: 'quader-picture-card',
  imports: [Busy, ErrorNotice, PictureInput],
  template: `
    <div class="now"><ng-content /></div>
    <div class="about">
      <p class="purpose">{{ texts().purpose }}</p>
      <div class="row-actions">
        <button #main class="btn btn-default" type="button" [disabled]="removing()" [quaderBusy]="input.reading() || opening()" (click)="url() ? open(null) : input.pick()">
          @if (url()) {
            <ng-container i18n="@@picture.change">Change…</ng-container>
          } @else {
            <ng-container i18n="@@picture.choose">Choose image…</ng-container>
          }
        </button>
        @if (url()) {
          <button class="btn btn-tertiary" type="button" [disabled]="removing()" [quaderBusy]="removing()" (click)="remove()">{{ texts().remove }}</button>
        }
      </div>
      <quader-picture-input #input (picked)="open($event)" (refused)="refuse($event)" />
      <p class="hint" i18n="@@picture.formats">PNG, JPEG or WebP, at most 20&nbsp;MiB and at least 32 by 32&nbsp;pixels.</p>
      <p class="hint">{{ texts().kept }}</p>
      @if (message(); as text) {
        <p class="field-error" role="alert"><span class="material-icons" aria-hidden="true">error</span> {{ text }}</p>
      }
      @if (failure(); as e) {
        <quader-error-notice [error]="e" />
      }
    </div>
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: var(--quader-space-6);
    }
    /* A flex box, so that the picture stands on no text line and its middle is the text's. */
    .now {
      display: flex;
      flex: none;
    }
    .about {
      min-inline-size: 0;
    }
    .purpose {
      margin-block: 0 var(--quader-space-3);
    }
  `,
})
export class PictureCard implements OnInit {
  readonly subject = input.required<PictureSubject>();
  /** The address of the picture; null without one. */
  readonly url = input.required<string | null>();
  readonly access = input.required<PictureAccess>();
  readonly changed = output<string | null>();

  private readonly confirmer = inject(Confirm);
  private readonly dialog = inject(QuaderDialog);
  private readonly notifier = inject(Notifier);
  private readonly forms = inject(AgentForms);
  private readonly destroyed = inject(DestroyRef);
  private readonly main = viewChild.required<ElementRef<HTMLButtonElement>>('main');

  protected readonly texts = computed(() => cardTexts(this.subject().kind));
  protected readonly removing = signal(false);
  /** The dialog's code is on its way. */
  protected readonly opening = signal(false);
  protected readonly message = signal<string | null>(null);
  protected readonly failure = signal<ApiError | null>(null);

  ngOnInit(): void {
    if (this.subject().kind !== 'user') return;
    // Removing the avatar, opened for the assistant as by its button (R-AGENT-011).
    this.forms.registerOpener('removeAvatar', () => (this.url() ? void this.remove() : 'The user has no avatar of their own to remove.'), this.destroyed);
  }

  protected refuse(refusal: FileRefusal): void {
    this.clear();
    this.message.set(fileRefusalText(refusal));
  }

  /** The crop dialog with the chosen picture, or with the stored one. */
  protected async open(chosen: ChosenPicture | null): Promise<void> {
    if (this.opening()) return;
    this.clear();
    // The dialog gives the focus back to what had it, and not every browser gives it to a button that is clicked.
    this.main().nativeElement.focus();
    this.opening.set(true);
    const loaded = await import('./picture-dialog').catch((e: unknown) => this.failure.set(asApiError(e)));
    this.opening.set(false);
    // The page may have been left meanwhile.
    if (!loaded || this.destroyed.destroyed) return;
    const ref = this.dialog.open<PictureDialog, PictureDialogData, Avatar>(loaded.PictureDialog, {
      data: { subject: this.subject(), access: this.access(), chosen },
      width: '40rem',
      disableClose: true,
    });
    const saved = await firstValueFrom(ref.closed);
    if (!saved) return;
    this.changed.emit(saved.url);
    this.notifier.status(this.texts().saved);
  }

  protected async remove(): Promise<void> {
    const texts = this.texts();
    const question = { title: texts.removeTitle, lines: [texts.removeText], confirmLabel: texts.remove };
    const answer = await this.confirmer.ask(
      this.subject().kind === 'user' ? { agentForm: 'removeAvatar', ...question } : { agentForm: 'none', ...question },
    );
    if (answer === null) return;
    this.clear();
    this.removing.set(true);
    try {
      await this.access().remove();
      this.changed.emit(null);
      this.notifier.status(texts.removed);
    } catch (e) {
      const error = asApiError(e);
      const text = pictureErrorText(error);
      if (text !== null) this.message.set(text);
      else this.failure.set(error);
    } finally {
      this.removing.set(false);
      // The button that was pressed is gone with the picture.
      setTimeout(() => this.main().nativeElement.focus());
    }
  }

  private clear(): void {
    this.message.set(null);
    this.failure.set(null);
  }
}
