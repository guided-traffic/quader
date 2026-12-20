/**
 * The themes (R-UI-293), in the order the screens offer them: a theme is the colours, every form is the same in both. Both applications
 * read them: the main application's `ThemeStore`, and the Bastion's state, which names the installation's theme (bastion.md R-BAS-128).
 */
export const THEMES = ['cold', 'warm'] as const;
export type UiTheme = (typeof THEMES)[number];
/** The installation's theme while neither the configuration nor an administrator set one (R-UI-294). */
export const FACTORY_THEME: UiTheme = 'warm';

/** The API types a theme as a string; only the known values are taken. */
export function asTheme(value: string | null | undefined): UiTheme | null {
  return value === 'cold' || value === 'warm' ? value : null;
}
