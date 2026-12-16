import { Injectable, computed, effect, inject, untracked } from '@angular/core';
import { CiAccountsOffer } from './ci-accounts-offer';
import { OllamaKeysOffer } from './ollama-keys-offer';
import { MalwareSwitchStore } from './malware-switch';
import { ProjectContext, projectKeyOf } from './project-context';
import { SessionStore } from './session-store';
import { isUpstreamProject } from './upstream-project';

/**
 * The capability that opens the security dashboard (R-UI-158, Q-AUTHZ-295): read on the metadata of every repository, which is
 * what makes the findings API answer for every project (R-VULN-019). `admin` and `auditor` hold it.
 */
export const SECURITY_DASHBOARD_CAPABILITY = 'content:metadata-read';

/** What reads the audit log (R-OPS-017): its entry in the admin area and under Security audit (R-UI-037, R-UI-168). */
export const AUDIT_CAPABILITY = 'audit:read';

export interface NavItem {
  readonly route: string;
  readonly label: string;
  /** Icon font ligature (Q-UI-1); decorative, the label is the name. */
  readonly icon: string;
  /** Capability from `authz/me` that shows the entry (R-UI-002); none means always shown. */
  readonly capability?: string;
  /**
   * A feature of the installation the entry needs: `malware`, shown while the malware scanning is on (Q-UI-870); `ci-accounts`, shown
   * while the server offers the caller **Connected accounts** (R-UI-280); `ci-delegations`, shown while the caller is the delegate of a
   * delegation of CI mappings (`authz/me` `ciDelegations`, R-CI-023).
   */
  readonly feature?: 'malware' | 'ci-accounts' | 'ci-delegations' | 'ollama-keys';
  /** A system role the entry needs besides its capability: the instance-wide cleanup rules are the role `admin`'s (R-STOR-037). */
  readonly role?: 'admin';
}

/** A section of the sidebar with nested entries that can be folded. */
export interface NavGroup {
  readonly id: string;
  readonly label: string;
  readonly icon: string;
  readonly items: readonly NavItem[];
}

export type NavEntry = ({ readonly kind: 'item' } & NavItem) | ({ readonly kind: 'group' } & NavGroup);

/**
 * A titled block of a side bar (R-UI-168, Q-UI-663): its context title and the entries under it. The title names the block for
 * assistive technology (`aria-labelledby="nav-<id>"`). The project's side bar has one block, whose title is the project switcher.
 */
export interface NavSection {
  readonly id: string;
  /** The context title of the block. */
  readonly label: string;
  readonly entries: readonly NavEntry[];
}

export interface NavArea {
  readonly id: 'home' | 'project' | 'admin' | 'user-settings';
  /** The titled blocks of the side bar in their order; a block without an entry for the caller is left out. */
  readonly sections: readonly NavSection[];
}

/** The start of the user settings area (the owner, 2026-12-03): the user menu's **Settings** opens it. */
export const USER_SETTINGS_HOME = '/user-settings/profile';

/** The block of the home side bar that the shell ends with the folding group **Recently opened** (R-UI-167). */
export const YOUR_WORK_SECTION = 'your-work';

/** Every entry of an area, its blocks one after the other. */
export function areaEntries(area: NavArea | null): readonly NavEntry[] {
  return area ? area.sections.flatMap((s) => s.entries) : [];
}

/** Every item of an area, a folding group's items in its place. */
export function areaItems(area: NavArea | null): readonly NavItem[] {
  return areaEntries(area).flatMap((e) => (e.kind === 'group' ? e.items : [e]));
}

/**
 * The information architecture of R-UI-002 (Q-UI-68, Q-UI-127, Q-UI-129): four sidebars. The **home** sidebar belongs to
 * every screen outside a project, the user settings and the admin area (the start page of your projects, the guides, the
 * security dashboard); the **project** sidebar belongs to `/projects/<key>/…` and is built for that key (see
 * {@link projectEntries}); the **user settings** sidebar belongs to `/user-settings/…` behind the user menu's Settings; the
 * **admin** sidebar belongs to `/admin/…` behind the top bar's Admin button. The home sidebar has two
 * titled blocks (R-UI-168): **Your work** with Projects, Repositories (of every project, Q-UI-1040) and Guides, which the shell ends
 * with the folding group **Recently opened** (R-UI-167), and **Security audit** with Security dashboard for the instance's auditors
 * and administrators (R-UI-158). In the admin area, single entries (dashboard, upstream registries, endpoints, Bastions) and folding
 * groups (identity, access, system, settings); projects and repositories are the main area's, for everyone (the owner's T-25,
 * Q-UI-1040). Only the screens that exist
 * in the current milestone are listed; the capabilities are those of R-AUTHZ-010. The router and the API decide access, this only
 * hides entries (R-UI-005).
 */
export const NAV_AREAS: readonly NavArea[] = [
  {
    id: 'home',
    sections: [
      {
        id: YOUR_WORK_SECTION,
        label: $localize`:@@nav.context.home:Your work`,
        entries: [
          { kind: 'item', route: '/projects', icon: 'folder_shared', label: $localize`:@@nav.projects:Projects` },
          // The repositories the caller can see, of every project (R-UI-020, Q-UI-1040).
          { kind: 'item', route: '/repositories', icon: 'inventory_2', label: $localize`:@@nav.repositories:Repositories` },
          { kind: 'item', route: '/guides', icon: 'menu_book', label: $localize`:@@nav.guides:Guides` },
          // The CI mappings an administrator delegated to the caller or one of its groups (R-CI-023, Q-UI-1860): the delegate is no
          // administrator and has no admin area, so its mappings are a page of its work.
          { kind: 'item', route: '/ci', icon: 'rocket_launch', label: $localize`:@@nav.ci-delegations:CI mappings`, feature: 'ci-delegations' },
        ],
      },
      // The auditor's pages, not the administrator's (R-UI-158, Q-UI-620): a second context title, shown to whoever reads the
      // findings of every project. The owner's word of 2026-11-23 (Q-UI-1005): the malware finds and the signatures are entries of their
      // own, no longer views of the dashboard; whoever saw the views sees the entries.
      {
        id: 'security-audit',
        label: $localize`:@@nav.section.security-audit:Security audit`,
        entries: [
          {
            kind: 'item',
            route: '/security',
            icon: 'security',
            label: $localize`:@@nav.security-dashboard:Security dashboard`,
            capability: SECURITY_DASHBOARD_CAPABILITY,
          },
          {
            kind: 'item',
            route: '/security/malware',
            icon: 'bug_report',
            label: $localize`:@@nav.security-malware:Malware`,
            capability: SECURITY_DASHBOARD_CAPABILITY,
          },
          {
            kind: 'item',
            route: '/security/signatures',
            icon: 'verified',
            label: $localize`:@@nav.security-signatures:Signatures`,
            capability: SECURITY_DASHBOARD_CAPABILITY,
          },
          // The audit log, the admin area's screen under a second entry, for whoever reads it (the owner's word of 2026-12-04, R-UI-037).
          { kind: 'item', route: '/security/audit', icon: 'history', label: $localize`:@@nav.audit:Audit log`, capability: AUDIT_CAPABILITY },
        ],
      },
    ],
  },
  // The user settings area (the owner, 2026-12-03): the user menu's **Settings** leads into it, and its side bar replaces the main one
  // while one of its pages is open, as the admin area's does; one page per category, in the order of the reference's user settings.
  {
    id: 'user-settings',
    sections: [
      {
        id: 'user-settings',
        label: $localize`:@@nav.context.user-settings:User settings`,
        entries: [
          { kind: 'item', route: USER_SETTINGS_HOME, icon: 'person', label: $localize`:@@nav.user-settings.profile:Profile` },
          { kind: 'item', route: '/user-settings/tokens', icon: 'key', label: $localize`:@@nav.user-settings.tokens:Personal tokens` },
          // Below Personal tokens, where Ollama is used (R-UI-284, Q-UI-1981): the public keys of the Ollama servers that sign in as the user.
          {
            kind: 'item',
            route: '/user-settings/ollama-keys',
            icon: 'vpn_key',
            label: $localize`:@@nav.user-settings.ollama-keys:Ollama keys`,
            feature: 'ollama-keys',
          },
          { kind: 'item', route: '/user-settings/preferences', icon: 'tune', label: $localize`:@@nav.user-settings.preferences:Preferences` },
          { kind: 'item', route: '/user-settings/sessions', icon: 'devices', label: $localize`:@@nav.user-settings.sessions:Sessions` },
          // After Sessions: the accounts at CI providers, sealed to a session (R-UI-280).
          {
            kind: 'item',
            route: '/user-settings/connected-accounts',
            icon: 'link',
            label: $localize`:@@nav.user-settings.connected-accounts:Connected accounts`,
            feature: 'ci-accounts',
          },
          { kind: 'item', route: '/user-settings/usage', icon: 'query_stats', label: $localize`:@@nav.user-settings.usage:Usage` },
        ],
      },
    ],
  },
  {
    id: 'admin',
    sections: [
      {
        id: 'admin',
        label: $localize`:@@nav.context.admin:Admin area`,
        entries: [
          { kind: 'item', route: '/admin/dashboard', icon: 'dashboard', label: $localize`:@@nav.dashboard:Dashboard`, capability: 'settings:read' },
          // The well-known repositories of the project `upstream`, switched on and off (R-UI-187).
          { kind: 'item', route: '/admin/upstream', icon: 'cloud_download', label: $localize`:@@nav.upstream:Upstream registries`, capability: 'repositories:read-config' },
          { kind: 'item', route: '/admin/endpoints', icon: 'router', label: $localize`:@@nav.endpoints:Endpoints`, capability: 'endpoints:read' },
          // >>> M5b bastion
          { kind: 'item', route: '/admin/bastions', icon: 'public', label: $localize`:@@nav.bastions:Bastions`, capability: 'endpoints:read' },
          // <<< M5b bastion
          {
            kind: 'group',
            id: 'identity',
            icon: 'groups',
            label: $localize`:@@nav.section.identity:Identity`,
            items: [
              { route: '/admin/users', icon: 'person', label: $localize`:@@nav.users:Users`, capability: 'identities:read' },
              { route: '/admin/groups', icon: 'group', label: $localize`:@@nav.groups:Groups`, capability: 'identities:read' },
              { route: '/admin/service-accounts', icon: 'smart_toy', label: $localize`:@@nav.service-accounts:Service accounts`, capability: 'identities:read' },
              { route: '/admin/tokens', icon: 'key', label: $localize`:@@nav.tokens:Tokens`, capability: 'tokens:read' },
              // >>> W-26 limits
              // After Tokens (Q-UI-730): who downloads what, and how much each caller may.
              { route: '/admin/usage', icon: 'query_stats', label: $localize`:@@nav.usage:Usage`, capability: 'usage:read' },
              { route: '/admin/limits', icon: 'data_usage', label: $localize`:@@nav.limits:Download limits`, capability: 'limits:read' },
              // <<< W-26 limits
              // >>> M4 ci
              { route: '/admin/ci', icon: 'rocket_launch', label: $localize`:@@nav.ci:CI identity`, capability: 'ci:read' },
              // Beside it, the pipelines whose CI token provisions the installation (R-CI-040, Q-UI-1911).
              { route: '/admin/ci/provisioning', icon: 'construction', label: $localize`:@@nav.ci-provisioning:Provisioning pipelines`, capability: 'ci:read' },
              // <<< M4 ci
            ],
          },
          {
            kind: 'group',
            id: 'access',
            icon: 'shield',
            label: $localize`:@@nav.section.access:Access`,
            items: [
              { route: '/admin/permissions', icon: 'policy', label: $localize`:@@nav.permissions:Permission policies`, capability: 'policies:read' },
              // Why a principal or a token can or cannot act on a coordinate (R-UI-028): beside the policies it explains.
              { route: '/admin/permissions/explain', icon: 'manage_search', label: $localize`:@@nav.explain:Explain access`, capability: 'policies:read' },
              { route: '/admin/roles', icon: 'admin_panel_settings', label: $localize`:@@nav.roles:System roles`, capability: 'roles:read' },
            ],
          },
          {
            kind: 'group',
            id: 'system',
            icon: 'dns',
            label: $localize`:@@nav.section.system:System`,
            items: [
              { route: '/admin/system', icon: 'speed', label: $localize`:@@nav.system:System status`, capability: 'settings:read' },
              { route: '/admin/audit', icon: 'history', label: $localize`:@@nav.audit:Audit log`, capability: AUDIT_CAPABILITY },
              // >>> M4b vulnerabilities
              { route: '/admin/advisory-sources', icon: 'rss_feed', label: $localize`:@@nav.advisory-sources:Advisory sources`, capability: 'settings:read' },
              // <<< M4b vulnerabilities
              // Every repository's deletions and Empty trash can (api-and-ui.md R-UI-014, Q-UI-516): what the installation holds, not a
              // setting; the system role admin's.
              { route: '/admin/trash', icon: 'delete', label: $localize`:@@nav.trash:Trash can`, capability: 'settings:read', role: 'admin' },
            ],
          },
          // One group for what the administrator configures at runtime, a page per topic (Q-UI-326).
          {
            kind: 'group',
            id: 'settings',
            icon: 'settings',
            label: $localize`:@@nav.section.settings:Settings`,
            items: [
              { route: '/admin/settings/general', icon: 'tune', label: $localize`:@@nav.settings.general:General`, capability: 'settings:read' },
              { route: '/admin/settings/auth', icon: 'lock', label: $localize`:@@nav.settings.auth:Authentication`, capability: 'settings:read' },
              // >>> malware
              // The third page of the group while the malware scanning is on (R-MAL-023, Q-UI-870).
              {
                route: '/admin/settings/malware',
                icon: 'gpp_maybe',
                label: $localize`:@@nav.settings.malware:Malware scanning`,
                capability: 'settings:read',
                feature: 'malware',
              },
              // <<< malware
              // Beside it, the image scanning's page (R-VULN-053, Q-VULN-298): shown to every holder of settings:read, also while the image
              // scanning is off, which the page says.
              {
                route: '/admin/settings/vulnerabilities',
                icon: 'radar',
                label: $localize`:@@nav.settings.vulnerabilities:Vulnerability scanning`,
                capability: 'settings:read',
              },
              // The next page of the group (R-SIG-036): every holder of settings:read reads it, the security settings' writers change it.
              { route: '/admin/settings/signatures', icon: 'verified', label: $localize`:@@nav.settings.signatures:Signatures`, capability: 'settings:read' },
              // >>> download-links
              // The fifth page of the group (R-UI-200, Q-UI-950): the storage settings, with the switch of the signed links.
              { route: '/admin/settings/storage', icon: 'cloud_download', label: $localize`:@@nav.settings.storage:Storage`, capability: 'settings:read' },
              // <<< download-links
              // After Storage (repositories-and-proxy.md R-REPO-037, Q-UI-2080): the named outbound proxies, read with settings:read.
              {
                route: '/admin/settings/outbound-proxies',
                icon: 'alt_route',
                label: $localize`:@@nav.settings.outbound-proxies:Outbound proxies`,
                capability: 'settings:read',
              },
              // Beside Outbound proxies (repositories-and-proxy.md R-REPO-034, Q-UI-2102): the client certificates for upstreams.
              {
                route: '/admin/settings/client-certificates',
                icon: 'badge',
                label: $localize`:@@nav.settings.client-certificates:Client certificates`,
                capability: 'settings:read',
              },
              // After Client certificates (agent.md R-AGENT-001): the assistant's model endpoint, read with settings:read.
              { route: '/admin/settings/assistant', icon: 'forum', label: $localize`:@@nav.settings.assistant:Assistant`, capability: 'settings:read' },
              // After Storage (storage.md R-STOR-021, Q-UI-1842): the property sets, read with repositories:read-config.
              {
                route: '/admin/settings/property-sets',
                icon: 'sell',
                label: $localize`:@@nav.settings.property-sets:Property sets`,
                capability: 'repositories:read-config',
              },
              // After Storage (storage.md R-STOR-037): the instance-wide cleanup rules and every run, the system role admin's.
              {
                route: '/admin/cleanup',
                icon: 'auto_delete',
                label: $localize`:@@nav.cleanup:Cleanup rules`,
                capability: 'settings:read',
                role: 'admin',
              },
            ],
          },
        ],
      },
    ],
  },
];

/**
 * The entries of the sidebar of project `key` (Q-UI-129, Q-UI-216: the repositories first). Repositories, packages, vulnerabilities and members are
 * for every caller who sees the project (the API decides what each shows); the policies, service accounts and CI
 * identity are for the capability holders and the project's Owners, as their endpoints are (R-AUTHZ-026), and the CI identity for its
 * Maintainers as well (R-CI-019, Q-CI-97); the settings
 * are read by every member and changed by the Owner and `projects:write`. A plain user of the project (R-UI-067: at most a reader,
 * no system role) gets the content alone; the project's members and settings are its About section on the repository list
 * (Q-UI-317), the read-only screens stay reachable by their address.
 */
export function projectEntries(key: string, session: SessionStore): readonly NavEntry[] {
  const at = (path: string): string => `/projects/${encodeURIComponent(key)}/${path}`;
  const manages = (capability: string): boolean => session.has(capability) || session.isOwnerOf(key);
  const plain = !session.isAdministrator() && (session.projectRole(key) ?? 'reader') === 'reader';
  // The built-in project `upstream` (R-UI-190, Q-UI-835): its content only. It has no members, policies, service accounts or CI
  // mappings, and its settings are the product's.
  const builtIn = isUpstreamProject(key);
  const access: NavItem[] = [
    ...(plain ? [] : [{ route: at('members'), icon: 'group', label: $localize`:@@nav.project.members:Members` }]),
    // A delegated manager of one of the project's policies reaches the policies it manages (R-AUTHZ-025).
    ...(manages('policies:read') || session.managesPolicy(key)
      ? [{ route: at('policies'), icon: 'policy', label: $localize`:@@nav.permissions:Permission policies` }]
      : []),
    ...(manages('identities:read')
      ? [{ route: at('service-accounts'), icon: 'smart_toy', label: $localize`:@@nav.service-accounts:Service accounts` }]
      : []),
    // >>> W-26 limits
    // The project's usage, after Service accounts, for its Owners and usage:read (R-UI-180).
    ...(manages('usage:read') ? [{ route: at('usage'), icon: 'query_stats', label: $localize`:@@nav.usage:Usage` }] : []),
    // <<< W-26 limits
    // >>> M4 ci
    // A Maintainer writes the project's CI mappings within its own rights (R-CI-019, Q-CI-97).
    ...(manages('ci:read') || session.projectRole(key) === 'maintainer'
      ? [{ route: at('ci'), icon: 'rocket_launch', label: $localize`:@@nav.ci:CI identity` }]
      : []),
    // <<< M4 ci
  ];
  return [
    { kind: 'item', route: at('repositories'), icon: 'inventory_2', label: $localize`:@@nav.repositories:Repositories` },
    // >>> M2 ui-packages
    { kind: 'item', route: at('packages'), icon: 'category', label: $localize`:@@nav.packages:Packages` },
    // <<< M2 ui-packages
    // >>> M4b vulnerabilities
    // The project's report needs a session: a visitor without one reads the open findings of a version on its page (R-UI-224).
    ...(session.state() === 'anonymous'
      ? []
      : [{ kind: 'item' as const, route: at('vulnerabilities'), icon: 'security', label: $localize`:@@nav.vulnerabilities:Vulnerabilities` }]),
    // <<< M4b vulnerabilities
    ...(builtIn
      ? []
      : [
          {
            kind: 'group' as const,
            id: 'project-access',
            icon: 'shield',
            label: $localize`:@@nav.section.project-access:Access`,
            items: access,
          },
        ]),
    ...(plain || builtIn
      ? []
      : [{ kind: 'item' as const, route: at('settings'), icon: 'settings', label: $localize`:@@nav.project.settings:Settings` }]),
  ];
}

/** The areas and entries the signed-in caller sees; empty groups, blocks and areas disappear. */
@Injectable({ providedIn: 'root' })
export class Navigation {
  private readonly session = inject(SessionStore);
  private readonly context = inject(ProjectContext);
  private readonly malware = inject(MalwareSwitchStore);
  private readonly ciAccounts = inject(CiAccountsOffer);
  private readonly ollamaKeys = inject(OllamaKeysOffer);

  constructor() {
    // Connected accounts (R-UI-280) are offered by the server's rule; asked once a user is signed in.
    effect(() => {
      if (this.session.authenticated() && this.session.whoami()?.principal.kind === 'user') {
        untracked(() => {
          void this.ciAccounts.load();
          void this.ollamaKeys.load();
        });
      }
    });
    // The one entry that depends on the installation (Settings › Malware scanning) asks once the caller could see it.
    effect(() => {
      if (this.session.capabilities().includes('settings:read')) untracked(() => void this.malware.load());
    });
  }

  /**
   * The fixed areas: the home sidebar, and the admin sidebar for a caller who may use one of its entries. Every entry of the
   * admin area names its capability, so a caller without one of them has no admin area. A block of the home sidebar whose entries
   * the caller lacks goes with its title (R-UI-168: **Security audit** for the holder of `content:metadata-read` alone).
   */
  readonly areas = computed<readonly NavArea[]>(() => {
    const capabilities = this.session.capabilities();
    const malware = this.malware.enabled();
    const ciAccounts = this.ciAccounts.offered();
    const ollamaKeys = this.ollamaKeys.offered();
    const delegate = this.session.ciDelegations().length > 0;
    const allowed = (i: Pick<NavItem, 'capability' | 'feature' | 'role'>) =>
      (!i.capability || capabilities.includes(i.capability)) &&
      (i.feature !== 'malware' || malware) &&
      (i.feature !== 'ci-accounts' || ciAccounts) &&
      (i.feature !== 'ollama-keys' || ollamaKeys) &&
      (i.feature !== 'ci-delegations' || delegate) &&
      (!i.role || this.session.hasRole(i.role));
    const entries = (list: readonly NavEntry[]): NavEntry[] =>
      list.flatMap((e): NavEntry[] => {
        if (e.kind === 'item') return allowed(e) ? [e] : [];
        const items = e.items.filter(allowed);
        return items.length > 0 ? [{ ...e, items }] : [];
      });
    return NAV_AREAS.map(
      (a): NavArea => ({
        ...a,
        sections: a.sections.map((s) => ({ ...s, entries: entries(s.entries) })).filter((s) => s.entries.length > 0),
      }),
    ).filter((a) => a.sections.length > 0);
  });

  /**
   * The top bar's **Admin** button is shown (R-UI-002, Q-UI-621): the admin area has an entry the caller may use. An auditor
   * holds several (the audit log, the users, the dashboard of the installation); a caller whose only capabilities are those of
   * the security dashboard has none and is not led into an empty admin area.
   */
  readonly hasAdminArea = computed(() => this.areas().some((a) => a.id === 'admin'));

  /** The sidebar of the project the URL is in, or null outside a project: one block, titled by the project switcher. */
  readonly projectArea = computed<NavArea | null>(() => {
    const key = this.context.key();
    if (key === null) return null;
    const entries = projectEntries(key, this.session).flatMap((e): NavEntry[] =>
      e.kind === 'item' || e.items.length > 0 ? [e] : [],
    );
    return { id: 'project', sections: [{ id: 'project', label: this.context.current()?.displayName || key, entries }] };
  });

  /**
   * The area a route belongs to: `/admin` and below is the admin area, `/user-settings` and below the user settings area,
   * `/projects/<key>` and below a project.
   */
  static areaOf(url: string): NavArea['id'] {
    const below = (root: string): boolean => url === root || url.startsWith(root + '/') || url.startsWith(root + '?');
    if (below('/admin')) return 'admin';
    if (below('/user-settings')) return 'user-settings';
    return projectKeyOf(url) === null ? 'home' : 'project';
  }

  /** The entries of one area for the caller, or null when the caller has none of it. */
  area(id: NavArea['id']): NavArea | null {
    return id === 'project' ? this.projectArea() : (this.areas().find((a) => a.id === id) ?? null);
  }
}
