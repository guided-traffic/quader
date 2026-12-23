import { Component, computed, input } from '@angular/core';
import { isUpstreamProject } from '../../core/upstream-project';
import { shownPicture } from './own-picture';
import { VisibilityIcon, VisibilityLevel, levelName } from './visibility-icon';

/** The first letter of a project's display name, or of its key: the letter of the project's mark. */
export function letterOf(displayName: string | null | undefined, key: string): string {
  return ((displayName ?? '').trim().charAt(0) || key.charAt(0)).toUpperCase();
}

/**
 * A project's mark (Q-UI-424): its first letter on a stone of Quader's mark, which turns into the coloured stone under the pointer
 * or the keyboard's focus of its row; the one icon of a project wherever it stands, before its name
 * in every list of projects, in the search's suggestions, in the project switcher and wherever a row names its project. The
 * letter is drawn by the stylesheet (`::before`): as text it would be part of the name of the link around it, a letter the
 * visible name does not start with (axe `label-content-name-mismatch`). Decorative: the name stands beside it.
 *
 * The built-in project `upstream` carries an arrow pointing up where every other project carries its initial (the owner's
 * Q-UI-837): the icon font's `arrow_upward`, drawn the same way, in the letter's colour, on the same stone and with the same change.
 *
 * A project with an icon of its own (`imageUrl`, R-UI-051) shows it in the letter's place; where the letter's stone lights up, the
 * picture gets a ring in that colour. The mark takes the address and asks no one for it, so the Bastion's application, which shows no
 * pictures (R-UI-273), draws the same mark without it; the main installation's places read it by the key (`ProjectContext.pictureOf`).
 *
 * `size`: `small`, 20 px, beside a name of one line (a row's project, a suggestion); `medium`, 32 px, beside a name with a second
 * line (the first column of a list of projects, the switcher); `large`, 64 px, on the card that sets the icon.
 */
@Component({
  selector: 'quader-project-mark',
  template: `@if (picture.src(); as src) {<img loading="lazy" decoding="async" alt="" width="32" height="32" draggable="false" [src]="src" (error)="picture.failed()" />}`,
  host: {
    class: 'quader-project-mark',
    '[class.quader-picture]': 'picture.src() !== null',
    '[class.medium]': "size() === 'medium'",
    '[class.large]': "size() === 'large'",
    '[class.upstream]': 'upstream()',
    '[attr.data-letter]': 'upstream() || picture.src() ? null : letter()',
    'aria-hidden': 'true',
  },
})
export class ProjectMark {
  readonly key = input.required<string>();
  readonly name = input<string | null | undefined>(null);
  readonly size = input<'small' | 'medium' | 'large'>('small');
  /** The address of the project's own icon; null or absent for its letter. */
  readonly imageUrl = input<string | null | undefined>(null);

  protected readonly picture = shownPicture(this.imageUrl);
  protected readonly letter = computed(() => letterOf(this.name(), this.key()));
  protected readonly upstream = computed(() => isUpstreamProject(this.key()));
}

/**
 * A project's level in a list (R-UI-054): its icon and its name; for the built-in project `upstream` the en dash, heard as "Each
 * registry has its own visibility" (Q-UI-844). That project is stored public, which admits nobody (R-AUTHZ-041): each of its
 * registries has a level of its own, so a level of the project would say something false.
 */
@Component({
  selector: 'quader-project-level',
  imports: [VisibilityIcon],
  template: `@if (builtIn()) {<span aria-hidden="true" [attr.title]="ownLevels">–</span><span class="visually-hidden">{{ ownLevels }}</span>} @else {<quader-visibility-icon [level]="level()" subject="project" />{{ name() }}}`,
  host: { class: 'quader-project-level' },
})
export class ProjectLevel {
  readonly key = input.required<string>();
  readonly level = input.required<VisibilityLevel>();

  protected readonly builtIn = computed(() => isUpstreamProject(this.key()));
  protected readonly name = computed(() => levelName(this.level()));
  protected readonly ownLevels = $localize`:@@projects.level.built-in:Each registry has its own visibility.`;
}
