import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { PageFetcher } from './pagination';
import { cleanQuery, seg } from './query';
import { serviceAccountUrl } from './identity-api';
import { Schema } from './types';

/*
 * Tokens (R-AUTH-022 to R-AUTH-032; docs/developer/identity.md). A created or rotated token
 * carries its value once: callers keep it in a component signal and nowhere else (R-UI-043). A service-account token is a secret
 * of a technical token, created through `TechnicalTokensApi` (R-AUTH-045) and rotated and revoked here.
 */

export type Token = Schema<'Token'>;
export type TokenCreated = Schema<'TokenCreated'>;
export type TokenWarning = Schema<'TokenWarning'>;
export type TokenScopeValidation = Schema<'TokenScopeValidation'>;
export type TokenScopeCheck = Schema<'TokenScopeCheck'>;
export type TokenScopeAccount = Schema<'TokenScopeAccount'>;
export type TokenScope = Schema<'TokenScope'>;
export type TokenScopeGrant = Schema<'TokenScopeGrant'>;
export type CreateTokenRequest = Schema<'CreateTokenRequest'>;
export type RevokedToken = Schema<'RevokedToken'>;

export interface TokenFilters {
  /** `me`, a username or `sa:<name>` (`sa:<project>/<name>`, `sa:<project>/<repository>/<name>`). */
  readonly owner?: string;
  readonly type?: Token['type'];
  readonly state?: Token['state'] | 'all';
  readonly expiresBefore?: string;
  readonly lastUsedBefore?: string;
}

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpTokensApi) })
export abstract class TokensApi {
  abstract list(filters: TokenFilters): PageFetcher<Token>;
  /** One token (`GET /api/v1/tokens/{id}`): the audit log names a token it filters by by its description (R-UI-037). */
  abstract get(id: string): Promise<Token>;
  /** For the caller (`POST /tokens`); `ownerName` is only the caller's own name (no impersonation). */
  abstract create(request: CreateTokenRequest, idempotencyKey: string): Promise<TokenCreated>;
  abstract rotate(id: string, overlapSeconds: number, idempotencyKey: string): Promise<TokenCreated>;
  /**
   * `POST /authz/validate-token-scope` (Q-AUTHZ-459): the warnings a create with this scope would answer with, asked while the form
   * is filled in; nothing is stored. They count the repositories the token's owner may read (Q-AUTHZ-461): the caller, or `account`,
   * the service account whose technical token the form issues.
   */
  abstract validateScope(scope: TokenScope, account?: TokenScopeAccount | null): Promise<TokenScopeValidation>;
  abstract revoke(id: string): Promise<void>;
  /**
   * `null` for the empty `202`: the server does not tell whether the value was a token, except to
   * an administrator, who receives `200` with the token's id and owner (R-AUTH-029, Q-AUTH-6).
   */
  abstract revokeByValue(value: string): Promise<RevokedToken | null>;
  abstract revokeAllOfUser(username: string): Promise<void>;
  abstract revokeAllOfServiceAccount(name: string, project: string | null): Promise<void>;
  abstract revokeAllOwn(): Promise<void>;
}

@Injectable()
export class HttpTokensApi extends TokensApi {
  private readonly client = inject(ApiClient);

  override list(filters: TokenFilters): PageFetcher<Token> {
    return this.client.page<Token>('/api/v1/tokens', cleanQuery(filters));
  }

  override async get(id: string): Promise<Token> {
    return (await this.client.getJson<Token>(`/api/v1/tokens/${seg(id)}`)).body;
  }

  override async create(request: CreateTokenRequest, idempotencyKey: string): Promise<TokenCreated> {
    return (await this.client.post<TokenCreated>('/api/v1/tokens', request, { idempotencyKey })).body;
  }

  override async validateScope(scope: TokenScope, account?: TokenScopeAccount | null): Promise<TokenScopeValidation> {
    const body: TokenScopeCheck = account ? { scope, account } : { scope };
    return (await this.client.post<TokenScopeValidation>('/api/v1/authz/validate-token-scope', body)).body;
  }

  override async rotate(id: string, overlapSeconds: number, idempotencyKey: string): Promise<TokenCreated> {
    return (
      await this.client.post<TokenCreated>(`/api/v1/tokens/${seg(id)}/rotate`, { overlapSeconds }, {
        idempotencyKey,
      })
    ).body;
  }

  override async revoke(id: string): Promise<void> {
    await this.client.delete(`/api/v1/tokens/${seg(id)}`);
  }

  override async revokeByValue(value: string): Promise<RevokedToken | null> {
    const answer = await this.client.post<RevokedToken | null>('/api/v1/tokens/revoke', { token: value });
    return answer.status === 200 ? answer.body : null;
  }

  override async revokeAllOfUser(username: string): Promise<void> {
    await this.client.delete(`/api/v1/users/${seg(username)}/tokens`);
  }

  override async revokeAllOfServiceAccount(name: string, project: string | null): Promise<void> {
    await this.client.delete(`${serviceAccountUrl(name, project)}/tokens`);
  }

  override async revokeAllOwn(): Promise<void> {
    await this.client.delete('/api/v1/users/me/tokens');
  }
}
