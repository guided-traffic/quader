/** What names a picture: the screen, the tab or the state of its walk (null for the screen as it opens), the scheme and the width. */
export interface ShotName {
  readonly screen: string;
  readonly tab: string | null;
  readonly scheme: string;
  readonly width: number;
}

/**
 * The picture's file name. Two hyphens stand before the tab, which no screen's id and no tab's part hold (selection.spec.ts), so the tab
 * Details of `package-version-nuget` and the screen `package-version-nuget-details` have pictures of their own.
 */
export function shotName({ screen, tab, scheme, width }: ShotName): string {
  return `${screen}${tab ? `--${slug(tab)}` : ''}-${scheme}-${width}.png`;
}

function slug(text: string): string {
  return text
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .replace(/\(\d+\)|\d+$/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '');
}
