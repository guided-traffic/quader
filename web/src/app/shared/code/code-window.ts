import { Component, DestroyRef, ElementRef, ViewEncapsulation, afterRenderEffect, computed, inject, input } from '@angular/core';
import { DOCUMENT } from '@angular/common';
import { CopyButton } from '../copy-button';
import { COMMAND_LANGUAGES, CodeLanguage, CodeMark, KEEP_MAX, highlight } from './code-syntax';

/** The name a terminal window shows for its command line. Program names: not translated. */
const TERMINAL_TITLES: Readonly<Record<string, string>> = { shell: 'shell', powershell: 'PowerShell', cmd: 'cmd' };

/**
 * A snippet as a window (R-UI-121, Q-UI-801): a file is an editor window, its tab the file's name, its lines numbered, **Download**
 * and the copy button in its bar; a command is a terminal window, each command after its prompt. The window is light paper in the
 * light scheme and dark ink in the dark one, with the syntax colours of its language (`code-syntax.ts`); what the reader replaces
 * and where the token goes are marked. A long line wraps with a hanging indent and never inside a flag, a mark or a token's
 * reference that fits a line, so nothing scrolls sideways. The copy button copies the text exactly as it is; the prompts and the numbers are drawn by
 * the stylesheet and are no part of it. A window of the editor or the terminal of no product: no window dots, no logo.
 *
 * Secrets (R-UI-043): the text may hold a token the page wrote into it; it is only displayed and copied, never stored.
 */
@Component({
  selector: 'quader-code-window',
  imports: [CopyButton],
  host: {
    '[class.terminal]': 'terminal()',
    '[class.editor]': '!terminal()',
    '[style.--code-gutter]': 'gutter().line',
    '[style.--code-number]': 'gutter().number',
  },
  template: `
    <figure class="window" [attr.aria-label]="name()">
      <div class="bar">
        <span class="tab"
          ><span class="material-icons" aria-hidden="true">{{ terminal() ? 'terminal' : 'description' }}</span
          ><span class="tab-title" translate="no">{{ title() }}</span></span
        >
        <span class="actions">
          @if (!terminal() && downloadable()) {
            <button class="btn btn-tertiary download" type="button" [attr.aria-label]="downloadLabel()" [title]="downloadLabel()" (click)="download()">
              <span class="material-icons" aria-hidden="true">download</span><span class="btn-label" i18n="@@setup.download">Download</span>
            </button>
          }
          <quader-copy-button [value]="content()" [label]="copyLabel()" [quiet]="true" />
        </span>
      </div>
      <pre class="code" translate="no" tabindex="0" [attr.data-snippet]="snippetId()" [style.--lines]="shownLines()">@for (line of lines(); track $index) {<span class="line" [attr.data-prompt]="line.prompt || null">@for (s of line.segments; track $index) {@if (s.breakBefore) {<wbr />}<span [class]="'k-' + s.kind" [class.keep]="s.keep" [class.long]="s.keep && s.text.length > shortMax" [attr.title]="markTitle(s.kind)">@for (p of s.pieces; track $index) {@if (s.pieces.length > 1 && p.length <= keepMax) {<span class="keep" [class.long]="p.length > shortMax">{{ p }}</span>} @else {{{ p }}}@if (!$last) {<wbr />}}</span>}</span>{{ $last ? ending() : newline }}}</pre>
    </figure>
  `,
  styleUrl: './code-window.scss',
  encapsulation: ViewEncapsulation.None,
})
export class CodeWindow {
  private readonly document = inject(DOCUMENT);

  /** The text, exactly as it is copied. */
  readonly content = input.required<string>();
  readonly language = input<CodeLanguage>('text');
  /** The file the text belongs in; null for a command. A file is an editor window, a command a terminal. */
  readonly fileName = input<string | null>(null);
  readonly marks = input<readonly CodeMark[]>([]);
  /** The stable id of a setup snippet (R-API-030), on the text for a journey to find it. */
  readonly snippetId = input<string | null>(null);
  /** The title of a terminal in place of its command line's name ("bash, zsh"). */
  readonly label = input<string | null>(null);
  readonly copyLabel = input($localize`:@@setup.copy:Copy snippet`);
  /** Whether a file offers **Download**. */
  readonly downloadable = input(true);
  /**
   * How many lines the text shows folded: the rest is cut, not scrolled, and the host's expander shows it (the install panel, R-UI-009,
   * R-UI-215); null for all, at whatever height its lines wrap to.
   */
  readonly shownLines = input<number | null>(null);

  protected readonly terminal = computed(() => this.fileName() === null);
  /** An address breaks after a slash, not at a hyphen of a key: each of its pieces up to this length is held on one line. */
  protected readonly keepMax = KEEP_MAX;
  /** A word up to this length fits every window's line; a longer one may break in a narrow window whose line is shorter (`long`). */
  protected readonly shortMax = 12;
  protected readonly lines = computed(() => {
    const language = this.terminal() && !COMMAND_LANGUAGES.includes(this.language()) ? 'shell' : this.language();
    return highlight(this.content(), language, this.marks());
  });
  protected readonly title = computed(() => this.fileName() ?? this.label() ?? TERMINAL_TITLES[this.language()] ?? 'shell');
  protected readonly name = computed(() =>
    this.terminal() ? $localize`:@@code.window.command:Command, ${this.title()}:title:` : $localize`:@@code.window.file:File ${this.title()}:file:`,
  );
  protected readonly downloadLabel = computed(() => $localize`:@@code.window.download:Download ${this.fileName() ?? ''}:file:`);
  /** The room before a line (`line`) and the box its number or its prompt stands at the end of (`number`). */
  protected readonly gutter = computed(() => {
    if (this.terminal()) {
      const width = Math.max(1, ...this.lines().map((l) => l.prompt.length));
      return { line: `${width + 3}ch`, number: `${width + 1.5}ch` };
    }
    const width = String(this.lines().length).length;
    return { line: `${width + 4.5}ch`, number: `${width + 2.5}ch` };
  });
  /**
   * The line breaks stand between the line elements as text, so the block's text is the snippet's (a selection copies it, and a
   * journey compares it); with the block's white space collapsed they take no room between the lines.
   */
  protected readonly newline = '\n';

  constructor() {
    // The fold (R-UI-009, R-UI-215): folded, the text is cut at its shown lines (`folding`); unfolded it has no cap, so a line that
    // wraps never scrolls inside the window. Between the two its height moves with the style guide's animation, from or to the
    // whole height measured at that moment, and the cap goes once it stands unfolded.
    const host = inject(ElementRef<HTMLElement>).nativeElement as HTMLElement;
    let before: number | null | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    afterRenderEffect(() => {
      const shown = this.shownLines();
      const pre = host.querySelector<HTMLElement>('pre.code');
      const was = before;
      before = shown;
      if (!pre || shown === was) return;
      clearTimeout(timer);
      const settled = (): void => {
        pre.style.removeProperty('max-block-size');
        if (this.shownLines() === null) pre.classList.remove('folding');
      };
      if (shown !== null) {
        // Folding: from the height it has now down to the shown lines.
        if (was !== undefined && !pre.classList.contains('folding')) {
          pre.style.maxBlockSize = `${pre.scrollHeight}px`;
          pre.classList.add('folding');
          void pre.offsetHeight;
        }
        pre.classList.add('folding');
        pre.style.removeProperty('max-block-size');
        return;
      }
      if (was === undefined || was === null) return;
      // Unfolding: up to the whole height, then no cap.
      pre.style.maxBlockSize = `${pre.scrollHeight}px`;
      const ms = parseFloat(getComputedStyle(pre).transitionDuration || '0') * 1000;
      if (!(ms > 0)) settled();
      else timer = setTimeout(settled, ms + 50);
    });
    inject(DestroyRef).onDestroy(() => clearTimeout(timer));
  }
  protected readonly ending = computed(() => (this.content().endsWith('\n') ? '\n' : ''));

  private readonly valueTitle = $localize`:@@code.mark.value:Replace with your own value`;
  private readonly tokenTitle = $localize`:@@code.mark.token:Your token goes here`;

  protected markTitle(kind: string): string | null {
    return kind === 'value' ? this.valueTitle : kind === 'token' ? this.tokenTitle : null;
  }

  /** Offers the file through a Blob URL that is revoked right after the click (R-UI-043). */
  protected download(): void {
    const name = this.fileName();
    if (!name) return;
    const url = URL.createObjectURL(new Blob([this.content()], { type: 'text/plain;charset=utf-8' }));
    try {
      const a = this.document.createElement('a');
      a.href = url;
      a.download = name;
      a.click();
    } finally {
      URL.revokeObjectURL(url);
    }
  }
}
