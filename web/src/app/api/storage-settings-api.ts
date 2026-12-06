import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Schema } from './types';

/** The settings of the installation's storage (storage.md R-STOR-029): the capacity guard. */
export type StorageSettings = Schema<'StorageSettings'>;
/** The capacity guard: its levels in percent, which the Helm configuration declares, the stated capacity, the stored bytes and the state. */
export type StorageCapacitySettings = Schema<'StorageCapacitySettings'>;

/**
 * The installation's storage settings (`/api/v1/settings/storage`, tag `storage`): read by holders of `settings:read`, the levels
 * changed by holders of `settings:write`; a level the Helm configuration declares answers `409 managed_by_config` when changed. A
 * refusal is an `ApiError`.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpStorageSettingsApi) })
export abstract class StorageSettingsApi {
  abstract get(): Promise<StorageSettings>;
  abstract put(warnPercent: number, limitPercent: number): Promise<StorageSettings>;
}

@Injectable()
export class HttpStorageSettingsApi extends StorageSettingsApi {
  private readonly client = inject(ApiClient);

  async get(): Promise<StorageSettings> {
    return (await this.client.getJson<StorageSettings>('/api/v1/settings/storage')).body;
  }

  async put(warnPercent: number, limitPercent: number): Promise<StorageSettings> {
    return (await this.client.putJson<StorageSettings>('/api/v1/settings/storage', { capacity: { warnPercent, limitPercent } })).body;
  }
}
