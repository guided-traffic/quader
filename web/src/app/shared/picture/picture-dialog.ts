import { Component, ElementRef, computed, effect, inject, signal, untracked, viewChild, viewChildren } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { filter, scan } from 'rxjs';
import { Avatar } from '../../api/identity-api';
import { ApiError } from '../../api/problem';
import { ErrorNotice } from '../error-notice';
import { FormatIconView } from '../format-icon';
import { asApiError } from '../paged-resource';
import { Busy } from '../ui/busy';
import { DIALOG_DATA, DialogRef, DialogTitle } from '../ui/dialog';
import { Loading } from '../ui/loading';
import { CropEditor } from './crop-editor';
import { Cut, FIT, place } from './crop';
import { ChosenPicture, FileRefusal, PICTURE_TOOLS, openPicture } from './picture-file';
import { PictureInput } from './picture-input';
import { fileRefusalText, pictureErrorText } from './picture-messages';
import { PictureAccess, PictureSubject, dialogTitle, placesOf } from './picture-subject';

export interface PictureDialogData {
  readonly subject: PictureSubject;
  readonly access: PictureAccess;
  /** The picture just chosen; null opens the stored one at its cut. */
  readonly chosen: ChosenPicture | null;
}

/** What the editor holds: the picture, its file when it was chosen here, and what is stored of it otherwise. */
interface Opened {
  readonly canvas: HTMLCanvasElement;
  readonly file: Blob | null;
  readonly stored: { readonly cut: Cut; readonly etag: string } | null;
}

/** The side of the stored icon in pixels; the previews are drawn at it and shown smaller, as the icon is. */
const ICON_SIDE = 256;

/**
 * The crop dialog (R-UI-301): the editor, the picture at the sizes it appears in, another picture, and **Save**, which sends the picture
 * with its cut or, for a stored picture, the cut alone. It closes with what the server answered. A click beside it does not close it,
 * because its main gesture is a drag; **Cancel** and Escape do, but not while it sends.
 */
@Component({
  selector: 'quader-picture-dialog',
  imports: [Busy, CropEditor, DialogTitle, ErrorNotice, FormatIconView, Loading, PictureInput],
  template: `
    <h2 quaderDialogTitle data-agent-form="none">{{ title }}</h2>
    <div class="dialog-body">
      <div class="parts">
        <div class="editing">
          <quader-crop-editor [picture]="opened()?.canvas ?? null" [(cut)]="cut" [round]="round" [locked]="sending()">
            @if (loading()) {
              <quader-loading i18n="@@picture.loading">Loading the picture.</quader-loading>
            }
          </quader-crop-editor>
          <button class="btn btn-default choose" type="button" [disabled]="sending()" [quaderBusy]="input.reading()" (click)="input.pick()" i18n="@@picture.choose">
            Choose image…
          </button>
          <quader-picture-input #input (picked)="choose($event)" (refused)="refuse($event)" />
        </div>
        <ul class="places">
          @for (p of places; track p.name) {
            <li>
              <span class="preview" [class.quader-picture]="opened()" [class.round]="round" [style.inline-size.px]="p.side" [style.block-size.px]="p.side">
                <canvas #preview [attr.width]="iconSide" [attr.height]="iconSide" aria-hidden="true"></canvas>
                @if (p.badge) {
                  <quader-format-icon class="badge" aria-hidden="true" [format]="format" />
                }
              </span>
              {{ p.name }}
            </li>
          }
        </ul>
      </div>
      <p class="hint kept" i18n="@@picture.kept.short">Quader keeps the whole picture, so you can change the section later.</p>
      <div #answer>
        @if (message(); as text) {
          <p class="field-error" role="alert"><span class="material-icons" aria-hidden="true">error</span> {{ text }}</p>
        }
        @if (failure(); as e) {
          <quader-error-notice [error]="e" (retry)="retry()" />
        }
      </div>
    </div>
    <div class="dialog-actions">
      <button class="btn btn-tertiary" type="button" [disabled]="sending()" (click)="close()" i18n="@@picture.cancel">Cancel</button>
      <button #save class="btn btn-confirm" type="button" [disabled]="sending() || !changed()" [quaderBusy]="sending()" (click)="send()" i18n="@@picture.save">
        Save
      </button>
    </div>
  `,
  styles: `
    :host {
      --crop-height: clamp(8rem, 40vh, 18.75rem);
    }
    .parts {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-6);
    }
    .editing {
      flex: none;
      inline-size: calc(var(--crop-height) * 1.2);
      max-inline-size: 100%;
    }
    .choose {
      margin-block-start: var(--quader-space-3);
    }
    .places {
      display: flex;
      flex: 1 1 auto;
      flex-direction: column;
      align-items: center;
      gap: var(--quader-space-6);
      margin: 0;
      padding: 0;
      list-style: none;
      color: var(--quader-text-muted);
      font: var(--quader-type-body-small);
      li {
        display: flex;
        flex-direction: column;
        align-items: center;
        gap: var(--quader-space-2);
        text-align: center;
      }
    }
    .preview {
      display: inline-block;
      border-radius: 18.75%;
      &:not(.quader-picture) {
        background: var(--quader-surface-variant);
      }
      &.round {
        border-radius: 50%;
      }
      canvas {
        display: block;
        inline-size: 100%;
        block-size: 100%;
        border-radius: inherit;
      }
    }
    .badge {
      position: absolute;
      inset: auto -4px -4px auto;
      z-index: 1;
      font-size: 1rem;
    }
    .kept {
      margin-block-start: var(--quader-space-3);
    }
    .field-error {
      margin-block-start: var(--quader-space-3);
    }
    @media (max-width: 47.99rem) {
      :host {
        --crop-height: clamp(8rem, 28vh, 18.75rem);
      }
      .parts {
        flex-direction: column;
        align-items: stretch;
        gap: var(--quader-space-3);
      }
      .editing {
        inline-size: auto;
      }
      .places {
        flex-direction: row;
        align-items: flex-end;
        justify-content: center;
      }
    }
  `,
})
export class PictureDialog {
  protected readonly data = inject<PictureDialogData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<Avatar>>(DialogRef);
  private readonly tools = inject(PICTURE_TOOLS);

  protected readonly title = dialogTitle(this.data.subject);
  protected readonly places = placesOf(this.data.subject);
  protected readonly round = this.data.subject.kind === 'user';
  protected readonly format = this.data.subject.kind === 'repository' ? this.data.subject.format : '';
  protected readonly iconSide = ICON_SIDE;

  protected readonly opened = signal<Opened | null>(null);
  protected readonly cut = signal<Cut>(FIT);
  protected readonly loading = signal(false);
  protected readonly sending = signal(false);
  /** A refusal that has a sentence of its own; every other failure keeps the general notice. */
  protected readonly message = signal<string | null>(null);
  protected readonly failure = signal<ApiError | null>(null);

  /** The cut as the server will make it: what the previews show and what is sent. */
  private readonly placed = computed(() => {
    const canvas = this.opened()?.canvas;
    return canvas ? place(canvas, this.cut()) : null;
  });
  protected readonly changed = computed(() => {
    const opened = this.opened();
    const placed = this.placed();
    if (!opened || !placed) return false;
    if (!opened.stored) return true;
    const { zoom, x, y } = opened.stored.cut;
    return placed.cut.zoom !== zoom || placed.cut.x !== x || placed.cut.y !== y;
  });

  private readonly previews = viewChildren<ElementRef<HTMLCanvasElement>>('preview');
  private readonly answer = viewChild.required<ElementRef<HTMLElement>>('answer');
  private readonly saveButton = viewChild.required<ElementRef<HTMLButtonElement>>('save');
  /** How often Escape asked the dialog to close. */
  private readonly escapes = toSignal(this.ref.keydownEvents.pipe(filter((e) => e.key === 'Escape' && !e.defaultPrevented), scan((n) => n + 1, 0)), {
    initialValue: 0,
  });

  constructor() {
    // Escape and a click beside the dialog both do nothing then; Escape closes it here.
    this.ref.disableClose = true;
    effect(() => {
      if (this.escapes() > 0) untracked(() => this.close());
    });
    effect(() => {
      const canvas = this.opened()?.canvas;
      const square = this.placed()?.square;
      for (const preview of this.previews()) {
        const ctx = preview.nativeElement.getContext('2d');
        if (!ctx) continue;
        ctx.clearRect(0, 0, ICON_SIDE, ICON_SIDE);
        if (!canvas || !square) continue;
        ctx.imageSmoothingQuality = 'high';
        ctx.drawImage(canvas, square.left, square.top, square.side, square.side, 0, 0, ICON_SIDE, ICON_SIDE);
      }
    });
    if (this.data.chosen) this.choose(this.data.chosen);
    else void this.load();
  }

  protected choose({ canvas, file }: ChosenPicture): void {
    this.clear();
    this.cut.set(FIT);
    this.opened.set({ canvas, file, stored: null });
  }

  protected refuse(refusal: FileRefusal): void {
    this.clear();
    this.message.set(fileRefusalText(refusal));
    this.show();
  }

  /** The record before the picture: when somebody replaces the picture between the two reads, saving answers 412 and nothing is cut blindly. */
  private async load(): Promise<void> {
    this.loading.set(true);
    try {
      const { value, etag } = await this.data.access.read();
      const canvas = await openPicture(await this.data.access.source(), this.tools);
      // Another picture chosen meanwhile stays.
      if (this.opened()) return;
      this.clear();
      if (canvas === null) {
        this.refuse('unreadable');
        return;
      }
      this.cut.set(value.cut);
      this.opened.set({ canvas, file: null, stored: { cut: value.cut, etag } });
    } catch (e) {
      if (!this.opened()) this.fail(e);
    } finally {
      this.loading.set(false);
    }
  }

  protected retry(): void {
    if (this.opened()) void this.send();
    else void this.load();
  }

  protected async send(): Promise<void> {
    const opened = this.opened();
    const placed = this.placed();
    if (!opened || !placed || this.sending()) return;
    this.clear();
    this.sending.set(true);
    try {
      const { access } = this.data;
      this.ref.close(opened.file ? await access.set(opened.file, placed.cut) : await access.recut(placed.cut, opened.stored?.etag ?? ''));
    } catch (e) {
      this.sending.set(false);
      this.fail(e);
      // The focus was on the button, which was off while the dialog sent.
      setTimeout(() => this.saveButton().nativeElement.focus());
    }
  }

  protected close(): void {
    if (!this.sending()) this.ref.close();
  }

  private clear(): void {
    this.message.set(null);
    this.failure.set(null);
  }

  private fail(e: unknown): void {
    const error = asApiError(e);
    const text = pictureErrorText(error);
    if (text !== null) this.message.set(text);
    else this.failure.set(error);
    this.show();
  }

  /** Where the dialog is higher than the window, its body scrolls: the refusal must not wait below. */
  private show(): void {
    setTimeout(() => this.answer().nativeElement.scrollIntoView?.({ block: 'nearest' }));
  }
}
