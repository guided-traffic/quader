import { Injectable, Provider } from '@angular/core';
import { JobReference } from '../jobs-api';
import { ApiError } from '../problem';
import { TerraformApi, TerraformSigningKey, TerraformSigningKeyCreate } from '../terraform-api';

/*
 * The in-memory fake of the Terraform operations (R-UI-047 component tier): the signing keys of a local repository and their rotation,
 * made-up fingerprints and armored keys; no private key.
 */

export function terraformKey(fingerprint: string, state: TerraformSigningKey['state'], over: Partial<TerraformSigningKey> = {}): TerraformSigningKey {
  return {
    fingerprint,
    keyId: fingerprint.slice(24),
    algorithm: 'ecdsa',
    bits: 256,
    keyCreatedAt: '2026-11-01T08:00:00Z',
    state,
    origin: 'generated',
    publicKey: `-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nfake-${fingerprint}\n-----END PGP PUBLIC KEY BLOCK-----\n`,
    createdAt: '2026-11-01T09:00:00Z',
    ...over,
  };
}

export const TERRAFORM_PRIMARY = terraformKey('7C1E000000000000000000000000000000004B2D', 'primary');
/** A next key that has not signed three provider versions yet. */
export const TERRAFORM_NEXT = terraformKey('A550000000000000000000000000000000002DA4', 'next', {
  keyCreatedAt: '2026-12-10T08:00:00Z',
  createdAt: '2026-12-10T09:00:00Z',
  unsignedVersions: 3,
});

@Injectable()
export class FakeTerraformApi extends TerraformApi {
  keys: TerraformSigningKey[] = [TERRAFORM_PRIMARY];
  /** A failure the next read answers with, once. */
  failure: ApiError | null = null;
  /** A failure the next change answers with, once. */
  actionFailure: ApiError | null = null;
  reads = 0;
  readonly calls: string[] = [];

  override async signingKeys(): Promise<readonly TerraformSigningKey[]> {
    this.reads++;
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
    return this.keys;
  }

  private refuse(): void {
    const f = this.actionFailure;
    if (f) {
      this.actionFailure = null;
      throw f;
    }
  }

  override async createSigningKey(_ref: string, body: TerraformSigningKeyCreate): Promise<TerraformSigningKey> {
    this.calls.push(body.generate ? 'generate' : 'import');
    this.refuse();
    const k: TerraformSigningKey = { ...TERRAFORM_NEXT, origin: body.generate ? 'generated' : 'imported' };
    this.keys = [...this.keys, k];
    return k;
  }

  override async resign(): Promise<JobReference> {
    this.calls.push('resign');
    this.refuse();
    this.keys = this.keys.map((k) => (k.state === 'next' ? { ...k, unsignedVersions: 0 } : k));
    const id = '0193c0de-0000-7000-8000-000000000021';
    return { id, kind: 'terraform-resign', state: 'queued', href: `/api/v1/jobs/${id}` };
  }

  override async promoteSigningKey(): Promise<TerraformSigningKey> {
    this.calls.push('promote');
    this.refuse();
    this.keys = this.keys.map((k): TerraformSigningKey => {
      if (k.state === 'primary') return { ...k, state: 'retired', retiredAt: '2026-12-11T10:00:00Z' };
      if (k.state === 'next') return { ...k, state: 'primary', promotedAt: '2026-12-11T10:00:00Z', unsignedVersions: undefined };
      return k;
    });
    return this.keys.find((k) => k.state === 'primary')!;
  }

  override async retireSigningKey(_ref: string, fingerprint: string): Promise<void> {
    this.calls.push(`retire ${fingerprint}`);
    this.refuse();
    this.keys = this.keys.map((k): TerraformSigningKey => (k.fingerprint === fingerprint ? { ...k, state: 'retired', retiredAt: '2026-12-11T10:00:00Z' } : k));
  }
}

export function provideTerraformFakes(): Provider[] {
  return [{ provide: TerraformApi, useClass: FakeTerraformApi }];
}
