import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Schema } from './types';

/** `GET`, `PATCH /api/v1/settings/auth` (R-AUTH-040). The runtime members are writable, the rest is read-only. */
export type AuthSettings = Schema<'AuthSettings'>;
export type AuthSettingsPatch = Schema<'AuthSettingsPatch'>;
/** The read-only status block (R-AUTH-040), which the page reads again while it is seen (R-UI-213). */
export type AuthSettingsStatus = Schema<'AuthSettingsStatus'>;
/** SCIM provisioning's part of it (R-AUTH-039). */
export type AuthSettingsScim = Schema<'AuthSettingsScim'>;
/** The SCIM connector's token as `POST /api/v1/settings/auth/scim/token` answers it: the value is in this answer only (Q-AUTH-661). */
export type ScimTokenIssued = Schema<'ScimTokenIssued'>;

export interface LoadedAuthSettings {
  readonly settings: AuthSettings;
  readonly etag: string;
}

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpAuthSettingsApi) })
export abstract class AuthSettingsApi {
  abstract load(): Promise<LoadedAuthSettings>;
  /** Merge patch with the loaded `ETag` (R-API-012); recent authentication applies. */
  abstract patch(patch: AuthSettingsPatch, etag: string): Promise<LoadedAuthSettings>;
  /** Issues the SCIM connector's token, replacing a live one (R-AUTH-039, Q-AUTH-661); recent authentication applies. */
  abstract issueScimToken(): Promise<ScimTokenIssued>;
}

@Injectable()
export class HttpAuthSettingsApi extends AuthSettingsApi {
  private readonly client = inject(ApiClient);
  private readonly url = '/api/v1/settings/auth';

  override async load(): Promise<LoadedAuthSettings> {
    const r = await this.client.get(this.url);
    return { settings: r.body, etag: r.etag ?? '' };
  }

  override async patch(patch: AuthSettingsPatch, etag: string): Promise<LoadedAuthSettings> {
    const r = await this.client.patch<AuthSettings>(this.url, patch, etag);
    return { settings: r.body, etag: r.etag ?? '' };
  }

  override async issueScimToken(): Promise<ScimTokenIssued> {
    return (await this.client.post<ScimTokenIssued>(`${this.url}/scim/token`)).body;
  }
}
