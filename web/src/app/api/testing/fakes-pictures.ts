import { Injectable, Provider, inject } from '@angular/core';
import type { Avatar } from '../identity-api';
import { PictureAccess, PicturesApi } from '../pictures-api';
import { ProjectsApi } from '../projects-api';
import { RepositoriesApi, refOf } from '../repositories-api';
import { FakeRepositoriesApi } from './fakes-catalog';
import { FakeProjectsApi } from './fakes-projects';

/** In-memory fake of the icons of projects and repositories (R-API-055): a write changes the owner's `avatarUrl` in its own fake. */
@Injectable()
export class FakePicturesApi extends PicturesApi {
  private readonly projects = inject(ProjectsApi) as FakeProjectsApi;
  private readonly repositories = inject(RepositoriesApi) as FakeRepositoriesApi;

  /** Every call, for assertions: `set projects/web 1 0.5 0.5`. */
  readonly calls: string[] = [];
  /** The digest of the next icon: a new image has a new one. */
  private counter = 0;

  override project(key: string): PictureAccess {
    return this.of(`projects/${key}`, (avatarUrl) => {
      this.projects.projects = this.projects.projects.map((p) => (p.key === key ? { ...p, avatarUrl } : p));
    });
  }

  override repository(ref: string): PictureAccess {
    return this.of(`repositories/${ref}`, (avatarUrl) => {
      this.repositories.repositories = this.repositories.repositories.map((r) => (refOf(r) === ref ? { ...r, avatarUrl } : r));
    });
  }

  private of(owner: string, store: (avatarUrl: string | null) => void): PictureAccess {
    const make = (cut: Avatar['cut']): Avatar => {
      this.counter += 1;
      const url = `/api/v1/${owner}/avatar/${this.counter}`;
      store(url);
      return { url, cut, width: 640, height: 480 };
    };
    return {
      read: async () => ({ value: { url: `/api/v1/${owner}/avatar/0`, cut: { zoom: 2, x: 0.5, y: 0.5 }, width: 640, height: 480 }, etag: '"1"' }),
      source: async () => new Blob([new Uint8Array(8)], { type: 'image/png' }),
      set: async (_image, cut) => {
        this.calls.push(`set ${owner} ${cut.zoom} ${cut.x} ${cut.y}`);
        return make(cut);
      },
      recut: async (cut, etag) => {
        this.calls.push(`recut ${owner} ${etag} ${cut.zoom} ${cut.x} ${cut.y}`);
        return make(cut);
      },
      remove: async () => {
        this.calls.push(`remove ${owner}`);
        store(null);
      },
    };
  }
}

export function providePictureFakes(): Provider[] {
  return [{ provide: PicturesApi, useClass: FakePicturesApi }];
}
