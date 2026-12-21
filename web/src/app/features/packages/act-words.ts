/*
 * The words of a version's acts in the menu of its head (api-and-ui.md R-API-085, Q-UI-1301, Q-UI-2016, Q-UI-2424): an act is named as
 * the format's own client and registry name it, so the menu, its dialog and the mark (`deprecatedWord`, `yankedWord`) say one word.
 */

/** The menu's words of one act: to set it, to change it, and to take it back. */
export interface ActWords {
  readonly set: string;
  readonly change: string;
  readonly undo: string;
}

/**
 * The deprecation's acts: Composer abandons a package (formats/composer.md R-COMPOSER-012), pub discontinues one, whose replacement is
 * all there is to change (formats/pub.md R-PUB-012); Ansible Galaxy deprecates a collection, every other format a version.
 */
export function deprecationActs(format: string): ActWords {
  switch (format) {
    case 'composer':
      return {
        set: $localize`:@@pkg.acts.abandon:Mark as abandoned`,
        change: $localize`:@@pkg.acts.change-abandoned:Change abandonment`,
        undo: $localize`:@@pkg.acts.undo-abandoned:Undo abandonment`,
      };
    case 'pub':
      return {
        set: $localize`:@@pkg.acts.discontinue:Mark as discontinued`,
        change: $localize`:@@pkg.acts.change-discontinued:Change replacement`,
        undo: $localize`:@@pkg.acts.undo-discontinued:Undo discontinuation`,
      };
    default:
      return {
        set:
          format === 'ansible'
            ? $localize`:@@pkg.acts.deprecate-collection:Deprecate collection`
            : $localize`:@@pkg.acts.deprecate-version:Deprecate version`,
        change: $localize`:@@pkg.acts.change-deprecation:Change deprecation`,
        undo: $localize`:@@pkg.acts.undo-deprecation:Undo deprecation`,
      };
  }
}

/** The yank's acts: pub retracts a version (formats/pub.md R-PUB-012), Hex retires it (formats/hex.md R-HEX-014), every other format yanks it. */
export function yankActs(format: string): ActWords {
  const change = $localize`:@@pkg.acts.change-yank:Change reason`;
  switch (format) {
    case 'pub':
      return { set: $localize`:@@pkg.acts.retract-version:Retract version`, change, undo: $localize`:@@pkg.acts.undo-retraction:Undo retraction` };
    case 'hex':
      return { set: $localize`:@@pkg.acts.retire-version:Retire version`, change, undo: $localize`:@@pkg.acts.undo-retirement:Undo retirement` };
    default:
      return { set: $localize`:@@pkg.acts.yank-version:Yank version`, change, undo: $localize`:@@pkg.acts.undo-yank:Undo yank` };
  }
}
