import { NavArea, NavItem, areaEntries, areaItems } from '../../core/navigation';
import { DOCS_BASE } from '../../core/help-topics';
import { SearchSuggestions, SuggestionKind } from '../../api/search-api';
import { packageCommands } from '../packages/package-links';
import { isSystemRepository } from '../../core/upstream-project';
import { termsOf } from './highlight';
import { shownUserName } from '../../shared/access/local-administrator';
import { filesCommands } from '../../core/project-links';
import { iconOf } from '../repositories/content/file-paths';
import { fileTitle } from '../../shared/blob-name';
import { holdsText } from '../../shared/ui/search-text';

/** The filter of the field (R-UI-095): **All**, a kind of the main area, or for an instance administrator users or groups. */
export type SearchFilter = 'all' | SuggestionKind;

/** Where a suggestion leads: the main area, or the admin area (R-UI-099). */
export type Area = 'main' | 'admin';

/** One entry of the list. `commands` and `queryParams` are the router's; the one gate decides whether it opens (`gate`). */
export interface SearchEntry {
  /**
   * The entry's identity, unique within the list: what it opens. The option's DOM id is derived from it, and the active entry
   * follows it when a newer answer replaces the list (Q-UI-700).
   */
  readonly id: string;
  readonly area: Area;
  readonly kind: 'place' | 'repository' | 'package' | 'file' | 'project' | 'documentation' | 'page' | 'user' | 'group' | 'more' | 'all-projects';
  /** The name shown; matched text in it is bold while a text is typed. */
  readonly label: string;
  /** The muted part after "·": a repository's project, a package's project and repository, a project's key, a username. */
  readonly secondary?: string;
  /** A side-bar icon (pages, places, groups). */
  readonly icon?: string;
  /** A format whose icon the entry shows (repositories, packages). */
  readonly format?: string;
  /** A project's key, whose mark the entry shows (R-UI-102). */
  readonly project?: string;
  /** A user's ID, the seed of the avatar. */
  readonly avatar?: string;
  /** The address of a user's uploaded avatar. */
  readonly avatarUrl?: string | null;
  /** A disabled user. */
  readonly disabled?: boolean;
  /** A system repository of the project `upstream`, marked **System** among the others (R-UI-193, Q-UI-902). */
  readonly system?: boolean;
  /**
   * Found by a similar spelling (Q-API-500, Q-UI-13410): the label is only like the text, or else the muted part after it. Neither holds
   * anything of it to mark, so the mark beside the name says why the entry is here; once, since an entry is one line.
   */
  readonly similar?: 'label' | 'secondary';
  /** A package whose latest version is deprecated, marked as every list marks it (R-API-085, Q-UI-1300). */
  readonly deprecated?: boolean;
  /** Whether the label is a name the typed text matched (keys and names are `translate="no"`). */
  readonly literal: boolean;
  readonly commands: readonly string[];
  readonly queryParams?: Readonly<Record<string, string>>;
  /** An address outside the application (the documentation site, R-API-054), opened in a browser tab of its own (Q-UI-1672). */
  readonly href?: string;
}

export interface SearchGroup {
  readonly id: string;
  /** The heading; null for a group of one entry without a heading (**View all my projects**). */
  readonly heading: string | null;
  readonly area: Area;
  readonly entries: readonly SearchEntry[];
}

/**
 * The kinds a filter asks for: the main area's five (files, R-UI-015, and the documentation of collections, R-ANS-058, among them), and
 * users and groups for an instance administrator under **All**. Under **All** the server suggests by name only the files of a format
 * without package names, and every file by its checksum; a package format's file is found as its package (Q-API-501).
 */
export function kindsOf(filter: SearchFilter, instanceAdmin: boolean): SuggestionKind[] {
  if (filter !== 'all') return [filter];
  const main: SuggestionKind[] = ['repository', 'package', 'file', 'project', 'documentation'];
  return instanceAdmin ? [...main, 'user', 'group'] : main;
}

/** Whether a URL is in the admin area. */
export function isAdminUrl(url: string): boolean {
  return url === '/admin' || url.startsWith('/admin/') || url.startsWith('/admin?') || url.startsWith('/admin#');
}

/** One way out of the field: the serialized target URL, the area of the entry it came from, and whether it was chosen. */
export interface SearchExit {
  readonly url: string;
  readonly area: Area;
  /** A click on an entry, or Enter while it is the active entry: the only explicit choice (R-UI-099). */
  readonly chosen: boolean;
}

/**
 * The one gate of R-UI-099: every way out of the field passes it. A route of the main area opens; a route under `/admin` opens
 * only when it is an admin suggestion, chosen explicitly, by a caller who is an instance administrator at that moment. Returns the
 * URL to open, or null. Navigation, not access control: the API decides what the admin area shows.
 */
export function gate(exit: SearchExit, instanceAdmin: boolean): string | null {
  if (!isAdminUrl(exit.url)) return exit.url;
  return exit.area === 'admin' && exit.chosen && instanceAdmin ? exit.url : null;
}

/** A place of the empty list or a page of the typed list (R-UI-096, R-UI-097). */
export interface Place {
  readonly route: string;
  readonly icon: string;
  readonly label: string;
  /** Shown to an anonymous caller too. */
  readonly anonymous: boolean;
  /** The place is outside the application: its address, opened in a tab of its own; route is then that address too. */
  readonly href?: string;
}

/** Group 1 of the empty list: the side bar's places of the main area (R-UI-096). */
export function places(): Place[] {
  return [
    { route: '/projects', icon: 'folder_shared', label: $localize`:@@nav.projects:Projects`, anonymous: true },
    // The repositories of every project, the entry of Your work (Q-UI-1040).
    { route: '/repositories', icon: 'inventory_2', label: $localize`:@@nav.repositories:Repositories`, anonymous: true },
    { route: '/guides', icon: 'menu_book', label: $localize`:@@nav.guides:Guides`, anonymous: true },
    { route: '/user-settings/profile', icon: 'person', label: $localize`:@@search.place.profile:Profile`, anonymous: false },
    { route: '/user-settings/tokens', icon: 'key', label: $localize`:@@search.place.tokens:Personal tokens`, anonymous: false },
  ];
}

/** The pages the typed text is matched against: the places, Preferences, Sessions and Documentation (R-UI-097). */
export function pages(): Place[] {
  return [
    ...places(),
    { route: '/user-settings/preferences', icon: 'tune', label: $localize`:@@search.place.preferences:Preferences`, anonymous: false },
    { route: '/user-settings/sessions', icon: 'devices', label: $localize`:@@search.place.sessions:Sessions`, anonymous: false },
    { route: DOCS_BASE, href: DOCS_BASE, icon: 'help_outline', label: $localize`:@@shell.documentation:Documentation`, anonymous: true },
  ];
}

/**
 * The entries of the main area's side bar that only some callers have (the security dashboard under **Security audit**, R-UI-158,
 * Q-UI-626): places of the main area for the caller whose side bar shows them, never an admin page.
 */
export function sectionPlaces(home: NavArea | null): Place[] {
  return areaItems(home)
    .filter((i) => i.capability !== undefined)
    .map((i) => ({ route: i.route, icon: i.icon, label: i.label, anonymous: false }));
}

/** The admin side bar's entries the caller may use, flattened in their order. */
export function adminItems(admin: NavArea | null): NavItem[] {
  return [...areaItems(admin)];
}

/**
 * The **Admin area** group of the empty list (R-UI-096): Dashboard, Users, Groups and Settings, each the admin side bar's entry
 * where the administrator may use it; Settings is the side bar's group of that name, opened at its first page. The repositories are
 * a place of the main area (Q-UI-1040).
 */
export function adminShortcuts(admin: NavArea | null): Place[] {
  if (!admin) return [];
  const wanted = ['/admin/dashboard', '/admin/users', '/admin/groups'];
  const items = adminItems(admin);
  const out: Place[] = wanted.flatMap((route) => {
    const i = items.find((x) => x.route === route);
    return i ? [{ route: i.route, icon: i.icon, label: i.label, anonymous: false }] : [];
  });
  const settings = areaEntries(admin).find((e) => e.kind === 'group' && e.id === 'settings');
  if (settings && settings.kind === 'group' && settings.items[0]) {
    out.push({ route: settings.items[0].route, icon: settings.icon, label: settings.label, anonymous: false });
  }
  return out;
}

/**
 * The project rule of R-API-062 for labels the browser holds: every term is part of the label; equal first, then a label that
 * starts with the text, then one with a word that starts with it, then any other, each by the label.
 */
export function matchPlaces<T extends { readonly label: string }>(items: readonly T[], q: string, limit: number): T[] {
  const terms = termsOf(q);
  const text = terms.join(' ');
  if (terms.length === 0) return [];
  const rank = (label: string): number => {
    const l = label.toLowerCase();
    if (l === text) return 0;
    if (l.startsWith(text)) return 1;
    if (l.split(/\s+/).some((w) => w.startsWith(text))) return 2;
    return 3;
  };
  return items
    .filter((i) => terms.every((t) => i.label.toLowerCase().includes(t)))
    .map((i) => ({ i, r: rank(i.label) }))
    .sort((a, b) => a.r - b.r || a.i.label.localeCompare(b.i.label))
    .slice(0, limit)
    .map((x) => x.i);
}

export function placeEntry(p: Place, area: Area, prefix: string): SearchEntry {
  return {
    id: `${prefix}-${p.route}`,
    area,
    kind: area === 'admin' ? 'page' : 'place',
    label: p.label,
    icon: p.icon,
    literal: false,
    commands: p.href ? [] : [p.route],
    ...(p.href ? { href: p.href } : {}),
  };
}

export function repositoryEntry(project: string, key: string, format: string | undefined, prefix: string): SearchEntry {
  return {
    id: `${prefix}-r-${project}/${key}`,
    area: 'main',
    kind: 'repository',
    label: key,
    secondary: project,
    format,
    ...(isSystemRepository(project, key) ? { system: true } : {}),
    literal: true,
    commands: ['/projects', project, 'repositories', key],
  };
}

export function projectEntry(key: string, displayName: string | null | undefined, prefix: string): SearchEntry {
  return {
    id: `${prefix}-p-${key}`,
    area: 'main',
    kind: 'project',
    label: displayName || key,
    secondary: key,
    project: key,
    literal: true,
    commands: ['/projects', key],
  };
}

/** The headings of the groups. */
export function headings(): Record<string, string> {
  return {
    places: $localize`:@@search.group.places:Places`,
    'frequent-repositories': $localize`:@@search.group.frequent-repositories:Frequently visited repositories`,
    'frequent-projects': $localize`:@@search.group.frequent-projects:Frequently visited projects`,
    'admin-area': $localize`:@@search.group.admin-area:Admin area`,
    repository: $localize`:@@search.group.repositories:Repositories`,
    package: $localize`:@@search.group.packages:Packages`,
    file: $localize`:@@search.group.files:Files`,
    project: $localize`:@@search.group.projects:Projects`,
    documentation: $localize`:@@search.group.documentation:Documentation`,
    pages: $localize`:@@search.group.pages:Pages`,
    'admin-pages': $localize`:@@search.group.admin-pages:Admin pages`,
    user: $localize`:@@search.group.users:Users`,
    group: $localize`:@@search.group.groups:Groups`,
  };
}

/** The "All … for" line of a main-area group whose answer says `more` (R-UI-097). */
function moreEntry(kind: 'repository' | 'package' | 'file' | 'project' | 'documentation', q: string): SearchEntry {
  const labels: Record<typeof kind, string> = {
    repository: $localize`:@@search.more.repositories:All repositories for “${q}:text:”`,
    package: $localize`:@@search.more.packages:All packages for “${q}:text:”`,
    file: $localize`:@@search.more.files:All files for “${q}:text:”`,
    documentation: $localize`:@@search.more.documentation:All documentation for “${q}:text:”`,
    project: $localize`:@@search.more.projects:All projects for “${q}:text:”`,
  };
  const label = labels[kind];
  return { id: `more-${kind}-${q}`, area: 'main', kind: 'more', label, icon: 'arrow_forward', literal: false, commands: ['/search'], queryParams: { q, kind } };
}

/** The input of the typed list. */
export interface LiveInput {
  readonly q: string;
  readonly filter: SearchFilter;
  readonly answer: SearchSuggestions;
  readonly instanceAdmin: boolean;
  /** The pages of the main area the caller may open. */
  readonly pages: readonly Place[];
  /** The admin side bar's entries the administrator may use. */
  readonly adminPages: readonly NavItem[];
}

/**
 * The typed list (R-UI-097, Q-UI-407): Repositories, Packages, Files (R-UI-015), Projects, Documentation (R-ANS-058), Pages; then, for an
 * instance administrator, Admin pages,
 * Users and Groups. Five per group, three for the pages, ten with a kind chosen (the server cut the answer at its `limit`); a group
 * without a match is left out; a main-area group whose answer says `more` ends with its **All … for** line.
 */
export function liveGroups(input: LiveInput): SearchGroup[] {
  const h = headings();
  const { q, answer } = input;
  const out: SearchGroup[] = [];
  const add = (id: string, area: Area, entries: SearchEntry[]): void => {
    if (entries.length > 0) out.push({ id, heading: h[id] ?? null, area, entries });
  };
  // The server says which of its names found a repository, a project or a user; the other kinds are found by the one name they show.
  const named = { similar: 'label' } as const;
  const similar = <N extends string>(names: readonly N[] | undefined, label: N): Pick<SearchEntry, 'similar'> =>
    names ? { similar: names.includes(label) ? 'label' : 'secondary' } : {};
  if (answer.repositories) {
    const rows = answer.repositories.items.map((r) => ({ ...repositoryEntry(r.project, r.key, r.format, 'live'), ...similar(r.similarNames, 'key') }));
    add('repository', 'main', answer.repositories.more ? [...rows, moreEntry('repository', q)] : rows);
  }
  if (answer.packages) {
    const rows = answer.packages.items.map(
      (p): SearchEntry => ({
        id: `live-k-${p.id}`,
        area: 'main',
        kind: 'package',
        label: p.name,
        secondary: `${p.project} / ${p.repository}`,
        format: p.format,
        literal: true,
        ...(p.deprecated ? { deprecated: true } : {}),
        ...(p.similar ? named : {}),
        commands: packageCommands(p.project, p.format, p.key ?? p.name),
      }),
    );
    add('package', 'main', answer.packages.more ? [...rows, moreEntry('package', q)] : rows);
  }
  if (answer.files) {
    // A file (R-UI-015): the file's icon, its name, where it is muted; it opens the file's page in its repository's files.
    const rows = answer.files.items.map(
      (f): SearchEntry => ({
        id: `live-f-${f.project}/${f.repository}/${f.path}`,
        area: 'main',
        kind: 'file',
        label: f.label ? fileTitle(f.path, f.label) : f.name,
        secondary: `${f.project} / ${f.repository}`,
        icon: iconOf('file'),
        literal: true,
        ...(f.match === 'similar' ? named : {}),
        commands: filesCommands(`${f.project}/${f.repository}`, f.path.split('/')),
      }),
    );
    add('file', 'main', answer.files.more ? [...rows, moreEntry('file', q)] : rows);
  }
  if (answer.projects) {
    const rows = answer.projects.items.map((p) => ({ ...projectEntry(p.key, p.displayName, 'live'), ...similar(p.similarNames, 'displayName') }));
    add('project', 'main', answer.projects.more ? [...rows, moreEntry('project', q)] : rows);
  }
  if (answer.documentation) {
    // An entry of a collection's documentation (R-ANS-058): its name, the collection and version it documents, its page by `?doc=`.
    const rows = answer.documentation.items.map(
      (d): SearchEntry => ({
        id: `live-d-${d.project}/${d.repository}/${d.package}/${d.type}/${d.name}`,
        area: 'main',
        kind: 'documentation',
        label: d.name,
        secondary: `${d.type} · ${d.package} ${d.version}`,
        icon: 'menu_book',
        literal: true,
        ...(d.similar ? named : {}),
        commands: packageCommands(d.project, d.format, d.package),
        queryParams: { doc: `${d.type}/${d.name}` },
      }),
    );
    add('documentation', 'main', answer.documentation.more ? [...rows, moreEntry('documentation', q)] : rows);
  }
  if (input.filter === 'all') {
    add('pages', 'main', matchPlaces(input.pages, q, 3).map((p) => placeEntry(p, 'main', 'page')));
  }
  if (!input.instanceAdmin) return out;
  if (input.filter === 'all') {
    add(
      'admin-pages',
      'admin',
      matchPlaces(input.adminPages, q, 3).map((p) => placeEntry({ ...p, anonymous: false }, 'admin', 'admin-page')),
    );
  }
  if (answer.users) {
    add(
      'user',
      'admin',
      answer.users.items.map((u) => ({
        id: `live-u-${u.username}`,
        area: 'admin',
        kind: 'user',
        label: shownUserName(u),
        secondary: u.username,
        avatar: u.id,
        avatarUrl: u.avatarUrl,
        disabled: u.disabled,
        ...similar(u.similarNames, 'displayName'),
        literal: true,
        commands: ['/admin/users', u.username],
      })),
    );
  }
  if (answer.groups) {
    add(
      'group',
      'admin',
      answer.groups.items.map((g) => ({
        id: `live-g-${g.name}`,
        area: 'admin',
        kind: 'group',
        label: g.name,
        icon: 'group',
        ...(holdsText(q, g.name) ? {} : named),
        literal: true,
        commands: ['/admin/groups', g.name],
      })),
    );
  }
  return out;
}

/** The tab of the results page that the first group with a suggestion names (R-UI-098). */
export function firstKindOf(groups: readonly SearchGroup[]): 'repository' | 'package' | 'file' | 'project' | 'documentation' | null {
  for (const g of groups) {
    if (g.id === 'repository' || g.id === 'package' || g.id === 'file' || g.id === 'project' || g.id === 'documentation') return g.id;
  }
  return null;
}
