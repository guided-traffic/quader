import { seg } from './query';

/*
 * The names and addresses of a repository, without a client: what a view computes from a name (R-UI-223). A module of functions alone,
 * so that the Bastion's application, which has no management API, imports them without the HTTP classes of repositories-api.ts
 * (R-UI-228).
 */

/** The two parts of a qualified repository name; a name without a project has an empty `project`. */
export function splitRef(ref: string): { readonly project: string; readonly key: string } {
  const at = ref.indexOf('/');
  return at < 0 ? { project: '', key: ref } : { project: ref.slice(0, at), key: ref.slice(at + 1) };
}

/** `/api/v1/projects/{projectKey}/repositories/{repoKey}` of a qualified repository name. */
export function repositoryUrl(ref: string): string {
  const { project, key } = splitRef(ref);
  return `/api/v1/projects/${seg(project)}/repositories/${seg(key)}`;
}

/** True for a client address template of the raw files family (`protocolBasePath` of a format). */
export function isFilesAddress(template: string): boolean {
  return template.startsWith('/files/');
}

/** True for a client address of the raw files family, as the server names a repository's `addresses` (R-REPO-002). */
export function isFilesUrl(address: string): boolean {
  return /^[a-z]+:\/\/[^/]+\/files\//i.test(address);
}

/**
 * The address for downloads by path of a repository on an origin (R-REPO-002, R-API-025): `<origin>/files/<project>/<key>`. The
 * Bastion's pages of a public generic repository build it on the origin they were loaded from (Q-UI-1455); the main installation's
 * pages take the server's addresses.
 */
export function filesAddress(origin: string, ref: string): string {
  const { project, key } = splitRef(ref);
  return `${origin.replace(/(?<!\/)\/+$/, '')}/files/${seg(project)}/${seg(key)}`;
}

/** Percent-encodes every segment of a repository path and keeps the slashes. */
export function encodePath(path: string): string {
  return path.split('/').map(seg).join('/');
}

/**
 * The content route of a path in a repository (R-API-025, Q-UI-106): the one place that builds the URL of an upload.
 * The session cookie authenticates it on the role `api`, on the origin the UI was loaded from; the downloads of the UI use
 * the `contentUrl` the server sends, never a string assembled here (R-UI-001).
 */
export function contentPath(repository: string, path: string): string {
  return `${repositoryUrl(repository)}/content/${encodePath(path)}`;
}

/**
 * The repository `<project>/<key>` of a version's file address, the one place a file names the repository that holds it: the content
 * route the main installation sends (`/api/v1/projects/{project}/repositories/{key}/content/…`, R-API-025), or the package route a
 * Bastion's catalogue carries in its place (`/api/<format>/{project}/{key}/…`, `/files/…`, `/v2/…`; bastion.md R-BAS-107, Q-BAS-398);
 * null for another address.
 */
export function repositoryOfContent(url: string): string | null {
  const m =
    /^\/api\/v1\/projects\/([^/]+)\/repositories\/([^/]+)\/content\//.exec(url) ??
    /^\/(?:api\/(?!v1\/)[^/]+|files|v2)\/([^/]+)\/([^/]+)\//.exec(url);
  return m ? `${decodeURIComponent(m[1] ?? '')}/${decodeURIComponent(m[2] ?? '')}` : null;
}
