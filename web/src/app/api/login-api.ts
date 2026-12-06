import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Schema } from './types';

/** `GET /api/v1/auth/login-options` (R-AUTH-009): the only source of the sign-in screen. */
export type LoginOptions = Schema<'LoginOptions'>;

/**
 * The answer of `POST /auth/local/challenge` (R-AUTH-048), a route of the browser's login outside `/api/v1` and so not in the
 * OpenAPI document: what `navigator.credentials.get()` needs. The challenge itself travels sealed in a cookie as well.
 */
export interface LocalChallenge {
  /** 32 bytes, base64url. */
  readonly challenge: string;
  /** The host of `server.base_url`: a declared key answers there and below only. */
  readonly rpId: string;
  readonly timeoutMs: number;
  /** The declared credential IDs, base64url. */
  readonly keys: readonly string[];
}

/** A declared key's assertion, every part base64url, as `POST /auth/local/login` takes it in `securityKey` (R-AUTH-048). */
export interface SecurityKeyAssertion {
  readonly credentialId: string;
  readonly clientDataJSON: string;
  readonly authenticatorData: string;
  readonly signature: string;
}

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpLoginApi) })
export abstract class LoginApi {
  abstract options(): Promise<LoginOptions>;
  /** The challenge of a sign-in with a security key, `POST /auth/local/challenge` (R-AUTH-048). */
  abstract localChallenge(): Promise<LocalChallenge>;
  /**
   * Break-glass sign-in, `POST /auth/local/login` (R-AUTH-014); with a security key declared, the key's assertion beside the password
   * (R-AUTH-048). The session arrives as a cookie.
   */
  abstract localLogin(username: string, password: string, securityKey?: SecurityKeyAssertion): Promise<void>;
}

@Injectable()
export class HttpLoginApi extends LoginApi {
  private readonly client = inject(ApiClient);

  async options(): Promise<LoginOptions> {
    return (await this.client.get('/api/v1/auth/login-options')).body;
  }

  async localChallenge(): Promise<LocalChallenge> {
    return (await this.client.post<LocalChallenge>('/auth/local/challenge')).body;
  }

  async localLogin(username: string, password: string, securityKey?: SecurityKeyAssertion): Promise<void> {
    await this.client.post<unknown>('/auth/local/login', securityKey ? { username, password, securityKey } : { username, password });
  }
}
