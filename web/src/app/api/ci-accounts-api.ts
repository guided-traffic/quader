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
}
