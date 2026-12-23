import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import type { Avatar } from './identity-api';
import { seg } from './query';
import { Versioned, repositoryUrl } from './repositories-api';

/** The calls of one owner's picture (R-API-055): a user's own, a project's or a repository's. */
export interface PictureAccess {
  /** The picture with its cut; a 404 without one. */
  read(): Promise<Versioned<Avatar>>;
  /** The whole picture, as it was sent. */
  source(): Promise<Blob>;
  set(image: Blob, cut: Avatar['cut']): Promise<Avatar>;
  recut(cut: Avatar['cut'], etag: string): Promise<Avatar>;
  /** Removes the picture; also when there is none. */
  remove(): Promise<void>;
}

/** The icons of projects and repositories (R-API-055), for whoever may change them; a user's avatar is `IdentityApi`'s. */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpPicturesApi) })
export abstract class PicturesApi {
  abstract project(key: string): PictureAccess;
  /** `ref` is the qualified name `<project>/<key>`. */
  abstract repository(ref: string): PictureAccess;
}

@Injectable()
export class HttpPicturesApi extends PicturesApi {
  private readonly client = inject(ApiClient);

  override project(key: string): PictureAccess {
    return this.at(`/api/v1/projects/${seg(key)}/avatar`);
  }

  override repository(ref: string): PictureAccess {
    return this.at(`${repositoryUrl(ref)}/avatar`);
  }

  private at(url: string): PictureAccess {
    return {
      read: async () => {
        const r = await this.client.getJson<Avatar>(url);
        return { value: r.body, etag: r.etag ?? '' };
      },
      source: async () => (await this.client.getBlob(`${url}/source`)).body,
      set: async (image, { zoom, x, y }) => (await this.client.putBlob<Avatar>(url, image, { zoom, x, y })).body,
      recut: async (cut, etag) => (await this.client.patch<Avatar>(url, { cut }, etag)).body,
      remove: async () => {
        await this.client.delete(url);
      },
    };
  }
}
