import { Component, computed, input } from '@angular/core';
import { Schema } from '../../api/types';
import { isUpstreamProject } from '../../core/upstream-project';
import { Tooltip } from './tooltip';

/*
 * A visibility level's name, icon and short meaning, apart from the level controls of visibility-level.ts: the lists and headers
 * show the icon, and the controls' long sentences load with the pages that choose a level, not with every page that lists one.
 */

/** A visibility level (R-AUTHZ-033), from the most restrictive. */
export type VisibilityLevel = Schema<'VisibilityLevel'>;

/** What a shown level is the level of: a project, a repository, or a well-known registry of the project `upstream` (Q-UI-2268). */
export type VisibilityIconSubject = 'project' | 'repository' | 'upstream';

/** The icon of each level, the ones the owner's GitLab uses: a lock, a shield, a globe (Q-UI-230). */
export const VISIBILITY_ICONS: Readonly<Record<VisibilityLevel, string>> = { private: 'lock', internal: 'shield', public: 'public' };

/** The name of a level as the UI writes it. */
export function levelName(level: VisibilityLevel): string {
  switch (level) {
    case 'private':
      return $localize`:@@visibility.private:Private`;
    case 'internal':
      return $localize`:@@visibility.internal:Internal`;
    case 'public':
      return $localize`:@@visibility.public:Public`;
  }
}

/**
 * The level's name and, in one short sentence, what it means for its subject (Q-UI-2268): the tooltip of the level's icon. The
 * sentences of the level controls (Q-UI-228) shortened to who reads: a project's level decides who finds the project (its content is
 * each repository's own level), a repository's who reads it, and a well-known registry has no members, so its private level admits
 * administrators and the principals a global policy names (R-AUTHZ-041).
 */
export function levelMeaning(level: VisibilityLevel, subject: VisibilityIconSubject): string {
  if (subject === 'project') {
    switch (level) {
      case 'private':
        return $localize`:@@visibility.meaning.project.private:Private — only its members and the principals a policy names can find it.`;
      case 'internal':
        return $localize`:@@visibility.meaning.project.internal:Internal — everyone signed in can find it; external users only as members or through a policy.`;
      case 'public':
        return $localize`:@@visibility.meaning.project.public:Public — anyone can find it, also without signing in.`;
    }
  }
  switch (level) {
    case 'private':
      return subject === 'upstream'
        ? $localize`:@@visibility.meaning.upstream.private:Private — only administrators and the principals a global policy names can read it.`
        : $localize`:@@visibility.meaning.repository.private:Private — only members of the project and the principals a policy names can read it.`;
    case 'internal':
      return $localize`:@@visibility.meaning.repository.internal:Internal — everyone signed in can read it; external users only as members or through a policy.`;
    case 'public':
      return $localize`:@@visibility.meaning.repository.public:Public — anyone can read it, also without signing in.`;
  }
}

/**
 * The level's icon before the name of a project or a repository (Q-UI-230). Its tooltip is the level's name and what it means for
 * the thing shown (Q-UI-2268, `levelMeaning`); the name is its accessible label, and the tooltip its description, so a screen reader
 * says the meaning too. `subject` is what the level is of, a repository by default; `project`, the key of a repository's project,
 * turns a repository of the project `upstream` into a well-known registry. Rendered inline, so it sits in front of the name in a list
 * cell or a header.
 */
@Component({
  selector: 'quader-visibility-icon',
  imports: [Tooltip],
  template: `<span class="material-icons inline" role="img" [attr.aria-label]="name()" [quaderTooltip]="meaning()">{{ icon() }}</span>`,
})
export class VisibilityIcon {
  readonly level = input.required<VisibilityLevel>();
  /** What the level is of. */
  readonly subject = input<VisibilityIconSubject>('repository');
  /** The key of the repository's project, where it is known: the project `upstream` holds the well-known registries. */
  readonly project = input<string | null | undefined>(null);
  protected readonly name = computed(() => levelName(this.level()));
  protected readonly meaning = computed(() => {
    const subject = this.subject() === 'repository' && isUpstreamProject(this.project()) ? 'upstream' : this.subject();
    return levelMeaning(this.level(), subject);
  });
  protected readonly icon = computed(() => VISIBILITY_ICONS[this.level()]);
}
