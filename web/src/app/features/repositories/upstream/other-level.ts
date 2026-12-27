import { Component, computed, inject, input, output, signal } from '@angular/core';
import { ApiError } from '../../../api/problem';
import { RemoteDownload } from '../../../api/remote-downloads-api';
import { Busy } from '../../../shared/ui/busy';
import { Disclosure } from '../../../shared/ui/disclosure';
import { UpstreamActions } from './upstream-actions';

/** The kinds of level whose list may lack one the upstream has: an RPM remote's roots, an apk remote's directories (Q-UI-2394). */
export type OtherLevelKind = 'root' | 'directory';

/**
 * **Read another root** of an RPM remote, or directory of an apk remote (Q-UI-20610): neither upstream lists what it has, so the tab
 * lists the ones the remote names and those it holds, and this field, closed at first, reads the index of any other by its path. A
 * path that is none is refused at the field; the tab follows the read it started.
 */
@Component({
  selector: 'quader-other-level',
  imports: [Busy, Disclosure],
  template: `
    <quader-disclosure [inline]="true" [heading]="words().heading" data-testid="upstream-other-level">
      <form data-agent-form="none" (submit)="submit($event)" novalidate>
        <label class="field-label" for="upstream-other-level">{{ words().label }}</label>
        <div class="field-action-row">
          <input
            id="upstream-other-level"
            class="text-input field-w-name"
            type="text"
            autocomplete="off"
            spellcheck="false"
            [value]="text()"
            [attr.aria-invalid]="refused() ? 'true' : null"
            [attr.aria-describedby]="refused() ? 'upstream-other-level-hint upstream-other-level-error' : 'upstream-other-level-hint'"
            (input)="type($any($event.target).value)"
          />
          <button class="btn btn-default" type="submit" [disabled]="reading()" [quaderBusy]="busy()" i18n="@@upstream.index.read">Read the index</button>
        </div>
        @if (refused()) {
          <p class="field-error" id="upstream-other-level-error" role="alert">{{ words().refused }}</p>
        }
        <p class="hint" id="upstream-other-level-hint">
          <ng-container i18n="@@upstream.other-level.hint">The path below the upstream's address, such as <span class="with-stop"><code translate="no">{{ words().example }}</code>.</span></ng-container>
        </p>
      </form>
    </quader-disclosure>
  `,
  styles: `
    :host {
      display: block;
      align-self: stretch;
    }
    .field-label {
      display: block;
      margin-block-end: var(--quader-space-1);
    }
    /* The field stands in no .field, whose end margin the row's button makes up for. */
    .field-action-row {
      row-gap: var(--quader-space-2);

      > input {
        max-inline-size: 100%;
      }
      > .btn {
        margin-block-end: 0;
      }
    }
    .hint,
    .field-error {
      margin-block: var(--quader-space-1) 0;
      overflow-wrap: anywhere;
    }
  `,
})
export class OtherLevel {
  private readonly actions = inject(UpstreamActions);

  readonly kind = input.required<OtherLevelKind>();
  /** A read of the tab waits or runs: no second one starts. */
  readonly reading = input(false);
  /** The read started, or the one of that level already under way or lately failed: its path and its row. */
  readonly started = output<{ readonly path: readonly string[]; readonly row: RemoteDownload }>();

  protected readonly text = signal('');
  protected readonly refused = signal<ApiError | null>(null);
  protected readonly busy = signal(false);

  protected readonly words = computed(() =>
    this.kind() === 'root'
      ? {
          heading: $localize`:@@upstream.other-level.root:Read another root`,
          label: $localize`:@@upstream.other-level.root-label:Path of the root`,
          refused: $localize`:@@upstream.other-level.root-refused:This is not the path of a root. Enter the folder that holds repodata, without the upstream's address.`,
          example: '10/HighAvailability/x86_64/os',
        }
      : {
          heading: $localize`:@@upstream.other-level.directory:Read another directory`,
          label: $localize`:@@upstream.other-level.directory-label:Path of the directory`,
          refused: $localize`:@@upstream.other-level.directory-refused:This is not the path of a directory. Enter the folder of an architecture that holds the index, without the upstream's address.`,
          example: 'edge/testing/x86_64',
        },
  );

  protected type(value: string): void {
    this.text.set(value);
    this.refused.set(null);
  }

  protected async submit(event: Event): Promise<void> {
    event.preventDefault();
    const path = this.text().trim().replace(/^\/+|(?<!\/)\/+$/g, '');
    if (path === '' || this.reading() || this.busy()) return;
    this.refused.set(null);
    this.busy.set(true);
    try {
      const row = await this.actions.readIndex([path], false, (e) => this.refused.set(e));
      if (!row) return;
      this.text.set('');
      this.started.emit({ path: [path], row });
    } finally {
      this.busy.set(false);
    }
  }
}
