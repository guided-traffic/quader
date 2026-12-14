import { Routes } from '@angular/router';
import { adminHomeGuard, authGuard, capabilityGuard, homeGuard, signedInGuard } from './core/auth-guard';
import { legalBare, legalPageGuard } from './core/legal-guard';
import { CrumbSpec } from './core/breadcrumbs';

/** The breadcrumb step of a screen area whose routes are loaded lazily and have no title of their own. */
const wrapper = (label: string): { crumbs: CrumbSpec[] } => ({ crumbs: [{ label, link: true }] });

/** The named areas of the breadcrumb trail (R-UI-002); they are names, not pages. */
const area = {
  admin: { label: $localize`:@@nav.context.admin:Admin area`, link: false },
  securityAudit: { label: $localize`:@@nav.section.security-audit:Security audit`, link: false },
  userSettings: { label: $localize`:@@nav.context.user-settings:User settings`, link: false },
} satisfies Record<string, CrumbSpec>;

/**
 * The route map of R-UI-003. Every area is lazy (R-ARCH-004); no route leads to a placeholder.
 * `/login` and `/logged-out` need no session and stand alone, without the shell (`data.bare`, Q-UI-125).
 * Everything else sits behind `authGuard`, which only shapes navigation: the API decides (R-UI-005).
 */
export const routes: Routes = [
  {
    path: 'login',
    title: $localize`:@@route.login.title:Sign in`,
    // Without a session nothing of the shell can be used: the screen stands alone (Q-UI-125).
    data: { bare: true },
    // >>> M1 ui-b
    loadComponent: () => import('./features/login/login').then((m) => m.Login),
    // <<< M1 ui-b
  },
  {
    // The registration of the local administrator's security key (R-AUTH-048): public, the way back with every key lost.
    path: 'login/security-key',
    title: $localize`:@@route.security-key.title:Register a security key`,
    data: { bare: true },
    loadComponent: () => import('./features/login/security-key-register').then((m) => m.SecurityKeyRegister),
  },
  {
    // The post-logout redirect URI registered at the identity provider (R-UI-004): a contract.
    path: 'logged-out',
    title: $localize`:@@route.logged-out.title:Signed out`,
    data: { bare: true },
    // >>> M1 ui-b
    loadComponent: () => import('./features/login/logged-out').then((m) => m.LoggedOut),
    // <<< M1 ui-b
  },
  // The imprint and the privacy notice (R-UI-225): reachable without a session, so outside authGuard; in the shell for a caller who runs
  // the application and alone for everyone else (the resolved `bare`, Q-UI-1421); Page not found while no language has a text.
  {
    path: 'legal/imprint',
    title: $localize`:@@legal.imprint:Imprint`,
    canActivate: [legalPageGuard('imprint')],
    resolve: { bare: legalBare },
    data: { legal: 'imprint' },
    loadComponent: () => import('./features/legal/legal-page').then((m) => m.LegalPage),
  },
  {
    path: 'legal/privacy',
    title: $localize`:@@legal.privacy:Privacy notice`,
    canActivate: [legalPageGuard('privacy')],
    resolve: { bare: legalBare },
    data: { legal: 'privacy' },
    loadComponent: () => import('./features/legal/legal-page').then((m) => m.LegalPage),
  },
  {
    path: '',
    canActivate: [authGuard],
    children: [
      // The start page: a caller with exactly one project starts in it, everyone else on the list (Q-UI-129).
      { path: '', pathMatch: 'full', canActivate: [homeGuard], children: [] },
      {
        path: 'projects',
        data: wrapper($localize`:@@route.projects.title:Projects`),
        loadChildren: () =>
          import('./features/projects/project-context.routes').then((m) => m.PROJECT_CONTEXT_ROUTES),
      },
      // The repositories the caller can see in every project, under Your work (R-UI-020, Q-UI-1040): the list across projects is
      // the main area's, since everyone looks for a repository there; an administrator sees every one.
      {
        path: 'repositories',
        data: wrapper($localize`:@@route.repositories.title:Repositories`),
        loadChildren: () =>
          import('./features/repositories/repositories.routes').then((m) => m.REPOSITORIES_ROUTES),
      },
      // The page of a name across every project (R-UI-220): where a hit of the search, which crosses projects, leads its namespace.
      {
        path: 'namespaces',
        loadChildren: () => import('./features/packages/packages.routes').then((m) => m.NAMESPACE_ROUTES),
      },
      // The results page of the top bar's search: a page of the main area, never of the admin area (R-UI-098, R-UI-099).
      {
        path: 'search',
        title: $localize`:@@search.results.heading:Search`,
        data: wrapper($localize`:@@search.results.heading:Search`),
        loadComponent: () => import('./features/search/search-results').then((m) => m.SearchResults),
      },
      // The CI mappings an administrator delegated to the caller (R-CI-023, Q-UI-1860): a page of the main area, since a delegate has
      // no admin area; the API admits the delegate on its delegation's tier alone.
      {
        path: 'ci',
        data: { ...wrapper($localize`:@@nav.ci-delegations:CI mappings`), sessionOnly: true },
        loadChildren: () => import('./features/ci/ci.routes').then((m) => m.DELEGATE_CI_ROUTES),
      },
      {
        path: 'guides',
        data: {
          crumbs: [{ label: $localize`:@@nav.guides:Guides`, link: true }] satisfies CrumbSpec[],
        },
        loadChildren: () => import('./features/guides/guides.routes').then((m) => m.GUIDES_ROUTES),
      },
      // The approval pages of the command-line login (R-UI-004, R-AUTH-034, R-AUTH-036): npm's `loginUrl` and the device grant's
      // `verification_uri`. Their decision mints a token of the person in the browser, so a visitor signs in first (Q-UI-1792).
      {
        path: 'cli-login/:publicId',
        title: $localize`:@@route.cli-login.title:Approve command-line login`,
        canActivate: [signedInGuard],
        data: { sessionOnly: true },
        loadComponent: () => import('./features/cli-login/cli-login').then((m) => m.CliLoginPage),
      },
      {
        path: 'device',
        title: $localize`:@@route.device.title:Sign in a command-line tool`,
        canActivate: [signedInGuard],
        data: { sessionOnly: true },
        loadComponent: () => import('./features/cli-login/device-code').then((m) => m.DeviceCodePage),
      },
      // >>> T-9 security dashboard
      // The auditor's pages in the main area, under the side bar's Security audit (R-UI-158, Q-UI-620, R-UI-168): each guards itself by
      // the capability of its entry, the findings' content:metadata-read and the audit log's audit:read (R-UI-037).
      {
        path: 'security',
        data: { crumbs: [area.securityAudit] satisfies CrumbSpec[], sessionOnly: true },
        loadChildren: () => import('./features/vulnerabilities/security.routes').then((m) => m.SECURITY_ROUTES),
      },
      // <<< T-9 security dashboard
      // The user settings area behind the user menu's Settings (the owner, 2026-12-03): a side bar of its own, a page per category.
      {
        path: 'user-settings',
        data: { crumbs: [area.userSettings] satisfies CrumbSpec[], sessionOnly: true },
        loadChildren: () => import('./features/profile/user-settings.routes').then((m) => m.USER_SETTINGS_ROUTES),
      },
      {
        path: 'admin',
        data: { crumbs: [area.admin] satisfies CrumbSpec[], sessionOnly: true },
        children: [
          // The admin area starts at the dashboard (Q-OPS-175), else at the first entry of its side bar the caller may use (Q-UI-1043).
          { path: '', pathMatch: 'full', canActivate: [adminHomeGuard], children: [] },
          {
            path: 'dashboard',
            title: $localize`:@@route.dashboard.title:Dashboard`,
            loadComponent: () => import('./features/system/dashboard').then((m) => m.Dashboard),
          },
          // The well-known repositories of the built-in project `upstream` (R-UI-187, R-UI-188).
          {
            path: 'upstream',
            data: wrapper($localize`:@@wellknown.heading:Upstream registries`),
            loadChildren: () => import('./features/upstream/upstream.routes').then((m) => m.UPSTREAM_ROUTES),
          },
          {
            path: 'users',
            data: wrapper($localize`:@@route.users.title:Users`),
            loadChildren: () => import('./features/users/users.routes').then((m) => m.USERS_ROUTES),
          },
          {
            path: 'groups',
            data: wrapper($localize`:@@route.groups.title:Groups`),
            loadChildren: () => import('./features/groups/groups.routes').then((m) => m.GROUPS_ROUTES),
          },
          {
            path: 'service-accounts',
            data: wrapper($localize`:@@route.service-accounts.title:Service accounts`),
            loadChildren: () =>
              import('./features/service-accounts/service-accounts.routes').then(
                (m) => m.SERVICE_ACCOUNTS_ROUTES,
              ),
          },
          {
            path: 'permissions',
            data: wrapper($localize`:@@route.permissions.title:Permission policies`),
            loadChildren: () =>
              import('./features/permissions/permissions.routes').then((m) => m.PERMISSIONS_ROUTES),
          },
          {
            path: 'roles',
            data: wrapper($localize`:@@route.roles.title:System roles`),
            loadChildren: () => import('./features/roles/roles.routes').then((m) => m.ROLES_ROUTES),
          },
          {
            path: 'tokens',
            data: wrapper($localize`:@@route.tokens.title:Tokens`),
            loadChildren: () => import('./features/tokens/tokens.routes').then((m) => m.TOKENS_ROUTES),
          },
          // >>> W-26 limits
          // The download limits and the usage overview (R-UI-177, R-UI-183, Q-UI-730); the usage routes guard themselves, because a
          // caller without usage:read is sent to its own usage (R-UI-185).
          {
            path: 'usage',
            data: wrapper($localize`:@@usage.heading:Usage`),
            loadChildren: () => import('./features/usage/usage.routes').then((m) => m.USAGE_ROUTES),
          },
          {
            path: 'limits',
            canActivate: [capabilityGuard('limits:read')],
            data: wrapper($localize`:@@limits.heading:Download limits`),
            loadChildren: () => import('./features/limits/limits.routes').then((m) => m.LIMITS_ROUTES),
          },
          // <<< W-26 limits
          // >>> M4 ci
          {
            path: 'ci',
            data: wrapper($localize`:@@route.ci.title:CI identity`),
            loadChildren: () => import('./features/ci/ci.routes').then((m) => m.CI_ROUTES),
          },
          // <<< M4 ci
          // >>> M5b bastion
          {
            path: 'bastions',
            data: wrapper($localize`:@@route.bastions.title:Bastions`),
            loadChildren: () => import('./features/bastions/bastions.routes').then((m) => m.BASTIONS_ROUTES),
          },
          // <<< M5b bastion
          {
            path: 'endpoints',
            data: wrapper($localize`:@@route.endpoints.title:Endpoints`),
            loadChildren: () =>
              import('./features/endpoints/endpoints.routes').then((m) => m.ENDPOINTS_ROUTES),
          },
          {
            path: 'audit',
            data: wrapper($localize`:@@route.audit.title:Audit log`),
            loadChildren: () => import('./features/audit/audit.routes').then((m) => m.AUDIT_ROUTES),
          },
          // >>> M4b vulnerabilities
          {
            path: 'advisory-sources',
            title: $localize`:@@route.vulnerabilities.sources.title:Advisory sources`,
            loadComponent: () => import('./features/vulnerabilities/vulnerability-sources').then((m) => m.SourcesPage),
          },
          // <<< M4b vulnerabilities
          {
            path: 'system',
            data: wrapper($localize`:@@route.system.title:System status`),
            loadChildren: () => import('./features/system/system.routes').then((m) => m.SYSTEM_ROUTES),
          },
          {
            // The instance-wide cleanup rules and every run (storage.md R-STOR-037; the system role admin).
            path: 'cleanup',
            data: wrapper($localize`:@@route.cleanup.admin.title:Cleanup rules`),
            loadChildren: () => import('./features/cleanup/cleanup.routes').then((m) => m.ADMIN_CLEANUP_ROUTES),
          },
          {
            // Every repository's trash can, for the system administrator (R-UI-014, Q-UI-516), with Empty trash can.
            path: 'trash',
            title: $localize`:@@route.trash.admin.title:Trash can`,
            loadComponent: () => import('./features/repositories/trash/admin-trash').then((m) => m.AdminTrash),
          },
          {
            path: 'settings',
            data: wrapper($localize`:@@nav.settings:Settings`),
            loadChildren: () =>
              import('./features/settings/settings.routes').then((m) => m.SETTINGS_ROUTES),
          },
        ],
      },
    ],
  },
  {
    path: '**',
    title: $localize`:@@route.notfound.title:Page not found`,
    loadComponent: () => import('./features/not-found/not-found').then((m) => m.NotFound),
  },
];
