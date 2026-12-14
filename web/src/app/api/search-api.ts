import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { PageFetcher } from './pagination';
import { cleanQuery } from './query';
import type { operations } from './generated/schema';
import { Schema } from './types';

/** The answer of `GET /api/v1/search/suggestions` (R-API-060): one member per kind asked. */
export type SearchSuggestions = Schema<'SearchSuggestions'>;
export type RepositorySuggestion = Schema<'RepositorySuggestion'>;
export type PackageSuggestion = Schema<'PackageSuggestion'>;
export type ProjectSuggestion = Schema<'ProjectSuggestion'>;
export type UserSuggestion = Schema<'UserSuggestion'>;
export type GroupSuggestion = Schema<'GroupSuggestion'>;
export type ServiceAccountSuggestion = Schema<'ServiceAccountSuggestion'>;
/** A token the audit log's search names (R-UI-037): its description, hint, owner and state, never its value. */
export type TokenSuggestion = Schema<'TokenSuggestion'>;
/** An entry of a collection's documentation that the search across collections found (R-ANS-058). */
export type DocumentationHit = Schema<'DocumentationHit'>;
/** A file of the suggestions (R-API-060, kind `file`): its project, repository, path and name, and the rung its name matched on. */
export type FileSuggestion = Schema<'FileSuggestion'>;
/** A file of the file search (R-API-028): one stored copy, in the repository that holds it. */
export type FileHit = Schema<'FileHit'>;
/** The rung of the ladder a name matched the text on (Q-API-500): `exact`, `prefix`, `word`, `part` or `similar`. */
export type NameMatch = Schema<'NameMatch'>;
/** The orders of the file search (Q-API-503): the ladder, the name, or the last change. */
export type FileSort = NonNullable<NonNullable<operations['searchItems']['parameters']['query']>['sort']>;

/** The parameters of `GET /api/v1/search/items` (R-API-028); each is one field of the tab Files and one parameter of its address. */
export interface FileSearchQuery {
  /** A text of the name, 2 to 100 characters. */
  readonly name?: string;
  /** A checksum in one of its forms (`checksumOf`). */
  readonly checksum?: string;
  /** A glob over the path: `*` within a segment, `**` across segments, `?` one character. */
  readonly pathGlob?: string;
  /** Properties the file holds, each `key=value`; a file is kept when it holds every one. */
  readonly property?: readonly string[];
  /** Qualified repository names `<project>/<key>`; a virtual repository stands for its members. */
  readonly repository?: readonly string[];
  readonly project?: string;
  readonly format?: readonly string[];
  /** RFC 3339 times; each range is `[from, to)`. */
  readonly createdFrom?: string;
  readonly createdTo?: string;
  readonly modifiedFrom?: string;
  readonly modifiedTo?: string;
  readonly lastDownloadedFrom?: string;
  readonly lastDownloadedTo?: string;
  readonly notDownloadedSince?: string;
  readonly sort?: FileSort;
}

/** A kind of the suggestions: `user`, `group` and `service_account` need `identities:read`, else the answer is 403 (Q-API-272). */
export type SuggestionKind = NonNullable<
  operations['getSearchSuggestions']['parameters']['query']['kind']
>[number];

/** What the search field asks for one settled text (R-UI-097). */
export interface SuggestRequest {
  /** The text; the server trims it and answers 400 below 2 or above 100 characters. */
  readonly q: string;
  /** The kinds of the filter; the server's default `repository,package,project` when absent or empty. */
  readonly kinds?: readonly SuggestionKind[];
  /** Suggestions per kind, 1 to 10; the server's default is 5. */
  readonly limit?: number;
  /** Cancels the request when a newer text supersedes it; the promise then rejects with an `AbortError`. */
  readonly signal?: AbortSignal;
}

/** The suggestions of the top bar's search field: R-API-060 to R-API-064, R-UI-097. */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpSearchApi) })
export abstract class SearchApi {
  /** `GET /api/v1/search/suggestions?q=&kind=&limit=`: one request for every kind of the filter. */
  abstract suggest(request: SuggestRequest): Promise<SearchSuggestions>;
  /** `GET /api/v1/search/documentation?q=`: the modules, plugins and roles of the newest version of every collection (R-ANS-058). */
  abstract documentation(q: string, project?: string): PageFetcher<DocumentationHit>;
  /** `GET /api/v1/search/items`: the files of every format the caller may list, best match first (R-API-028). */
  abstract files(query: FileSearchQuery): PageFetcher<FileHit>;
}

@Injectable()
export class HttpSearchApi extends SearchApi {
  private readonly client = inject(ApiClient);

  async suggest(request: SuggestRequest): Promise<SearchSuggestions> {
    const response = await this.client.get('/api/v1/search/suggestions', {
      params: {
        q: request.q,
        kind: request.kinds?.length ? request.kinds.join(',') : undefined,
        limit: request.limit,
      },
      signal: request.signal,
      // The field shows a 429's notice itself and waits for Retry-After (R-UI-097): no automatic retry.
      noRetry: true,
    });
    return response.body;
  }

  documentation(q: string, project?: string): PageFetcher<DocumentationHit> {
    return this.client.page<DocumentationHit>('/api/v1/search/documentation', cleanQuery({ q, project }));
  }

  files(query: FileSearchQuery): PageFetcher<FileHit> {
    return this.client.page<FileHit>('/api/v1/search/items', cleanQuery(query));
  }
}
