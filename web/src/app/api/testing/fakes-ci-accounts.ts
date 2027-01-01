import { Injectable } from '@angular/core';
import {
  CiAccountsApi,
  CiBrowseBranch,
  CiBrowseEnvironment,
  CiBrowsePage,
  CiBrowseQuery,
  CiBrowseRepository,
  CiBrowseTenant,
  CiProvider,
  CiProviderChoices,
  ConnectedAccount,
} from '../ci-accounts-api';
import { ApiError } from '../problem';

/** A connected account of the fakes: GitHub through the app, active in this sign-in. */
export function sampleAccount(over: Partial<ConnectedAccount> = {}): ConnectedAccount {
  return {
    id: '00000000-0000-7000-8000-0000000000a1',
    provider: 'github',
    kind: 'github',
    webUrl: 'https://github.com',
    providerAccountId: '583231',
    login: 'octo-alice',
    how: 'app',
    connectedAt: '2026-12-04T08:10:00Z',
    lastUsedAt: '2026-12-04T08:12:00Z',
    activeUntil: '2026-12-04T16:10:00Z',
    sessions: 1,
    revocable: true,
    revokePage: 'https://github.com/settings/apps/authorizations',
    ...over,
  };
}

/** A new sign-in in another tab: the server's offer carries the key of the new session from now on. */
export function renewOffer(api: FakeCiAccountsApi): void {
  const items = api.offerResult.items.map((p) => ({ ...p, startUrl: p.startUrl?.replace('of-this-session', 'of-the-new-session') ?? null }));
  api.offerResult = { ...api.offerResult, items };
}

/** The connected accounts of the specs: one GitHub account; a GitHub app and a Forgejo connection to connect at. */
@Injectable()
export class FakeCiAccountsApi extends CiAccountsApi {
  readonly calls: string[] = [];
  accounts: ConnectedAccount[] = [sampleAccount()];
  offerResult: CiProviderChoices = {
    offered: true,
    items: [
      { name: 'github', kind: 'github', webUrl: 'https://github.com', connect: 'app', startUrl: '/auth/connect/github/start?key=of-this-session', revocable: true, revokePage: 'https://github.com/settings/apps/authorizations' },
      { name: 'forge', kind: 'forgejo', webUrl: 'https://code.example.com', connect: 'token', startUrl: null, revocable: false, revokePage: 'https://code.example.com/user/settings/applications' },
    ],
  };
  providerList: CiProvider[] = [
    {
      name: 'github', kind: 'github', webUrl: 'https://github.com', apiUrl: 'https://api.github.com', clientId: 'Iv23liQuader', connect: 'app',
      callbackUrl: 'https://quader.example.com/auth/connect/github/callback', revocable: true, caBundleRef: null, useOutboundProxy: false,
      accounts: 1, source: 'configuration',
    },
  ];
  /** The next call fails with this error. */
  failure: ApiError | null = null;

  private fail(): void {
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
  }

  override async offer(): Promise<CiProviderChoices> {
    return this.offerResult;
  }

  override async own(): Promise<readonly ConnectedAccount[]> {
    this.fail();
    return this.accounts;
  }

  override async paste(provider: string, token: string): Promise<ConnectedAccount> {
    this.fail();
    this.calls.push(`paste ${provider} ${token.length}`);
    const a = sampleAccount({ id: '00000000-0000-7000-8000-0000000000a2', provider, kind: 'forgejo', how: 'token', login: 'alice-fj', revocable: false });
    this.accounts = [...this.accounts, a];
    return a;
  }

  override async disconnectOwn(id: string): Promise<void> {
    this.fail();
    this.calls.push(`disconnect ${id}`);
    this.accounts = this.accounts.filter((a) => a.id !== id);
  }

  override async ofUser(username: string): Promise<readonly ConnectedAccount[]> {
    this.fail();
    this.calls.push(`of ${username}`);
    return this.accounts.map((a) => ({ ...a, activeUntil: null }));
  }

  override async disconnectOfUser(username: string, id: string): Promise<void> {
    this.fail();
    this.calls.push(`disconnect ${username} ${id}`);
    this.accounts = this.accounts.filter((a) => a.id !== id);
  }

  override async providers(): Promise<readonly CiProvider[]> {
    this.fail();
    return this.providerList;
  }

  /** The corpus of the picker's lists (R-CI-038): pages of two, the typed text filters by name. */
  tenantList: CiBrowseTenant[] = [
    { id: '9001', name: 'acme', kind: 'organization', key: '1:acme' },
    { id: '583231', name: 'octo-alice', kind: 'user', key: '2:octo-alice' },
  ];
  repositoryList: CiBrowseRepository[] = [
    { id: '812734', path: 'acme/app', key: 'acme/app', private: true, defaultBranch: 'main' },
    { id: '812735', path: 'acme/infra', key: 'acme/infra', private: true, defaultBranch: 'main' },
    { id: '812736', path: 'acme/web', key: 'acme/web', private: false, defaultBranch: 'main' },
  ];
  branchList: CiBrowseBranch[] = [
    { name: 'main', protected: true },
    { name: 'release/1.x', protected: true },
    { name: 'feature/login', protected: false },
  ];
  environmentList: CiBrowseEnvironment[] = [{ name: 'production' }, { name: 'staging' }];

  private page<T>(list: readonly T[], name: (t: T) => string, query: CiBrowseQuery, call: string): CiBrowsePage<T> {
    this.fail();
    this.calls.push(`${call} ${query.q ?? ''} ${query.cursor ?? ''}`.trim());
    const q = (query.q ?? '').toLowerCase();
    const found = list.filter((t) => name(t).toLowerCase().includes(q));
    const from = query.cursor ? Number(query.cursor) : 0;
    const next = from + 2 < found.length ? String(from + 2) : null;
    return { items: found.slice(from, from + 2), next };
  }

  override async tenants(account: string, query: CiBrowseQuery & { readonly only?: string }): Promise<CiBrowsePage<CiBrowseTenant>> {
    const list = query.only ? this.tenantList.filter((t) => t.name === query.only) : this.tenantList;
    return this.page(list, (t) => t.name, query, `tenants ${account}`);
  }

  override async repositories(account: string, tenant: string, query: CiBrowseQuery): Promise<CiBrowsePage<CiBrowseRepository>> {
    return this.page(this.repositoryList, (r) => r.path, query, `repositories ${tenant}`);
  }

  override async branches(account: string, repository: string, query: CiBrowseQuery): Promise<CiBrowsePage<CiBrowseBranch>> {
    return this.page(this.branchList, (b) => b.name, query, `branches ${repository}`);
  }

  override async environments(account: string, repository: string, query: CiBrowseQuery): Promise<CiBrowsePage<CiBrowseEnvironment>> {
    return this.page(this.environmentList, (e) => e.name, query, `environments ${repository}`);
  }
}
