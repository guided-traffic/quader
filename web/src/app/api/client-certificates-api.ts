import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient, newIdempotencyKey } from './client';
import { seg } from './query';
import { Schema } from './types';

/* The client certificates for upstreams (tag `system`, repositories-and-proxy.md R-REPO-034). */

/** A stored certificate: the facts of its leaf, the hosts it is presented to and the remote repositories that name it, never its key. */
export type ClientCertificate = Schema<'ClientCertificate'>;
/** A new certificate: its name, the hosts it may be presented to, and the PEM bundle of the chain, leaf first, and its unencrypted key. */
export type ClientCertificateInput = Schema<'ClientCertificateInput'>;

/**
 * The client certificates (`settings:read` to read, `settings:write` to write). There is no update, of the hosts neither: a certificate is
 * replaced by one of another name. A refusal is an `ApiError`: `422 encrypted_key_unsupported`, `422 key_mismatch`, `409 certificate_in_use` with the remote
 * repositories that name it.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpClientCertificatesApi) })
export abstract class ClientCertificatesApi {
  /** Every certificate, by name. */
  abstract list(): Promise<readonly ClientCertificate[]>;
  abstract create(input: ClientCertificateInput): Promise<ClientCertificate>;
  abstract remove(name: string): Promise<void>;
}

const CERTIFICATES = '/api/v1/system/client-certificates';

@Injectable()
export class HttpClientCertificatesApi extends ClientCertificatesApi {
  private readonly client = inject(ApiClient);

  async list(): Promise<readonly ClientCertificate[]> {
    return (await this.client.getJson<{ readonly items: readonly ClientCertificate[] }>(CERTIFICATES)).body.items;
  }

  async create(input: ClientCertificateInput): Promise<ClientCertificate> {
    return (await this.client.post<ClientCertificate>(CERTIFICATES, input, { idempotencyKey: newIdempotencyKey() })).body;
  }

  async remove(name: string): Promise<void> {
    await this.client.delete(`${CERTIFICATES}/${seg(name)}`);
  }
}
