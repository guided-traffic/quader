import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import type { Page } from './pagination';
import { repositoryUrl } from './refs';
import { Schema } from './types';
import { cleanQuery, seg } from './query';

/**
 * A link to one stored file as the list and the read show it (storage.md R-STOR-112, api-and-ui.md R-API-088): opens the file to whoever
 * holds it, while its creator may publish there, until it is revoked or the file is deleted; `createdByCaller` says whether the caller
 * made it. It has no member for the link itself (Q-API-576).
 */
export type FileLink = Schema<'FileLink'>;
/** A live link with the link itself in `url` and `address`: the answer of its creation and of its creator's `reveal` (Q-API-576). */
export type RevealedFileLink = Schema<'RevealedFileLink'>;
/** `active`, `creatorWithoutAccess`, `revoked`, `fileDeleted`. */
export type FileLinkState = FileLink['state'];

/**
 * The operations on the links of a stored file (tag `items`, R-API-088): every one needs `deploy` on the file's path; a link the caller
 * may not manage answers 404 like a missing one. Making a link and showing it again need a recent sign-in in the browser (storage.md
 * Q-STOR-644, Q-STOR-646): the session's re-authentication answers them as any other such act.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpFileLinksApi) })
export abstract class FileLinksApi {
  /**
   * `GET …/links?path=`: a page of the file's links with their `total`, those nobody revoked first, each half newest first, without the
   * link itself. With `path` null those of the whole repository whose file the caller may publish to, without a `total`; such a page can
   * be short, or empty, while its cursor is set.
   */
  abstract list(repository: string, path: string | null, cursor: string | null, limit: number): Promise<Page<FileLink>>;
  /** `POST …/links?path=`: a new link, with `url` and `address`. */
  abstract create(repository: string, path: string): Promise<RevealedFileLink>;
  /** `POST …/links/{id}/reveal`: the caller's own live link shown again, with `url` and `address`; another's is 403, an ended one 404. */
  abstract reveal(repository: string, id: string): Promise<RevealedFileLink>;
  /** `DELETE …/links/{id}`: revoked for good. */
  abstract revoke(repository: string, id: string): Promise<void>;
}

@Injectable()
export class HttpFileLinksApi extends FileLinksApi {
  private readonly client = inject(ApiClient);

  override async list(repository: string, path: string | null, cursor: string | null, limit: number): Promise<Page<FileLink>> {
    return (await this.client.getJson<Schema<'FileLinkList'>>(`${repositoryUrl(repository)}/links`, { params: cleanQuery({ path, cursor, limit }) })).body;
  }

  override async create(repository: string, path: string): Promise<RevealedFileLink> {
    return (await this.client.post<RevealedFileLink>(`${repositoryUrl(repository)}/links`, undefined, { params: { path } })).body;
  }

  override async reveal(repository: string, id: string): Promise<RevealedFileLink> {
    return (await this.client.post<RevealedFileLink>(`${repositoryUrl(repository)}/links/${seg(id)}/reveal`, undefined)).body;
  }

  override async revoke(repository: string, id: string): Promise<void> {
    await this.client.delete(`${repositoryUrl(repository)}/links/${seg(id)}`);
  }
}
