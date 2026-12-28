import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient, newIdempotencyKey } from './client';
import { seg } from './query';
import { Schema } from './types';
import { repositoryBase } from './upstream-catalogue-api';

/* Properties of files and folders and the administrator's property sets (tag `properties`, storage.md R-STOR-020, R-STOR-021). */

/** The properties of a file or folder: each key with its values, the reserved namespaces, and the member a virtual repository read. */
export type ItemProperties = Schema<'ItemProperties'>;
/** A property set as the API answers it. */
export type PropertySet = Schema<'PropertySet'>;
/** A set as a repository shows it, one of its own or one it can choose: the set's repositories are not named. */
export type RepositoryPropertySet = Schema<'RepositoryPropertySet'>;
/** How many items a recursive change writes: the item and what is below it, `tooMany` past the `limit` of one change. */
export type ItemPropertiesReach = Schema<'ItemPropertiesReach'>;
/** A property set as a create or a replace sends it. */
export type PropertySetInput = Schema<'PropertySetInput'>;
/** One property of a set: its key, its value type (`any`, `single`, `multi`), its default and its allowed values. */
export type PropertyDefinition = Schema<'PropertyDefinition'>;
export type PropertyValueType = PropertyDefinition['valueType'];

/** A change of an item's properties: a key with its new values, or `null` to remove it (RFC 7396). */
export type PropertiesPatch = Readonly<Record<string, readonly string[] | null>>;

/** A set read with its `ETag`, which a replace and a delete send back (R-API-012). */
export interface LoadedPropertySet {
  readonly set: PropertySet;
  readonly etag: string;
}

/**
 * The properties API: an item's properties (`read` to read, `annotate` to change, decided by the server on the path), a repository's
 * sets (`read`, `manage` to choose them) and the administrator's sets (`repositories:read-config`, `repositories:write-config`). A
 * refusal is an `ApiError`.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpPropertiesApi) })
export abstract class PropertiesApi {
  /** `GET …/properties?path=`: every key of the item, the reserved ones included. */
  abstract read(repository: string, path: string): Promise<ItemProperties>;
  /** `PATCH …/properties?path=&recursive=`: a merge patch; `recursive` changes every item below a folder too. */
  abstract change(repository: string, path: string, patch: PropertiesPatch, recursive: boolean): Promise<void>;
  /** `GET …/properties/reach?path=`: how many items `change` with `recursive` writes now, refused as the change is (Q-STOR-51501). */
  abstract reach(repository: string, path: string): Promise<ItemPropertiesReach>;
  /** The sets assigned to a repository, with their definitions: what the editor offers. */
  abstract repositorySets(repository: string): Promise<readonly RepositoryPropertySet[]>;
  /** Replaces the sets assigned to a repository by `names`; answers them. */
  abstract setRepositorySets(repository: string, names: readonly string[]): Promise<readonly RepositoryPropertySet[]>;
  /** Every set of the installation as the repository can choose it; needs `manage` on the repository (Q-STOR-51500). */
  abstract availableSets(repository: string): Promise<readonly RepositoryPropertySet[]>;
  /** Every set of the installation, by name, with its repositories. */
  abstract sets(): Promise<readonly PropertySet[]>;
  abstract set(name: string): Promise<LoadedPropertySet>;
  abstract create(input: PropertySetInput): Promise<LoadedPropertySet>;
  abstract replace(name: string, input: PropertySetInput, etag: string): Promise<LoadedPropertySet>;
  abstract remove(name: string, etag: string): Promise<void>;
}

const SETS = '/api/v1/property-sets';

@Injectable()
export class HttpPropertiesApi extends PropertiesApi {
  private readonly client = inject(ApiClient);

  private loaded(res: { readonly body: PropertySet; readonly etag?: string | null }): LoadedPropertySet {
    return { set: res.body, etag: res.etag ?? `"${res.body.revision}"` };
  }

  async read(repository: string, path: string): Promise<ItemProperties> {
    return (await this.client.getJson<ItemProperties>(`${repositoryBase(repository)}/properties`, { params: { path } })).body;
  }

  async change(repository: string, path: string, patch: PropertiesPatch, recursive: boolean): Promise<void> {
    await this.client.mergePatch<void>(`${repositoryBase(repository)}/properties`, patch, { path, ...(recursive ? { recursive: true } : {}) });
  }

  async reach(repository: string, path: string): Promise<ItemPropertiesReach> {
    return (await this.client.getJson<ItemPropertiesReach>(`${repositoryBase(repository)}/properties/reach`, { params: { path } })).body;
  }

  async availableSets(repository: string): Promise<readonly RepositoryPropertySet[]> {
    return (await this.client.getJson<{ readonly items: readonly RepositoryPropertySet[] }>(`${repositoryBase(repository)}/property-sets/available`)).body.items;
  }

  async repositorySets(repository: string): Promise<readonly RepositoryPropertySet[]> {
    return (await this.client.getJson<{ readonly items: readonly RepositoryPropertySet[] }>(`${repositoryBase(repository)}/property-sets`)).body.items;
  }

  async setRepositorySets(repository: string, names: readonly string[]): Promise<readonly RepositoryPropertySet[]> {
    return (await this.client.putJson<{ readonly items: readonly RepositoryPropertySet[] }>(`${repositoryBase(repository)}/property-sets`, { sets: names })).body
      .items;
  }

  async sets(): Promise<readonly PropertySet[]> {
    return (await this.client.getJson<{ readonly items: readonly PropertySet[] }>(SETS)).body.items;
  }

  async set(name: string): Promise<LoadedPropertySet> {
    return this.loaded(await this.client.getJson<PropertySet>(`${SETS}/${seg(name)}`));
  }

  async create(input: PropertySetInput): Promise<LoadedPropertySet> {
    return this.loaded(await this.client.post<PropertySet>(SETS, input, { idempotencyKey: newIdempotencyKey() }));
  }

  async replace(name: string, input: PropertySetInput, etag: string): Promise<LoadedPropertySet> {
    return this.loaded(await this.client.put<PropertySet>(`${SETS}/${seg(name)}`, input, etag));
  }

  async remove(name: string, etag: string): Promise<void> {
    await this.client.delete(`${SETS}/${seg(name)}`, { etag });
  }
}
