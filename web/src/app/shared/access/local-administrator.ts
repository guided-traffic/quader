/**
 * The local administrator (R-AUTH-014): the administrator who does not sign in through OIDC, the one account of origin `system`.
 * Its stored display name is the product's English name for it; a screen shows the name in its own language instead, wherever a
 * person reads it (the user list and page, the own profile, the person search, the audit log's actor).
 */
export const localAdministratorName = (): string => $localize`:@@user.origin.system:Local administrator`;

/** The name a screen shows for a user: the translated name of the local administrator, else the display name or the username. */
export function shownUserName(u: { readonly origin?: string | null; readonly displayName?: string | null; readonly username: string }): string {
  return u.origin === 'system' ? localAdministratorName() : u.displayName || u.username;
}
