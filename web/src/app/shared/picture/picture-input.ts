import { Component, ElementRef, inject, output, signal, viewChild } from '@angular/core';
import { ChosenPicture, FileRefusal, PICTURE_TOOLS, PICTURE_TYPES, choosePicture } from './picture-file';

/**
 * The browser's file picker for a picture, without a look of its own: a button beside it calls `pick()`. The chosen file is checked and
 * reduced here (`choosePicture`), which takes a moment for a large photo: `reading` holds meanwhile. The class `quader-busy-host` keeps
 * the picker's own click from ending the claim of the button that opened it (`Busy`).
 */
@Component({
  selector: 'quader-picture-input',
  host: { class: 'quader-busy-host' },
  template: `<input #input type="file" class="visually-hidden" tabindex="-1" aria-hidden="true" [accept]="accept" (change)="chosen()" />`,
})
export class PictureInput {
  readonly picked = output<ChosenPicture>();
  readonly refused = output<FileRefusal>();

  private readonly tools = inject(PICTURE_TOOLS);
  private readonly input = viewChild.required<ElementRef<HTMLInputElement>>('input');
  private readonly _reading = signal(false);
  readonly reading = this._reading.asReadonly();
  protected readonly accept = PICTURE_TYPES.join(',');

  pick(): void {
    if (!this._reading()) this.input().nativeElement.click();
  }

  protected async chosen(): Promise<void> {
    const input = this.input().nativeElement;
    const file = input.files?.item(0) ?? null;
    // The same file chosen again after a refusal fires `change` again.
    input.value = '';
    if (file === null) return;
    this._reading.set(true);
    const made = await choosePicture(file, this.tools);
    this._reading.set(false);
    if (typeof made === 'string') this.refused.emit(made);
    else this.picked.emit(made);
  }
}
