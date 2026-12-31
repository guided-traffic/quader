import { Component, input, model } from '@angular/core';
import { DeliveryMode, modeName } from './upstream/upstream-words';

/**
 * The two delivery modes of a remote repository as a choice with their sentences (remote-curation.md R-CUR-001, R-CUR-018): in the
 * settings' section **Delivery** and in the creation form's group of that name.
 */
@Component({
  selector: 'quader-delivery-modes',
  template: `
    <fieldset class="mode" [disabled]="disabled()">
      <legend i18n="@@delivery.mode">Delivery mode</legend>
      @for (m of modes; track m) {
        <label class="mode-option">
          <input type="radio" name="delivery-mode" [value]="m" [checked]="mode() === m" (change)="mode.set(m)" />
          <span class="mode-title">{{ name(m) }}</span>
          <span class="hint">{{ sentence(m) }}</span>
        </label>
      }
    </fieldset>
  `,
  styles: `
    .mode {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-2);
      max-inline-size: 36rem;
      margin: 0 0 var(--quader-space-3);
      padding: 0;
      border: 0;

      legend {
        margin-block-end: var(--quader-space-2);
        font-weight: 600;
      }
    }
    // A choice and its sentence, as the mode of a remote's mirror (mirror-settings.ts).
    .mode-option {
      display: grid;
      grid-template-columns: auto 1fr;
      column-gap: var(--quader-space-2);
      padding: var(--quader-space-3);
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-l);

      input {
        grid-row: 1 / span 2;
      }
      .hint {
        grid-column: 2;
        margin: 0;
      }
    }
    .mode-title {
      font-weight: 600;
    }
  `,
})
export class DeliveryModes {
  readonly mode = model.required<DeliveryMode>();
  readonly disabled = input(false);
  /** A remote of a format without package names, which decides a file by its path (Q-REPO-545). */
  readonly byPath = input(false);

  protected readonly modes: readonly DeliveryMode[] = ['allExceptBlocked', 'onlyAllowed'];
  protected readonly name = modeName;

  protected sentence(m: DeliveryMode): string {
    if (this.byPath()) {
      return m === 'onlyAllowed'
        ? $localize`:@@delivery.mode.only-allowed.hint-files:Nothing is fetched or delivered unless a rule allows its path.`
        : $localize`:@@delivery.mode.all-except-blocked.hint-files:Every file is fetched and delivered unless a rule blocks its path. This is the default.`;
    }
    return m === 'onlyAllowed'
      ? $localize`:@@delivery.mode.only-allowed.hint:Nothing is delivered unless a rule allows it. Readers ask for what they need, and those who manage the repository decide.`
      : $localize`:@@delivery.mode.all-except-blocked.hint:Every package and version is delivered unless a rule blocks it. This is the default.`;
  }
}
