import { Component, input } from '@angular/core';
import { MaskedNote } from './masked-note';
import { KeptText } from './pub-facts';

/**
 * A text file of a version's archive as it was kept (formats/pub.md R-PUB-026): text with its line breaks, never markup, wrapped at the
 * page's width so that it grows the page (R-UI-215), and the note where Quader kept the file's start alone.
 */
@Component({
  selector: 'quader-kept-text',
  imports: [MaskedNote],
  template: `
    @if (text().cut) {
      <p class="hint" role="note" i18n="@@pkg.kept-text.cut">Only the start of {{ text().file }} is kept, because the file is larger than 512&nbsp;KiB.</p>
    }
    <quader-masked-note [count]="text().masked" />
    <p class="kept" translate="no" data-testid="kept-text">{{ text().text }}</p>
  `,
  styles: `
    :host {
      display: block;
    }
    .kept {
      margin: 0;
      max-inline-size: 80ch;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }
  `,
})
export class KeptTextBlock {
  readonly text = input.required<KeptText>();
}
