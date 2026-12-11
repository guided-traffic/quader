import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { repositoryUrl } from './refs';
import { Schema } from './types';

/*
 * The Terraform operations of a repository: the keys that sign its providers' SHA256SUMS (formats/terraform.md R-TF-008, R-TF-013).
 */

export type TerraformSigningKey = Schema<'TerraformSigningKey'>;
export type TerraformSigningKeyState = TerraformSigningKey['state'];

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpTerraformApi) })
export abstract class TerraformApi {
  /** `GET …/terraform/signing-keys`: the keys of a local repository, for a reader of it; a private key is never part of the answer. */
  abstract signingKeys(ref: string): Promise<readonly TerraformSigningKey[]>;
}

@Injectable()
export class HttpTerraformApi extends TerraformApi {
  private readonly client = inject(ApiClient);

  override async signingKeys(ref: string): Promise<readonly TerraformSigningKey[]> {
    return (await this.client.getJson<Schema<'TerraformSigningKeyList'>>(`${repositoryUrl(ref)}/terraform/signing-keys`)).body.keys;
  }
}
