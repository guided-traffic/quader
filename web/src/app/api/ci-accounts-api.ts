import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { seg } from './query';
import { Schema } from './types';

/** An account a user connected at a CI provider, as its user and an administrator see it: never a token (R-AUTH-047). */
export type ConnectedAccount = Schema<'ConnectedAccount'>;
/** A provider connection a user can connect an account at, and whether the user settings offer the section (R-UI-280). */
export type CiProviderChoice = Schema<'CiProviderChoice'>;
export type CiProviderChoices = Schema<'CiProviderChoices'>;
/** A provider connection as an administrator reads it (R-CI-037): read-only, declared in the Helm configuration. */
export type CiProvider = Schema<'CiProvider'>;
/** What the pipeline picker reads at a provider (R-CI-038): one page each, with the cursor of the next. */
export type CiBrowseTenant = Schema<'CiBrowseTenant'>;
export type CiBrowseRepository = Schema<'CiBrowseRepository'>;
export type CiBrowseBranch = Schema<'CiBrowseBranch'>;
export type CiBrowseEnvironment = Schema<'CiBrowseEnvironment'>;
export interface CiBrowsePage<T> {
  readonly items: readonly T[];
  readonly next: string | null;
}
/** The text typed and the page of a list; `signal` cancels the request when a newer text replaces it. */
export interface CiBrowseQuery {
  readonly q?: string;
  readonly cursor?: string | null;
  readonly signal?: AbortSignal;
}

/** Connected accounts at CI providers (identity-and-authentication.md R-AUTH-047) and the provider connections (R-CI-037). */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpCiAccountsApi) })
export abstract class CiAccountsApi {
  abstract offer(): Promise<CiProviderChoices>;
  abstract own(): Promise<readonly ConnectedAccount[]>;
  /** Connects an account with a pasted token, for this sign-in. */
  abstract paste(provider: string, token: string): Promise<ConnectedAccount>;
  abstract disconnectOwn(id: string): Promise<void>;
  abstract ofUser(username: string): Promise<readonly ConnectedAccount[]>;
  abstract disconnectOfUser(username: string, id: string): Promise<void>;
  abstract providers(): Promise<readonly CiProvider[]>;
  /** The picker's lists at the provider with a connected account (R-CI-038); `only` names the one tenant a per-tenant issuer allows. */
  abstract tenants(account: string, query: CiBrowseQuery & { readonly only?: string }): Promise<CiBrowsePage<CiBrowseTenant>>;
  abstract repositories(account: string, tenant: string, query: CiBrowseQuery): Promise<CiBrowsePage<CiBrowseRepository>>;
  abstract branches(account: string, repository: string, query: CiBrowseQuery): Promise<CiBrowsePage<CiBrowseBranch>>;
  abstract environments(account: string, repository: string, query: CiBrowseQuery): Promise<CiBrowsePage<CiBrowseEnvironment>>;
}

/** The query parameters of a browse call: the typed text and the page, each only when set. */
function browseParams(query: CiBrowseQuery, extra: Record<string, string | undefined>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries({ ...extra, q: query.q?.trim() || undefined, cursor: query.cursor ?? undefined })) {
    if (v) out[k] = v;
  }
  return out;
}

@Injectable()
export class HttpCiAccountsApi extends CiAccountsApi {
  private readonly client = inject(ApiClient);

  override async offer(): Promise<CiProviderChoices> {
    return (await this.client.get('/api/v1/users/me/ci-providers')).body;
  }

  override async own(): Promise<readonly ConnectedAccount[]> {
    return (await this.client.get('/api/v1/users/me/ci-accounts')).body.items;
  }

  override async paste(provider: string, token: string): Promise<ConnectedAccount> {
    return (await this.client.post<ConnectedAccount>('/api/v1/users/me/ci-accounts', { provider, token })).body;
  }

  override async disconnectOwn(id: string): Promise<void> {
    await this.client.delete(`/api/v1/users/me/ci-accounts/${seg(id)}`);
  }

  override async ofUser(username: string): Promise<readonly ConnectedAccount[]> {
    return (await this.client.getJson<{ items: ConnectedAccount[] }>(`/api/v1/users/${seg(username)}/ci-accounts`)).body.items;
  }

  override async disconnectOfUser(username: string, id: string): Promise<void> {
    await this.client.delete(`/api/v1/users/${seg(username)}/ci-accounts/${seg(id)}`);
  }

  override async providers(): Promise<readonly CiProvider[]> {
    return (await this.client.get('/api/v1/ci/providers')).body.items;
  }

  private async browse<T>(account: string, list: string, query: CiBrowseQuery, extra: Record<string, string | undefined>): Promise<CiBrowsePage<T>> {
    const path = `/api/v1/users/me/ci-accounts/${seg(account)}/browse/${list}`;
    return (await this.client.getJson<CiBrowsePage<T>>(path, { params: browseParams(query, extra), signal: query.signal, noRetry: true })).body;
  }

  override tenants(account: string, query: CiBrowseQuery & { readonly only?: string }): Promise<CiBrowsePage<CiBrowseTenant>> {
    return this.browse(account, 'tenants', query, { only: query.only });
  }

  override repositories(account: string, tenant: string, query: CiBrowseQuery): Promise<CiBrowsePage<CiBrowseRepository>> {
    return this.browse(account, 'repositories', query, { tenant });
  }

  override branches(account: string, repository: string, query: CiBrowseQuery): Promise<CiBrowsePage<CiBrowseBranch>> {
    return this.browse(account, 'branches', query, { repository });
  }

  override environments(account: string, repository: string, query: CiBrowseQuery): Promise<CiBrowsePage<CiBrowseEnvironment>> {
    return this.browse(account, 'environments', query, { repository });
  }
}
