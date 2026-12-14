import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Schema } from './types';

/** The global offline mode of remote repositories (repositories-and-proxy.md R-REPO-031): the runtime switch and the configuration's key. */
export type ProxyOfflineSwitch = Schema<'ProxyOfflineSwitch'>;
/** A change of the runtime switch: on or off, and why. */
export type ProxyOfflineSwitchInput = Schema<'ProxyOfflineSwitchInput'>;

/** The switch with the `ETag` it was read or written with (R-API-012). */
export interface LoadedProxyOffline {
  readonly state: ProxyOfflineSwitch;
  readonly etag: string;
}

/**
 * The runtime offline switch (`/api/v1/system/proxy-offline`, tag `system`): read by holders of `settings:read`, changed by holders of
 * `settings:write` under the loaded `ETag` (`412` when another write came first); switching it off while the configuration's
 * `proxy.global_offline` is on answers `409 offline_by_configuration`. A refusal is an `ApiError`.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpProxyOfflineApi) })
export abstract class ProxyOfflineApi {
  abstract get(): Promise<LoadedProxyOffline>;
  abstract put(input: ProxyOfflineSwitchInput, etag: string): Promise<LoadedProxyOffline>;
}

@Injectable()
export class HttpProxyOfflineApi extends ProxyOfflineApi {
  private readonly client = inject(ApiClient);

  async get(): Promise<LoadedProxyOffline> {
    const r = await this.client.getJson<ProxyOfflineSwitch>('/api/v1/system/proxy-offline');
    return { state: r.body, etag: r.etag ?? '' };
  }

  async put(input: ProxyOfflineSwitchInput, etag: string): Promise<LoadedProxyOffline> {
    const r = await this.client.put<ProxyOfflineSwitch>('/api/v1/system/proxy-offline', input, etag);
    return { state: r.body, etag: r.etag ?? '' };
  }
}
