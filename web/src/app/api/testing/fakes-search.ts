import { Injectable, Provider } from '@angular/core';
import { ApiError } from '../problem';
import { Page, PageFetcher } from '../pagination';
import {
  DocumentationHit,
  FileHit,
  FileSearchQuery,
  FileSuggestion,
  NameMatch,
  GroupSuggestion,
  PackageSuggestion,
  ProjectSuggestion,
  RepositorySuggestion,
  SearchApi,
  ServiceAccountSuggestion,
  TokenSuggestion,
  SearchSuggestions,
  SuggestRequest,
  SuggestionKind,
  UserSuggestion,
} from '../search-api';

/*
 * The in-memory fake of the suggestions (R-UI-047 component tier). It matches as the server does in outline (every term of the
 * lower-cased text is part of the qualified name, the name, the key or the display name) without the server's ranks, cuts each
 * kind at `limit` and reports `more`. A spec can hold requests until it releases them, make them fail (a 429 with `Retry-After`),
 * refuse the admin kinds, and sees every request with its signal.
 */

const DEFAULT_KINDS: readonly SuggestionKind[] = ['repository', 'package', 'project'];

/** One edit apart: a letter missing, one too many or another, or two neighbours swapped (the fake's stand-in for the similar words, Q-API-13410). */
function oneEdit(a: string, b: string): boolean {
  if (a === b || Math.abs(a.length - b.length) > 1) return false;
  let i = 0;
  while (i < a.length && i < b.length && a[i] === b[i]) i++;
  if (a.length === b.length && a[i] === b[i + 1] && a[i + 1] === b[i] && a.slice(i + 2) === b.slice(i + 2)) return true;
  return a.slice(i + 1) === b.slice(i + 1) || a.slice(i) === b.slice(i + 1) || a.slice(i + 1) === b.slice(i);
}

/** The rung a name matches a text on, as the server's ladder in outline (Q-API-500), or null. */
export function fakeMatch(name: string, text: string): NameMatch | null {
  const n = name.toLowerCase();
  const t = text.trim().toLowerCase();
  if (n === t) return 'exact';
  if (n.startsWith(t)) return 'prefix';
  if (new RegExp(`[^a-z0-9]${t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`).test(n)) return 'word';
  if (t.length >= 3 && n.includes(t)) return 'part';
  if (t.length >= 4 && !/\s/.test(t) && n.split(/[^a-z0-9]+/).some((w) => w.length >= 4 && oneEdit(w, t))) return 'similar';
  return null;
}

const RUNGS: readonly NameMatch[] = ['exact', 'prefix', 'word', 'part', 'similar'];

/** A file of the fixtures: every member the API answers. */
export function fileHit(project: string, repository: string, path: string, over: Partial<FileHit> = {}): FileHit {
  const name = path.slice(path.lastIndexOf('/') + 1);
  return {
    project,
    repository,
    disabled: false,
    format: 'generic',
    path,
    name,
    size: 48_211,
    mediaType: 'application/octet-stream',
    createdAt: '2026-12-01T09:12:44Z',
    modifiedAt: '2026-12-01T09:12:44Z',
    sha256: '9f2c1d0b6a1e7b6f0c4e2a9d8b7f6e5d4c3b2a1908f7e6d5c4b3a2918f7e6d5c',
    package: null,
    contentUrl: `/api/v1/projects/${project}/repositories/${repository}/content/${path}`,
    downloadUrl: `https://quader.example.com/files/${project}/${repository}/${path}`,
    ...over,
  };
}

function abortError(): DOMException {
  return new DOMException('The request was cancelled.', 'AbortError');
}

@Injectable()
export class FakeSearchApi extends SearchApi {
  /** Every request, in order, with its signal. */
  readonly requests: SuggestRequest[] = [];
  /**
   * When each request of `requests` reached the fake (`performance.now()`): a spec measures the field's pauses from them instead of
   * waiting a time of its own, which a loaded host stretches.
   */
  readonly sentAt: number[] = [];
  repositories: RepositorySuggestion[] = [
    { project: 'web', key: 'npm-local', format: 'npm', class: 'local' },
    { project: 'web', key: 'npm-all', format: 'npm', class: 'virtual' },
    { project: 'web-frontend', key: 'npm-vendor', format: 'npm', class: 'remote' },
    { project: 'platform', key: 'collections', format: 'ansible', class: 'local' },
  ];
  packages: PackageSuggestion[] = [
    {
      id: 'pkg_nzyg2acao5swel3vnewww2lu',
      format: 'npm',
      name: '@web/ui-kit',
      project: 'web',
      repository: 'npm-local',
    },
  ];
  projects: ProjectSuggestion[] = [
    { key: 'web', displayName: 'Web platform' },
    { key: 'web-frontend', displayName: 'Web frontend' },
    { key: 'platform', displayName: 'Platform' },
  ];
  users: UserSuggestion[] = [
    {
      id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10',
      username: 'sam',
      displayName: 'Sam Reader',
      origin: 'jit',
      disabled: false,
      avatarUrl: null,
    },
    {
      id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a11',
      username: 'ada',
      displayName: null,
      origin: 'jit',
      disabled: false,
      avatarUrl: null,
    },
  ];
  groups: GroupSuggestion[] = [{ name: 'web-leads', description: 'The leads of the web team' }];
  /** The entries of the documentation across collections (R-ANS-058). */
  documentationHits: DocumentationHit[] = [
    {
      format: 'ansible',
      packageId: 'pkg_ansibleacmetools',
      package: 'acme.tools',
      version: '1.2.0',
      project: 'platform',
      repository: 'collections',
      type: 'module',
      name: 'firewall_rule',
      shortDescription: 'Manage a rule of the host firewall',
    },
  ];
  /** Each text the documentation list was asked for, in order. */
  readonly documentationQueries: string[] = [];
  /** The files of the file search (R-API-028) and of the suggestions' kind `file`. */
  fileHits: FileHit[] = [
    fileHit('web', 'generic-local', 'installers/setup'),
    fileHit('web', 'generic-local', 'installers/setup-guide.pdf'),
    fileHit('web', 'generic-local', 'readme-setup.txt'),
    fileHit('web', 'generic-local', 'installers/1.4/QuaderSetup.msi'),
    fileHit('web', 'generic-local', 'installers/settup.exe'),
    fileHit('web', 'npm-local', '@web/ui-kit/-/ui-kit-1.4.0.tgz', {
      format: 'npm',
      package: { id: 'pkg_nzyg2acao5swel3vnewww2lu', name: '@web/ui-kit', key: '@web/ui-kit', version: '1.4.0' },
    }),
  ];
  /** Every query of the file search, in order. */
  readonly fileQueries: FileSearchQuery[] = [];
  /** Set to answer the file search with this error. */
  filesFailure: ApiError | null = null;
  serviceAccounts: ServiceAccountSuggestion[] = [
    { name: 'ci-bot', description: 'Publishes from the pipeline', project: null },
    { name: 'web/deploy', description: '', project: 'web' },
  ];
  /** The tokens of the audit log's search (R-UI-037): a person's and a service account's. */
  tokens: TokenSuggestion[] = [
    {
      id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1b01',
      type: 'pat',
      description: 'laptop release script',
      hint: 'qdr_pat_7Hq2',
      owner: { kind: 'user', name: 'sam' },
      technicalToken: null,
      state: 'active',
    },
    {
      id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1b02',
      type: 'sat',
      description: 'pipeline',
      hint: 'qdr_sat_k9Pz',
      owner: { kind: 'service_account', name: 'ci-bot' },
      technicalToken: 'publish',
      state: 'revoked',
    },
  ];
  /** Set to answer every request with this error, such as a 429 with `retryAfterSeconds`. */
  failure: ApiError | null = null;
  /** While false, a request with the kind `user`, `group` or `service_account` answers 403, as for a caller without `identities:read`. */
  identitiesRead = true;
  /** While true, a request waits until `release()` or the abort of its signal. */
  hold = false;
  private waiting: (() => void)[] = [];

  /** Lets every held request answer. */
  release(): void {
    const waiting = this.waiting;
    this.waiting = [];
    for (const go of waiting) go();
  }

  override async suggest(request: SuggestRequest): Promise<SearchSuggestions> {
    this.requests.push(request);
    this.sentAt.push(performance.now());
    if (request.signal?.aborted) throw abortError();
    if (this.hold) await this.held(request.signal);
    if (this.failure) throw this.failure;
    const kinds = request.kinds?.length ? request.kinds : DEFAULT_KINDS;
    if (!this.identitiesRead && (kinds.includes('user') || kinds.includes('group') || kinds.includes('service_account'))) {
      throw new ApiError(403, { status: 403, code: 'forbidden' }, null);
    }
    const terms = request.q.trim().toLowerCase().split(/\s+/);
    const matches = (...texts: readonly (string | null)[]): boolean =>
      terms.every((t) => texts.some((s) => (s ?? '').toLowerCase().includes(t)));
    const limit = request.limit ?? 5;
    const cut = <T>(rows: readonly T[]): { items: T[]; more: boolean } => ({
      items: rows.slice(0, limit),
      more: rows.length > limit,
    });
    const out: SearchSuggestions = {};
    // The rows of which a name holds the text, then those with a name only like it (Q-API-7500).
    const found = <T>(rows: readonly T[], names: (row: T) => readonly (string | null)[], over: (row: T) => Partial<T> = () => ({})): { items: T[]; more: boolean } => {
      const holds = (r: T): boolean => names(r).some((n) => matches(n));
      const like = (r: T): boolean => names(r).some((n) => fakeMatch(n ?? '', request.q) === 'similar');
      return cut([...rows.filter(holds), ...rows.filter((r) => !holds(r) && like(r)).map((r) => ({ ...r, ...over(r) }))]);
    };
    // Which of the names are like it, as the server says it (R-API-062).
    const similar = <N extends string>(names: Partial<Record<N, string | null>>): N[] =>
      (Object.keys(names) as N[]).filter((n) => fakeMatch(names[n] ?? '', request.q) === 'similar');
    if (kinds.includes('repository')) {
      out.repositories = found(this.repositories, (r) => [`${r.project}/${r.key}`], (r) => ({ similarNames: similar({ project: r.project, key: r.key }) }));
    }
    if (kinds.includes('package')) out.packages = found(this.packages, (p) => [p.name], () => ({ similar: true }));
    if (kinds.includes('project')) {
      out.projects = found(this.projects, (p) => [p.key, p.displayName], (p) => ({ similarNames: similar({ key: p.key, displayName: p.displayName }) }));
    }
    if (kinds.includes('user')) {
      out.users = found(this.users, (u) => [u.username, u.displayName], (u) => ({ similarNames: similar({ username: u.username, displayName: u.displayName }) }));
    }
    if (kinds.includes('group')) out.groups = found(this.groups, (g) => [g.name]);
    if (kinds.includes('service_account')) out.serviceAccounts = cut(this.serviceAccounts.filter((a) => matches(a.name)));
    if (kinds.includes('token')) {
      out.tokens = cut(this.tokens.filter((t) => matches(t.description, t.hint, t.owner.name, t.technicalToken)));
    }
    if (kinds.includes('documentation')) {
      const text = this.documentationHits.filter((d) => matches(d.name, d.shortDescription));
      const like = this.documentationHits.filter((d) => !text.includes(d) && fakeMatch(d.name, request.q) === 'similar');
      out.documentation = cut([...text, ...like.map((d) => ({ ...d, similar: true }))]);
    }
    if (kinds.includes('file')) {
      // Beside packages a file of a package format is suggested by its checksum only (Q-API-501).
      const byName = !kinds.includes('package');
      out.files = cut(
        this.ranked(this.fileHits, request.q)
          .filter((h) => byName || h.format === 'generic')
          .map((h): FileSuggestion => ({ project: h.project, repository: h.repository, format: h.format, path: h.path, name: h.name, match: h.match })),
      );
    }
    return out;
  }

  override documentation(q: string): PageFetcher<DocumentationHit> {
    this.documentationQueries.push(q);
    const terms = q.trim().toLowerCase().split(/\s+/);
    const text = this.documentationHits.filter((d) => terms.every((t) => `${d.name} ${d.shortDescription}`.toLowerCase().includes(t)));
    const like = this.documentationHits.filter((d) => !text.includes(d) && fakeMatch(d.name, q) === 'similar');
    const rows = [...text, ...like.map((d) => ({ ...d, similar: true }))];
    return async (cursor: string | null, limit: number): Promise<Page<DocumentationHit>> => {
      const start = cursor ? Number(cursor) : 0;
      const items = rows.slice(start, start + limit);
      return { items, nextCursor: start + limit < rows.length ? String(start + limit) : null };
    };
  }

  override files(query: FileSearchQuery): PageFetcher<FileHit> {
    this.fileQueries.push(query);
    return async (cursor: string | null, limit: number): Promise<Page<FileHit>> => {
      if (this.filesFailure) throw this.filesFailure;
      let rows: FileHit[] = this.fileHits;
      if (query.checksum) rows = rows.filter((h) => h.sha256 === query.checksum!.replace(/^sha256:/, '').toLowerCase());
      else if (query.name) rows = this.ranked(rows, query.name);
      if (query.repository?.length) rows = rows.filter((h) => query.repository!.includes(`${h.project}/${h.repository}`));
      if (query.format?.length) rows = rows.filter((h) => query.format!.includes(h.format));
      if (query.project) rows = rows.filter((h) => h.project === query.project);
      if (query.pathGlob) {
        // `**` any segments, `*` within a segment, `?` one character; every other character literal.
        const pattern = query.pathGlob
          .split('**')
          .map((part) => part.replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '[^/]*').replace(/\?/g, '[^/]'))
          .join('.*');
        const re = new RegExp(`^${pattern}$`);
        rows = rows.filter((h) => re.test(h.path));
      }
      if (query.sort === 'name') rows = [...rows].sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase()));
      if (query.sort === '-modifiedAt' || query.sort === 'modifiedAt') {
        const sign = query.sort === 'modifiedAt' ? 1 : -1;
        rows = [...rows].sort((a, b) => sign * a.modifiedAt.localeCompare(b.modifiedAt));
      }
      const start = cursor ? Number(cursor) : 0;
      return { items: rows.slice(start, start + limit), nextCursor: start + limit < rows.length ? String(start + limit) : null };
    };
  }

  /** The files whose name matches the text, best rung first, then by name, each with its rung (Q-API-500). */
  private ranked(rows: readonly FileHit[], text: string): FileHit[] {
    return rows
      .map((h) => ({ ...h, match: fakeMatch(h.name, text) ?? undefined }))
      .filter((h): h is FileHit & { match: NameMatch } => h.match !== undefined)
      .sort((a, b) => RUNGS.indexOf(a.match) - RUNGS.indexOf(b.match) || a.name.toLowerCase().localeCompare(b.name.toLowerCase()));
  }

  private held(signal: AbortSignal | undefined): Promise<void> {
    return new Promise<void>((resolve, reject) => {
      this.waiting.push(resolve);
      signal?.addEventListener('abort', () => reject(abortError()), { once: true });
    });
  }
}

/** The fake of the suggestions; `provideFakeApis` spreads it. */
export function provideSearchFakes(): Provider[] {
  return [{ provide: SearchApi, useClass: FakeSearchApi }];
}
