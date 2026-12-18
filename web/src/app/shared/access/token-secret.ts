import { Component, ElementRef, afterNextRender, inject, input, output, signal } from '@angular/core';
import { Notifier } from '../../core/notifier';
import { TokenWarning } from '../../api/tokens-api';

/** A finding of the token's scope that did not refuse it (authorization.md Q-AUTHZ-459), in the screen's words. */
export function tokenWarningText(w: TokenWarning): string {
  switch (w.code) {
    case 'package_patterns_hide_index':
      return $localize`:@@token-secret.package-patterns-hide-index:The scope reads a Debian, RPM or Alpine repository by package: APT, dnf and apk get no index of it through this token and install nothing from it. For them, create a token that reads such a repository whole.`;
  }
}

/**
 * Shows a created or rotated token value once (R-UI-029, R-UI-043). The value arrives as an
 * input from the owning component, which keeps it in a signal of its own; nothing here stores
 * it. It is a password input with a reveal toggle, `autocomplete="off"` and `spellcheck="false"`;
 * copying happens on an explicit click only. The owner clears the value when `closed` fires. The findings of the token's scope that
 * did not refuse it (`warnings` of the create's answer, Q-AUTHZ-459) stand below the value.
 */
@Component({
  selector: 'quader-token-secret',
  imports: [],
  template: `
    <section class="secret" aria-labelledby="secret-heading" tabindex="-1">
      <h2 id="secret-heading" i18n="@@token-secret.heading">Your new token</h2>
      <p class="warning">
        <span class="material-icons" aria-hidden="true">warning</span>
        <span i18n="@@token-secret.warning">
          Copy the token now. It is shown only once and cannot be retrieved again.
        </span>
      </p>
      <p class="description">{{ description() }}</p>
      <div class="value">
        <label class="visually-hidden" for="secret-value" i18n="@@token-secret.label">Token value</label>
        <input
          id="secret-value"
          [type]="revealed() ? 'text' : 'password'"
          [value]="value()"
          readonly
          autocomplete="off"
          spellcheck="false"
          translate="no"
        />
        <button class="btn btn-tertiary"
          type="button"
          [attr.aria-pressed]="revealed()"
          (click)="revealed.set(!revealed())"
        >
          @if (revealed()) {
            <ng-container i18n="@@token-secret.hide">Hide</ng-container>
          } @else {
            <ng-container i18n="@@token-secret.show">Show</ng-container>
          }
        </button>
        <button class="btn btn-confirm" type="button" (click)="copy()" i18n="@@token-secret.copy">Copy</button>
      </div>
      @for (w of warnings(); track $index) {
        <p class="note">
          <span class="material-icons" aria-hidden="true">warning</span>
          <span>{{ text(w) }}</span>
        </p>
      }
      <button class="btn btn-tertiary" type="button" (click)="closed.emit()" i18n="@@token-secret.done">
        I have copied it
      </button>
    </section>
  `,
  styles: `
    .secret {
      margin-block: var(--quader-space-4);
      padding: var(--quader-space-4);
      border: 2px solid var(--quader-status-warn);
      border-radius: var(--quader-radius-l);
    }
    h2 {
      margin-block: 0 var(--quader-space-3);
      font: var(--quader-type-title-medium);
    }
    .warning {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin-block: 0 var(--quader-space-3);
      font-weight: 600;
    }
    .description {
      margin-block: 0 var(--quader-space-3);
    }
    /* A finding of the scope: the icon stands on the middle of its first line (R-UI-175), the sentence wraps beside it. */
    .note {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin-block: 0 var(--quader-space-3);
    }
    .note .material-icons {
      flex: none;
      color: var(--quader-status-warn);
    }
    .value {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2);
      margin-block-end: var(--quader-space-3);
    }
    /* As wide as a token of 57 characters, not the page (R-UI-085, Q-UI-1147): at 1,440 px the field ran 1,200 px for it. */
    input {
      flex: 0 1 36rem;
      min-inline-size: 0;
      padding: var(--quader-space-2);
      font-family: var(--quader-font-mono);
      color: var(--quader-on-surface);
      background: var(--quader-surface-container);
      border: 1px solid var(--quader-border-strong);
      border-radius: var(--quader-radius-s);
    }
    .visually-hidden {
      position: absolute;
      inline-size: 1px;
      block-size: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
  `,
})
export class TokenSecret {
  readonly value = input.required<string>();
  readonly description = input('');
  /** The findings of the token's scope that did not refuse it. */
  readonly warnings = input<readonly TokenWarning[]>([]);
  readonly closed = output<void>();

  protected readonly text = tokenWarningText;

  protected readonly revealed = signal(false);
  private readonly notifier = inject(Notifier);

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef);
    afterNextRender(() => host.nativeElement.querySelector<HTMLElement>('section')?.focus());
  }

  protected async copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.value());
      this.notifier.status($localize`:@@token-secret.copied:Token copied to the clipboard.`);
    } catch {
      this.notifier.alert(
        $localize`:@@token-secret.copy-failed:The token could not be copied. Show it and copy it by hand.`,
      );
    }
  }
}
