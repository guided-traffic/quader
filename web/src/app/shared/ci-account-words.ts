/**
 * The words of a connected account at a CI provider (R-UI-280), shared by the user's own page and an administrator's view of a user:
 * the provider's name, what Quader may do there, how the account was connected, and where the provider lets the user create a token or
 * end the authorization. The kinds are the four of R-CI-037; a provider's name is a product name and is not translated.
 */
export type CiProviderKindName = 'github' | 'gitlab' | 'bitbucket' | 'forgejo';

export function providerName(kind: string | null | undefined): string {
  switch (kind) {
    case 'github':
      return 'GitHub';
    case 'gitlab':
      return 'GitLab';
    case 'bitbucket':
      return 'Bitbucket';
    case 'forgejo':
      return 'Forgejo';
  }
  return kind ?? '';
}

/** The provider's host, as users know it: the web address without its scheme. */
export function providerHost(webUrl: string | null | undefined): string {
  if (!webUrl) return '';
  try {
    return new URL(webUrl).host;
  } catch {
    return webUrl;
  }
}

/** The public host of a kind: a connection there needs no address beside the provider's name (codeberg.org is Forgejo's). */
function publicHost(kind: string | null | undefined): string {
  switch (kind) {
    case 'github':
      return 'github.com';
    case 'gitlab':
      return 'gitlab.com';
    case 'bitbucket':
      return 'bitbucket.org';
    case 'forgejo':
      return 'codeberg.org';
  }
  return '';
}

/**
 * How a connection is named on the screens: the provider's name, and its host only where the host says what the name does not (a
 * self-hosted GitLab, a GitHub Enterprise Server); Forgejo at its public host is Codeberg.
 */
export function providerLabel(kind: string | null | undefined, webUrl: string | null | undefined): { name: string; host: string | null } {
  const host = providerHost(webUrl);
  if (host !== '' && host === publicHost(kind)) return { name: kind === 'forgejo' ? 'Codeberg' : providerName(kind), host: null };
  return { name: providerName(kind), host: host === '' ? null : host };
}

/** What Quader may do with the account, in words (the scopes are fixed per kind, R-CI-037). */
export function providerMay(kind: string | null | undefined): string {
  switch (kind) {
    case 'github':
      return $localize`:@@ci-accounts.may.github:Read repositories, branches and workflows`;
    case 'gitlab':
      return $localize`:@@ci-accounts.may.gitlab:Read groups, projects and branches`;
    case 'bitbucket':
      return $localize`:@@ci-accounts.may.bitbucket:Read workspaces, repositories and pipelines`;
  }
  return $localize`:@@ci-accounts.may.token:What the token you pasted allows`;
}

/** How the account was connected; `own` says it to the user who connected it, otherwise to an administrator. */
export function howConnected(how: string, own = true): string {
  if (how === 'app') return $localize`:@@ci-accounts.how.app:Authorized app`;
  return own ? $localize`:@@ci-accounts.how.token:Token you pasted` : $localize`:@@ci-accounts.how.token-admin:Pasted token`;
}

/** Where the user creates a token with read access at the provider, the scopes filled in where the provider takes them. */
export function tokenPage(kind: string, webUrl: string): string {
  const base = webUrl.replace(/\/$/, '');
  switch (kind) {
    case 'github':
      return `${base}/settings/personal-access-tokens/new`;
    case 'gitlab':
      return `${base}/-/user_settings/personal_access_tokens?name=Quader&scopes=read_api`;
    case 'bitbucket':
      return 'https://id.atlassian.com/manage-profile/security/api-tokens';
  }
  return `${base}/user/settings/applications`;
}
