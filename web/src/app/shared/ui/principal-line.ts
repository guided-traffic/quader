import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { QuaderAvatar } from './avatar';
import type { PrincipalChoice } from './principal-field';
import { principalIcon, principalPrimary, principalSecondary } from './principal-words';

/**
 * One principal as a row names it (R-UI-150, UI-A-27): the avatar of a person (the kind's icon for a group, a service account or a CI
 * mapping), the name and under it the username or the kind. A package's owners and the table of who may publish show it (R-API-048,
 * R-UI-220); `compact` is the one line of an inline list, the avatar at the text's size and the kind for assistive technology only.
 */
@Component({
  selector: 'quader-principal-line',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [QuaderAvatar],
  host: { '[class.compact]': 'compact()' },
  template: `
    <span class="mark picture" aria-hidden="true">
      @if (choice().kind === 'user') {
        <quader-avatar class="avatar" [seed]="choice().id || choice().ref" [imageUrl]="choice().avatarUrl" />
      } @else {
        <span class="material-icons">{{ icon() }}</span>
      }
    </span>
    <span class="who">
      <span class="primary" translate="no" [attr.title]="primary()">{{ primary() }}</span>
      <span class="secondary" [class.visually-hidden]="compact()" [attr.translate]="choice().kind === 'user' ? 'no' : null">{{ secondary() }}</span>
    </span>
  `,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: var(--quader-space-3);
      min-inline-size: 0;
      max-inline-size: 100%;
      vertical-align: top;
    }
    .mark {
      flex: none;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      inline-size: 2rem;
      block-size: 2rem;
      overflow: hidden;
      border-radius: 50%;
      background: var(--quader-badge-neutral-bg);
      color: var(--quader-badge-neutral-fg);
    }
    .mark .material-icons {
      font-size: 1.25rem;
    }
    .avatar {
      inline-size: 100%;
      block-size: 100%;
    }
    .who {
      display: flex;
      flex-direction: column;
      min-inline-size: 0;
    }
    /* A name of any length breaks within the row rather than widen it (R-UI-215: no sideways scroll at 390 px). */
    .primary {
      overflow-wrap: anywhere;
    }
    .secondary {
      color: var(--quader-text-muted);
      font: var(--quader-type-body-small);
      overflow-wrap: anywhere;
    }
    :host(.compact) {
      gap: var(--quader-space-1);
    }
    :host(.compact) .mark {
      inline-size: 1rem;
      block-size: 1rem;
    }
    :host(.compact) .mark .material-icons {
      font-size: 0.875rem;
    }
  `,
})
export class PrincipalLine {
  readonly choice = input.required<PrincipalChoice>();
  /** One line at the text's size, for a list inside a sentence (a reservation's owners). */
  readonly compact = input(false);

  protected readonly icon = computed(() => principalIcon(this.choice()));
  protected readonly primary = computed(() => principalPrimary(this.choice()));
  protected readonly secondary = computed(() => principalSecondary(this.choice()));
}
