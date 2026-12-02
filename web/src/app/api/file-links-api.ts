import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { repositoryUrl } from './refs';
import { Schema } from './types';
import { seg } from './query';

/**
 * A link to one stored file (storage.md R-STOR-112, api-and-ui.md R-API-088): opens the file to whoever holds it until it is revoked or
 * the file is deleted. `url` and `address` carry the link itself only in the answer of its creation and of `get` while it is live.
 */
export type FileLink = Schema<'FileLink'>;
/** `active`, `revoked`, `fileDeleted`. */
export type FileLinkState = FileLink['state'];

/**
 * The operations on the links of a stored file (tag `items`, R-API-088): every one needs `deploy` on the file's path; a link the caller
 * may not manage answers 404 like a missing one.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpFileLinksApi) })
export abstract class FileLinksApi {
  /** `GET …/links?path=`: the file's links, newest first, without the link itself. */
  abstract list(repository: string, path: string): Promise<readonly FileLink[]>;
  /** `POST …/links?path=`: a new link, with `url` and `address`. */
  abstract create(repository: string, path: string): Promise<FileLink>;
  /** `GET …/links/{id}`: the link shown again, with `url` and `address` while it is live. */
  abstract get(repository: string, id: string): Promise<FileLink>;
  /** `DELETE …/links/{id}`: revoked for good. */
  abstract revoke(repository: string, id: string): Promise<void>;
}

@Injectable()
export class HttpFileLinksApi extends FileLinksApi {
  private readonly client = inject(ApiClient);

  override async list(repository: string, path: string): Promise<readonly FileLink[]> {
    return (await this.client.getJson<Schema<'FileLinkList'>>(`${repositoryUrl(repository)}/links`, { params: { path } })).body.items;
  }

  override async create(repository: string, path: string): Promise<FileLink> {
    return (await this.client.post<FileLink>(`${repositoryUrl(repository)}/links`, undefined, { params: { path } })).body;
  }

  override async get(repository: string, id: string): Promise<FileLink> {
    return (await this.client.getJson<FileLink>(`${repositoryUrl(repository)}/links/${seg(id)}`)).body;
  }

  override async revoke(repository: string, id: string): Promise<void> {
    await this.client.delete(`${repositoryUrl(repository)}/links/${seg(id)}`);
  }
}
