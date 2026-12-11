import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { JobReference } from './jobs-api';
import { seg } from './query';
import { repositoryUrl } from './refs';
import { Schema } from './types';

/*
 * The Terraform operations of a repository: the keys that sign its providers' SHA256SUMS and their rotation (formats/terraform.md
 * R-TF-008, R-TF-013, R-TF-021).
 */

export type TerraformSigningKey = Schema<'TerraformSigningKey'>;
export type TerraformSigningKeyState = TerraformSigningKey['state'];
export type TerraformSigningKeyCreate = Schema<'TerraformSigningKeyCreate'>;

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpTerraformApi) })
export abstract class TerraformApi {
  /** `GET …/terraform/signing-keys`: the keys of a local repository, for a reader of it; a private key is never part of the answer. */
  abstract signingKeys(ref: string): Promise<readonly TerraformSigningKey[]>;
  /** `POST …/terraform/signing-keys`: creates the next key, generated or imported, and queues the re-signing. */
  abstract createSigningKey(ref: string, body: TerraformSigningKeyCreate): Promise<TerraformSigningKey>;
  /** `POST …/terraform/signing-keys/resign`: the job that signs every provider version with the next key. */
  abstract resign(ref: string): Promise<JobReference>;
  /** `POST …/terraform/signing-keys/promote`: the next key becomes the primary one, the old one is retired. */
  abstract promoteSigningKey(ref: string): Promise<TerraformSigningKey>;
  /** `DELETE …/terraform/signing-keys/{fingerprint}`: removes the next key. */
  abstract retireSigningKey(ref: string, fingerprint: string): Promise<void>;
}

@Injectable()
export class HttpTerraformApi extends TerraformApi {
  private readonly client = inject(ApiClient);

  private keysUrl(ref: string): string {
    return `${repositoryUrl(ref)}/terraform/signing-keys`;
  }

  override async signingKeys(ref: string): Promise<readonly TerraformSigningKey[]> {
    return (await this.client.getJson<Schema<'TerraformSigningKeyList'>>(this.keysUrl(ref))).body.keys;
  }

  override async createSigningKey(ref: string, body: TerraformSigningKeyCreate): Promise<TerraformSigningKey> {
    return (await this.client.post<TerraformSigningKey>(this.keysUrl(ref), body)).body;
  }

  override async resign(ref: string): Promise<JobReference> {
    return (await this.client.post<{ job: JobReference }>(`${this.keysUrl(ref)}/resign`)).body.job;
  }

  override async promoteSigningKey(ref: string): Promise<TerraformSigningKey> {
    return (await this.client.post<TerraformSigningKey>(`${this.keysUrl(ref)}/promote`)).body;
  }

  override async retireSigningKey(ref: string, fingerprint: string): Promise<void> {
    await this.client.delete(`${this.keysUrl(ref)}/${seg(fingerprint)}`);
  }
}
