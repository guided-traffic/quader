import { Provider } from '@angular/core';
import { ApiError } from '../problem';
import { TerraformApi, TerraformSigningKey } from '../terraform-api';

/*
 * The in-memory fake of the Terraform operations (R-UI-047 component tier): the signing keys of a local repository, made-up
 * fingerprints and armored keys; no private key.
 */

export function terraformKey(fingerprint: string, state: TerraformSigningKey['state'], over: Partial<TerraformSigningKey> = {}): TerraformSigningKey {
  return {
    fingerprint,
    keyId: fingerprint.slice(24),
    algorithm: 'rsa',
    bits: 3072,
    keyCreatedAt: '2026-11-01T08:00:00Z',
    state,
    publicKey: `-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nfake-${fingerprint}\n-----END PGP PUBLIC KEY BLOCK-----\n`,
    createdAt: '2026-11-01T09:00:00Z',
    ...over,
  };
}

export const TERRAFORM_PRIMARY = terraformKey('7C1E000000000000000000000000000000004B2D', 'primary');

export class FakeTerraformApi extends TerraformApi {
  keys: TerraformSigningKey[] = [TERRAFORM_PRIMARY];
  /** A failure the next read answers with, once. */
  failure: ApiError | null = null;
  reads = 0;

  override async signingKeys(): Promise<readonly TerraformSigningKey[]> {
    this.reads++;
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
    return this.keys;
  }
}

export function provideTerraformFakes(): Provider[] {
  return [{ provide: TerraformApi, useClass: FakeTerraformApi }];
}
