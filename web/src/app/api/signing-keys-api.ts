import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { seg } from './query';
import { repositoryUrl } from './repositories-api';
import { Schema } from './types';

/*
 * The signing keys of a repository whose format signs its index (R-API-089, R-REPO-080), one set of operations for every such format:
 * the list with the format's kind and rotation, the next key, its promotion, a retirement and the reinstatement of a withheld key.
 */

export type SigningKey = Schema<'SigningKey'>;
export type SigningKeyState = SigningKey['state'];
export type SigningKeyCreate = Schema<'SigningKeyCreate'>;
export type SigningKeyList = Schema<'SigningKeyList'>;
export type KeyRotation = SigningKeyList['rotation'];

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpSigningKeysApi) })
export abstract class SigningKeysApi {
  /** `GET …/signing-keys`: every key in every state, newest first, with the kind and the rotation; never a private key. */
  abstract list(ref: string): Promise<SigningKeyList>;
  /** `POST …/signing-keys`: creates the next key, generated or imported. */
  abstract createNext(ref: string, body: SigningKeyCreate): Promise<SigningKey>;
  /** `POST …/signing-keys/promote`: the next key becomes primary and the old primary is retired; the keys after it. */
  abstract promote(ref: string): Promise<SigningKeyList>;
  /** `DELETE …/signing-keys/{fingerprint}`: retires the next key or confirms the retirement of a withheld key. */
  abstract retire(ref: string, fingerprint: string): Promise<void>;
  /** `POST …/signing-keys/{fingerprint}/reinstate`: returns a withheld key to primary or next. */
  abstract reinstate(ref: string, fingerprint: string): Promise<SigningKey>;
}

@Injectable()
export class HttpSigningKeysApi extends SigningKeysApi {
  private readonly client = inject(ApiClient);

  private url(ref: string): string {
    return `${repositoryUrl(ref)}/signing-keys`;
  }

  override async list(ref: string): Promise<SigningKeyList> {
    return (await this.client.getJson<SigningKeyList>(this.url(ref))).body;
  }

  override async createNext(ref: string, body: SigningKeyCreate): Promise<SigningKey> {
    return (await this.client.post<SigningKey>(this.url(ref), body)).body;
  }

  override async promote(ref: string): Promise<SigningKeyList> {
    return (await this.client.post<SigningKeyList>(`${this.url(ref)}/promote`)).body;
  }

  override async retire(ref: string, fingerprint: string): Promise<void> {
    await this.client.delete(`${this.url(ref)}/${seg(fingerprint)}`);
  }

  override async reinstate(ref: string, fingerprint: string): Promise<SigningKey> {
    return (await this.client.post<SigningKey>(`${this.url(ref)}/${seg(fingerprint)}/reinstate`)).body;
  }
}
