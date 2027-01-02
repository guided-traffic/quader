/**
 * What a page of the Bastion's web interface lacks for now (bastion.md Q-BAS-182335). No server sends these codes: the Bastion's own
 * reads set them where its catalogue names what it could not be given (web/src/bastion/data/package-state.ts), so that a view shows the
 * sentence and reads again by itself (R-UI-216).
 */
export type MissingForNow = 'package_withheld' | 'package_grades_unread' | 'version_findings_unread';

/** The sentence of a code above; null for every other one. */
export function describeMissingForNow(code: string | null): string | null {
  switch (code) {
    case 'package_withheld':
      return $localize`:@@problem.bastion.package-withheld:This package's page is not available at the moment. Downloads are not affected.`;
    case 'package_grades_unread':
      return $localize`:@@problem.bastion.package-grades-unread:The vulnerability grades cannot be shown at the moment.`;
    case 'version_findings_unread':
      return $localize`:@@problem.bastion.version-findings-unread:This version's vulnerabilities cannot be shown at the moment.`;
    default:
      return null;
  }
}
