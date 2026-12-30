import { NgTemplateOutlet } from '@angular/common';
import { Component, Injector, effect, inject, input, model, signal, untracked } from '@angular/core';
import { DisclosureMemory } from '../../core/disclosure-memory';
import { Count, CountPill } from './figure';
import { Help } from './help';

let nextDisclosureId = 1;

/**
 * The one collapsible section of every screen (Q-UI-322, Q-UI-319, Q-UI-552): the details of a content page, the groups of a
 * settings page and of an editor, closed at first unless the screen opens it. A small heading at the text's size with a chevron
 * before it, one muted line of hint, and the content that folds with the animation of the style guide.
 *
 * `inline` is the same toggle without the section around it: no heading element, no rule above it, no room above and below. It
 * folds a detail inside a section or a table cell (a pattern syntax, a request body, a certificate, the messages of a row). The
 * app has no bare details element (a lint rule refuses one): every fold is this component, so every fold has the one chevron.
 *
 * A fold slides from the viewer's first act on it (Q-UI-8322). Until then it is drawn as it stands, without a motion: open when its data
 * arrives, when the address names it, when the viewer had left it open. A control elsewhere that opens it for the viewer says so with
 * `movedByViewer()`.
 *
 * `remember` names a **Details** section by its screen (`file.details`): it opens as the viewer left it (R-UI-067, Q-UI-319,
 * Q-UI-967), kept in the browser per user by `DisclosureMemory`.
 */
@Component({
  selector: 'quader-disclosure',
  host: { '[class.inline]': 'inline()' },
  template: `
    <ng-template #toggle>
      <button
        [class.toggle]="!inline()"
        [class.inline-toggle]="inline()"
        [class.named]="name() !== ''"
        type="button"
        [attr.aria-expanded]="expanded()"
        [attr.aria-controls]="bodyId"
        (click)="flip()"
      >
        <span class="material-icons chevron" [class.still]="!moved()" aria-hidden="true">chevron_right</span>
        <span>{{ heading() }}@if (name()) {&ngsp;<code translate="no">{{ name() }}</code>}</span>
        <!-- The space is the heard one between the heading and its number ("System repositories 2"); a flex row gives it no room. -->
        @if (count(); as c) {
          &ngsp;<quader-count [count]="c" />
        }
        @if (note()) {
          <span class="note" [class.warning]="noteTone() === 'warn'"
            >@if (noteTone() === 'warn') {<span class="material-icons" aria-hidden="true">warning</span>}{{ note() }}</span
          >
        }
      </button>
    </ng-template>
    <div class="disclosure">
      @if (inline()) {
        <!-- One line with the sign after the toggle, as the headings have it; without a help the toggle stands by itself. -->
        <div class="inline-line" [class.with-help]="!!help()"><ng-container [ngTemplateOutlet]="toggle" /><quader-help [text]="help()" [about]="heading()" /></div>
      } @else if (level() === 3) {
        <h3 class="heading" [class.with-help]="!!help()"><ng-container [ngTemplateOutlet]="toggle" /><quader-help [text]="help()" [about]="heading()" /></h3>
      } @else {
        <h2 class="heading" [class.with-help]="!!help()"><ng-container [ngTemplateOutlet]="toggle" /><quader-help [text]="help()" [about]="heading()" /></h2>
      }
      @if (hint()) {
        <p class="hint">{{ hint() }}</p>
      }
      <div class="collapse-region" [class.still]="!moved()" [class.open]="expanded()" [id]="bodyId">
        <!-- The padding is the inner element's: the element the region folds takes no room when closed, a padding of it would. -->
        <div><div class="body"><ng-content /></div></div>
      </div>
    </div>
  `,
  imports: [CountPill, Help, NgTemplateOutlet],
  styles: `
    :host {
      display: block;
    }
    .disclosure {
      padding-block: var(--quader-space-3);
      border-block-start: 1px solid var(--quader-border);
    }
    :host(.inline) .disclosure {
      padding-block: 0;
      border-block-start: 0;
    }
    .heading {
      margin: 0;
      font-size: var(--quader-text-size);
      font-weight: 600;
    }
    /* The sign (24 px) on the middle of the toggle's line, making it no taller (R-UI-175). */
    .heading.with-help,
    .inline-line.with-help {
      display: flex;
      align-items: center;
    }
    /* A heading that wraps (a guide section's at 390 px) starts its second line under its first, not centred as a button's label is. */
    .toggle,
    .inline-toggle {
      display: inline-flex;
      align-items: center;
      gap: var(--quader-space-1);
      padding: 0;
      border: 0;
      background: none;
      color: var(--quader-heading);
      font: inherit;
      text-align: start;
      cursor: pointer;
    }
    /* Outside a heading the toggle keeps the heading's weight, so a fold reads the same wherever it stands. Its own class keeps it
       out of the list of a page's sections, which reads .toggle. */
    .inline-toggle {
      font-weight: 600;
      /* A button's label stays on one line (R-UI-171): in a narrow cell (a replica's Valkey state) "Technical details" broke in two. */
      white-space: nowrap;
    }
    /* A name is as long as its package says (an RPM trigger's folders): it goes on in the heading's line and wraps inside the page, the
       chevron on the middle of the first line. */
    .named {
      align-items: flex-start;
      white-space: normal;
      overflow-wrap: anywhere;
    }
    .named code {
      display: inline;
    }
    .named > .chevron,
    :host(.inline) .named > .chevron {
      margin-block: calc((var(--quader-line) - 1.25rem) / 2);
    }
    .toggle:focus-visible,
    .inline-toggle:focus-visible {
      outline: var(--quader-focus-ring);
      outline-offset: 2px;
    }
    .chevron {
      font-size: 1.25rem;
      transition: transform var(--quader-motion-duration) var(--quader-motion-easing);
    }
    .chevron.still {
      transition: none;
    }
    /* The chevron (20 px) takes 16 px of the line: in a table cell, whose line is 16 px, it is centred on it and adds nothing to
       the row; beside a paragraph's taller line the toggle is that line's height. */
    :host(.inline) .chevron {
      margin-block: -0.125rem;
    }
    .note {
      margin-inline-start: var(--quader-space-2);
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
      font-weight: 400;
      text-align: start;
    }
    /* A note that is a warning (a section's line that needs action, R-UI-267): the warning's colour with its icon before it, on the
       middle of the note's first line (R-UI-175). Not .warn: a span with .warn and an icon is drawn as a status badge
       (_controls.scss), a pill of one line that cut a section's warning at 390 px. */
    .note.warning {
      color: var(--quader-status-warn);
    }
    .note.warning > .material-icons {
      margin-block: calc((var(--quader-line) - 1rem) / 2);
      margin-inline-end: var(--quader-space-1);
      font-size: 1rem;
      vertical-align: top;
    }
    [aria-expanded='true'] > .chevron {
      transform: rotate(90deg);
    }
    .hint {
      margin: var(--quader-space-1) 0 0;
      padding-inline-start: calc(1.25rem + var(--quader-space-1));
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }
    .body {
      padding-block-start: var(--quader-space-3);
      padding-inline-start: calc(1.25rem + var(--quader-space-1));
    }
    :host(.inline) .body {
      padding-block-start: var(--quader-space-2);
    }
  `,
})
export class Disclosure {
  readonly heading = input.required<string>();
  /** The name of the thing the heading speaks of, after it in the code font: a file's or a script's name. Empty for none. */
  readonly name = input('');
  /** One muted line under the heading that says what is inside. */
  readonly hint = input('');
  /**
   * What the section is, behind the help sign after the toggle (R-UI-267): outside the button, so the sign is no control inside a
   * control. Empty shows none.
   */
  readonly help = input('');
  /** A short state after the heading, such as "Unsaved changes" of a closed section that holds one (R-UI-087). */
  readonly note = input('');
  /**
   * The note's tone: `muted` for a state, `warn` for a line that needs action (a Bastion's replicas that run different versions),
   * in the warning's colour with its icon.
   */
  readonly noteTone = input<'muted' | 'warn'>('muted');
  /**
   * The number of entries of a section that is a list, after its heading as the neutral badge of a count, as a page's heading and a
   * tab carry it (Q-UI-550): **System repositories 2** (R-UI-192), with the sentence that says what it counts (R-UI-300). `null` shows none.
   */
  readonly count = input<Count | null>(null);
  readonly expanded = model(false);
  /** A fold inside a section or a cell: the toggle without a heading, a rule or room around it (Q-UI-552). */
  readonly inline = input(false);
  /** The level of the heading: 3 for the sections under a heading of their own (the **Guide** of Set up client, Q-UI-805). */
  readonly level = input<2 | 3>(2);
  /**
   * The screen and section of a **Details** section whose open state is kept per viewer (Q-UI-967), such as `file.details`; empty
   * for every other fold, which opens as its screen says.
   */
  readonly remember = input('');

  protected readonly bodyId = `quader-disclosure-${nextDisclosureId++}`;
  /** The viewer has opened or closed the fold: from then on it slides (Q-UI-8322). */
  protected readonly moved = signal(false);
  private readonly injector = inject(Injector);

  constructor() {
    // A section the viewer left open opens again; the store is asked only by a section that is remembered.
    effect(() => {
      const id = this.remember();
      if (!id || !this.memory().isOpen(id)) return;
      untracked(() => {
        if (!this.expanded()) this.expanded.set(true);
      });
    });
  }

  /** The viewer's act on another control (the offer of a connection test) is about to open the fold: it slides as at its own toggle. */
  movedByViewer(): void {
    this.moved.set(true);
  }

  protected flip(): void {
    this.moved.set(true);
    const open = !this.expanded();
    this.expanded.set(open);
    const id = this.remember();
    if (id) this.memory().set(id, open);
  }

  private memory(): DisclosureMemory {
    return this.injector.get(DisclosureMemory);
  }
}
