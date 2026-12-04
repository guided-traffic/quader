import { CiAccountsApi, CiProvider, CiProviderChoices, ConnectedAccount } from '../ci-accounts-api';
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

/** The connected accounts of the specs: one GitHub account; a GitHub app and a Forgejo connection to connect at. */
export class FakeCiAccountsApi extends CiAccountsApi {
  readonly calls: string[] = [];
  accounts: ConnectedAccount[] = [sampleAccount()];
  offerResult: CiProviderChoices = {
    offered: true,
    items: [
      { name: 'github', kind: 'github', webUrl: 'https://github.com', connect: 'app', startUrl: '/auth/connect/github/start', revocable: true, revokePage: 'https://github.com/settings/apps/authorizations' },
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
}
