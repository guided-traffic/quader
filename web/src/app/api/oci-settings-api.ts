import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Schema } from './types';

/** The installation's retention of untagged images (formats/oci.md R-OCI-018): days, and whether the Helm configuration declares it. */
export type OciInstanceSettings = Schema<'OciInstanceSettings'>;

/**
 * The installation's OCI settings (`/api/v1/settings/oci`, tag `storage`): read by holders of `settings:read`, changed by holders of
 * `settings:write`; a value the Helm configuration declares answers `409 managed_by_config`. A refusal is an `ApiError`.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpOciSettingsApi) })
export abstract class OciSettingsApi {
  abstract get(): Promise<OciInstanceSettings>;
  abstract put(days: number): Promise<OciInstanceSettings>;
}

@Injectable()
export class HttpOciSettingsApi extends OciSettingsApi {
  private readonly client = inject(ApiClient);

  async get(): Promise<OciInstanceSettings> {
    return (await this.client.getJson<OciInstanceSettings>('/api/v1/settings/oci')).body;
  }

  async put(days: number): Promise<OciInstanceSettings> {
    return (await this.client.putJson<OciInstanceSettings>('/api/v1/settings/oci', { untaggedManifestRetentionDays: days })).body;
  }
}
