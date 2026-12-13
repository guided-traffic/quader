import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient, newIdempotencyKey } from './client';
import { seg } from './query';
import { Schema } from './types';

/* The named outbound proxies of the installation (tag `system`, repositories-and-proxy.md R-REPO-037). */

/** A proxy as the API answers it: the password as `{"set": true}` or its reference, never the value. */
export type OutboundProxy = Schema<'OutboundProxy'>;
/** A new proxy. */
export type OutboundProxyInput = Schema<'OutboundProxyInput'>;
/** A JSON merge patch of a proxy: a member left out stays, `password: null` removes the password, `{"set": true}` keeps it. */
export type OutboundProxyPatch = Schema<'OutboundProxyPatch'>;
/** The scopes a proxy can be the default for. */
export type OutboundProxyScope = 'repositories' | 'system';

/** A proxy read with its `ETag`, which a patch and a delete send back (R-API-012). */
export interface LoadedOutboundProxy {
  readonly proxy: OutboundProxy;
  readonly etag: string;
}

/**
 * The outbound proxies (`settings:read` to read, `settings:write` to write). A refusal is an `ApiError`: `409 proxy_default_taken`
 * when another proxy is the default of a scope, `409 proxy_in_use` with the remote repositories that name it.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpOutboundProxiesApi) })
export abstract class OutboundProxiesApi {
  /** Every proxy, by name. */
  abstract list(): Promise<readonly OutboundProxy[]>;
  abstract get(name: string): Promise<LoadedOutboundProxy>;
  abstract create(input: OutboundProxyInput): Promise<LoadedOutboundProxy>;
  abstract update(name: string, patch: OutboundProxyPatch, etag: string): Promise<LoadedOutboundProxy>;
  abstract remove(name: string, etag: string): Promise<void>;
}

const PROXIES = '/api/v1/system/outbound-proxies';

@Injectable()
export class HttpOutboundProxiesApi extends OutboundProxiesApi {
  private readonly client = inject(ApiClient);

  private loaded(res: { readonly body: OutboundProxy; readonly etag?: string | null }): LoadedOutboundProxy {
    return { proxy: res.body, etag: res.etag ?? `"${res.body.revision}"` };
  }

  async list(): Promise<readonly OutboundProxy[]> {
    return (await this.client.getJson<{ readonly items: readonly OutboundProxy[] }>(PROXIES)).body.items;
  }

  async get(name: string): Promise<LoadedOutboundProxy> {
    return this.loaded(await this.client.getJson<OutboundProxy>(`${PROXIES}/${seg(name)}`));
  }

  async create(input: OutboundProxyInput): Promise<LoadedOutboundProxy> {
    return this.loaded(await this.client.post<OutboundProxy>(PROXIES, input, { idempotencyKey: newIdempotencyKey() }));
  }

  async update(name: string, patch: OutboundProxyPatch, etag: string): Promise<LoadedOutboundProxy> {
    return this.loaded(await this.client.patch<OutboundProxy>(`${PROXIES}/${seg(name)}`, patch, etag));
  }

  async remove(name: string, etag: string): Promise<void> {
    await this.client.delete(`${PROXIES}/${seg(name)}`, { etag });
  }
}
