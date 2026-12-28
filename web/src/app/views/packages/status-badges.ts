import { RepositoryDestinations } from './destinations';

/**
 * The status badges of a public package for another site's page (api-and-ui.md R-API-087): the address of each check's picture at the
 * main installation (`/api/v1/…`) or at a Bastion (`/ui/data/v1/…`), the package's page it links to, and the Markdown and HTML that embed
 * it, as the panel **Badge** offers them to copy.
 */

/** The checks a badge shows, in the order of the address and the panel. */
export const BADGE_CHECKS = ['vulnerabilities', 'malware', 'signature'] as const;
export type BadgeCheck = (typeof BADGE_CHECKS)[number];

/**
 * The checks' names on the picture's left field (the renderer's looks.json). The snippet's alternative text uses them in English
 * whatever the page's language: the picture's words are English, and a README is read in its own language.
 */
const CHECK_LABELS: Readonly<Record<BadgeCheck, string>> = {
  vulnerabilities: 'Vulnerabilities',
  malware: 'Malware scan',
  signature: 'Signature',
};

/** A door that answers the badge: the main installation or a Bastion's deployment, by its base URL without a trailing slash. */
export interface BadgeHost {
  readonly base: string;
  readonly door: 'main' | 'bastion';
}

/**
 * A repository that holds what the page shows (`<project>/<key>`), and whether its badges answer a state there: the version's member
 * `badge`, which the server decides as the badge's address does, for a caller without credentials.
 */
export interface BadgeHolder {
  readonly key: string;
  readonly badge: boolean;
}

/** What a badge shows: a package of a format in a repository (`<project>/<key>`), its newest version (`version` null) or a pinned one. */
export interface BadgeTarget {
  readonly repository: string;
  readonly format: string;
  readonly name: string;
  readonly version: string | null;
}

/** The two forms of the snippet: a README's Markdown, and HTML for a page that takes no Markdown. */
export type SnippetForm = 'markdown' | 'html';

/** A path segment, escaped but for `@` (an npm scope), which a reader of the snippet recognises. */
function segment(s: string): string {
  return encodeURIComponent(s).replace(/%40/g, '@');
}

/** A query value, escaped but for `/`, `@` and `:`, which a query may hold as they are (RFC 3986): `?package=@team-a/ui`. */
function queryValue(s: string): string {
  return encodeURIComponent(s).replace(/%2F/gi, '/').replace(/%40/g, '@').replace(/%3A/gi, ':');
}

/** The badge's path below a door's API root: `projects/<p>/repositories/<key>/badges/<check>.svg?package=<name>[&version=<v>]`. */
function badgePath(target: BadgeTarget, check: BadgeCheck): string {
  const [project, key] = splitRepository(target.repository);
  const version = target.version !== null ? `&version=${queryValue(target.version)}` : '';
  return `projects/${segment(project)}/repositories/${segment(key)}/badges/${check}.svg?package=${queryValue(target.name)}${version}`;
}

function splitRepository(repository: string): [string, string] {
  const at = repository.indexOf('/');
  return at < 0 ? [repository, ''] : [repository.slice(0, at), repository.slice(at + 1)];
}

/** The API root of a door: the main installation's management API, a Bastion's data path (R-BAS-118). */
function apiRoot(door: BadgeHost['door']): string {
  return door === 'main' ? '/api/v1/' : '/ui/data/v1/';
}

/** The absolute address of a check's picture at a door. */
export function badgeAddress(host: BadgeHost, target: BadgeTarget, check: BadgeCheck): string {
  return host.base + apiRoot(host.door) + badgePath(target, check);
}

/** The address the page's own preview loads: the same badge at the door that serves the page, on its own origin. */
export function previewAddress(door: BadgeHost['door'], target: BadgeTarget, check: BadgeCheck): string {
  return apiRoot(door) + badgePath(target, check);
}

/**
 * The page a badge links to at a door: the package's page, or the version's for a pinned one, without a locale (both doors send a
 * visitor on to theirs): `…/ui/projects/web/packages/npm/@team-a/ui`, `…/ui/projects/web/packages/oci/portal/web@1.4.0`.
 */
export function pageAddress(host: BadgeHost, target: BadgeTarget): string {
  const [project] = splitRepository(target.repository);
  const segments = target.name.split('/');
  if (target.version !== null) segments[segments.length - 1] += `@${target.version}`;
  return `${host.base}/ui/projects/${segment(project)}/packages/${segment(target.format)}/${segments.map(segment).join('/')}`;
}

/** The snippet's alternative text: the check and the package, "Vulnerabilities of @team-a/ui". */
export function badgeAlt(target: BadgeTarget, check: BadgeCheck): string {
  return `${CHECK_LABELS[check]} of ${target.name}`;
}

function escapeHtml(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

function escapeMarkdown(s: string): string {
  return s.replace(/([\\[\]])/g, '\\$1');
}

/**
 * The snippet that embeds a check's picture, wrapped in a link to the package's page: `[![alt](picture)](page)` or
 * `<a href="page"><img src="picture" alt="alt"></a>`.
 */
export function badgeSnippet(host: BadgeHost, target: BadgeTarget, check: BadgeCheck, form: SnippetForm): string {
  const picture = badgeAddress(host, target, check);
  const page = pageAddress(host, target);
  const alt = badgeAlt(target, check);
  if (form === 'markdown') return `[![${escapeMarkdown(alt)}](${picture})](${page})`;
  return `<a href="${escapeHtml(page)}"><img src="${escapeHtml(picture)}" alt="${escapeHtml(alt)}"></a>`;
}

/**
 * The hosts a snippet may name for a repository (R-API-087's snippet): the deployments of the Bastions that distribute it with their web
 * interface on, the internet-facing doors another site reaches, in the member's order with one entry per host; where none does, this
 * installation. A Bastion whose web interface is off answers every badge "not found" (Q-API-485) and is not named. In the Bastion's
 * application (no destinations) the Bastion itself, on the origin it is served from.
 */
export function badgeHosts(destinations: RepositoryDestinations | null, origin: string): readonly BadgeHost[] {
  if (destinations === null) return [{ base: origin.replace(/(?<!\/)\/+$/, ''), door: 'bastion' }];
  const seen = new Set<string>();
  const bastions: BadgeHost[] = [];
  for (const d of destinations.bastions) {
    const base = d.address.replace(/(?<!\/)\/+$/, '');
    if (!d.webInterface || base === '' || seen.has(base.toLowerCase())) continue;
    seen.add(base.toLowerCase());
    bastions.push({ base, door: 'bastion' });
  }
  if (bastions.length > 0) return bastions;
  return [{ base: (destinations.main ?? origin).replace(/(?<!\/)\/+$/, ''), door: 'main' }];
}
