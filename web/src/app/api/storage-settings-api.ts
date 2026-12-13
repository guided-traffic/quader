import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Schema } from './types';

/** The settings of the installation's storage (storage.md R-STOR-029, R-STOR-022): the capacity guard and the trash can. */
export type StorageSettings = Schema<'StorageSettings'>;
/** The capacity guard: its levels in percent, which the Helm configuration declares, the stated capacity, the stored bytes and the state. */
export type StorageCapacitySettings = Schema<'StorageCapacitySettings'>;
/** The trash can: whether a deletion goes there, and the days an entry stays (Q-STOR-749). */
export type StorageTrashSettings = Schema<'StorageTrashSettings'>;

/** The settings with the `ETag` they were read or written with (R-API-012). */
export interface LoadedStorageSettings {
  readonly settings: StorageSettings;
  readonly etag: string;
}

/**
 * The installation's storage settings (`/api/v1/settings/storage`, tag `storage`): read by holders of `settings:read`, the document
 * replaced by holders of `settings:write` under the loaded `ETag` (`412` when another write came first); a level the Helm configuration
 * declares answers `409 managed_by_config` when changed. A refusal is an `ApiError`.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpStorageSettingsApi) })
export abstract class StorageSettingsApi {
  abstract get(): Promise<LoadedStorageSettings>;
  abstract put(settings: StorageSettings, etag: string): Promise<LoadedStorageSettings>;
}

@Injectable()
export class HttpStorageSettingsApi extends StorageSettingsApi {
  private readonly client = inject(ApiClient);

  async get(): Promise<LoadedStorageSettings> {
    const r = await this.client.getJson<StorageSettings>('/api/v1/settings/storage');
    return { settings: r.body, etag: r.etag ?? '' };
  }

  async put(settings: StorageSettings, etag: string): Promise<LoadedStorageSettings> {
    const r = await this.client.put<StorageSettings>('/api/v1/settings/storage', settings, etag);
    return { settings: r.body, etag: r.etag ?? '' };
  }
}
