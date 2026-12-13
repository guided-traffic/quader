import { Injectable, Provider } from '@angular/core';
import { LoadedOutboundProxy, OutboundProxiesApi, OutboundProxy, OutboundProxyInput, OutboundProxyPatch } from '../outbound-proxies-api';
import { ApiError } from '../problem';

/** A stored proxy: the company's egress proxy with a password, the default of remote repositories. */
export function outboundProxy(over: Partial<OutboundProxy> = {}): OutboundProxy {
  return {
    name: 'corp-egress',
    proxyUrl: 'http://egress.corp.example:3128',
    username: 'quader',
    password: { set: true },
    bypassHosts: [],
    defaultScopes: ['repositories'],
    repositories: [],
    revision: 1,
    createdAt: '2026-12-01T09:00:00Z',
    updatedAt: '2026-12-06T10:00:00Z',
    ...over,
  };
}

/**
 * The outbound proxies in memory: a list, a create that refuses a second default of a scope (`409 proxy_default_taken`), a patch that
 * needs the loaded `ETag`, a delete that refuses a proxy a repository names (`409 proxy_in_use`). `failure` makes the next call fail.
 */
@Injectable()
export class FakeOutboundProxiesApi extends OutboundProxiesApi {
  proxies: OutboundProxy[] = [outboundProxy()];
  failure: ApiError | null = null;
  readonly calls: { op: string; name?: string; body?: unknown }[] = [];

  private fail(): void {
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
  }

  private find(name: string): OutboundProxy {
    const p = this.proxies.find((x) => x.name === name);
    if (!p) throw new ApiError(404, { code: 'not_found', detail: 'The outbound proxy does not exist.' }, null);
    return p;
  }

  private checkDefaults(name: string, scopes: readonly string[]): void {
    const taken = this.proxies.find((p) => p.name !== name && p.defaultScopes.some((s) => scopes.includes(s)));
    if (taken) throw new ApiError(409, { code: 'proxy_default_taken', detail: `The proxy ${taken.name} is the default already.` }, null);
  }

  async list(): Promise<readonly OutboundProxy[]> {
    this.calls.push({ op: 'list' });
    this.fail();
    return this.proxies;
  }

  async get(name: string): Promise<LoadedOutboundProxy> {
    this.fail();
    const p = this.find(name);
    return { proxy: p, etag: `"${p.revision}"` };
  }

  async create(input: OutboundProxyInput): Promise<LoadedOutboundProxy> {
    this.calls.push({ op: 'create', body: input });
    this.fail();
    this.checkDefaults(input.name, input.defaultScopes ?? []);
    const p = outboundProxy({
      name: input.name,
      proxyUrl: input.proxyUrl,
      username: input.username ?? '',
      password: input.password ? { set: true } : null,
      bypassHosts: [...(input.bypassHosts ?? [])],
      defaultScopes: [...(input.defaultScopes ?? [])],
    });
    this.proxies = [...this.proxies, p];
    return { proxy: p, etag: '"1"' };
  }

  async update(name: string, patch: OutboundProxyPatch, etag: string): Promise<LoadedOutboundProxy> {
    this.calls.push({ op: 'update', name, body: patch });
    this.fail();
    const old = this.find(name);
    if (etag !== `"${old.revision}"`) throw new ApiError(412, { code: 'precondition_failed', detail: 'The proxy changed.' }, null);
    if (patch.defaultScopes) this.checkDefaults(name, patch.defaultScopes);
    const p: OutboundProxy = {
      ...old,
      ...(patch.proxyUrl !== undefined ? { proxyUrl: patch.proxyUrl } : {}),
      ...(patch.username !== undefined ? { username: patch.username } : {}),
      ...(patch.password === null ? { password: null } : patch.password ? { password: { set: true } } : {}),
      ...(patch.bypassHosts ? { bypassHosts: [...patch.bypassHosts] } : {}),
      ...(patch.defaultScopes ? { defaultScopes: [...patch.defaultScopes] } : {}),
      revision: old.revision + 1,
    };
    this.proxies = this.proxies.map((x) => (x.name === name ? p : x));
    return { proxy: p, etag: `"${p.revision}"` };
  }

  async remove(name: string): Promise<void> {
    this.calls.push({ op: 'remove', name });
    this.fail();
    const p = this.find(name);
    if (p.repositories.length > 0) {
      throw new ApiError(409, { code: 'proxy_in_use', detail: `Remote repositories name the proxy: ${p.repositories.join(', ')}.` }, null);
    }
    this.proxies = this.proxies.filter((x) => x.name !== name);
  }
}

/** The fake of the outbound proxies; `provideFakeApis` spreads it. */
export function provideOutboundProxiesFakes(): Provider[] {
  return [{ provide: OutboundProxiesApi, useClass: FakeOutboundProxiesApi }];
}
