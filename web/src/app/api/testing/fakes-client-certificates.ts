import { Injectable, Provider } from '@angular/core';
import { ClientCertificate, ClientCertificateInput, ClientCertificatesApi } from '../client-certificates-api';
import { ApiError } from '../problem';

/** A stored certificate: the partner's mutual-TLS client certificate for its registry, valid until mid 2027, named by no repository. */
export function clientCertificate(over: Partial<ClientCertificate> = {}): ClientCertificate {
  return {
    name: 'partner-mtls',
    subject: 'CN=quader,O=Example Corp',
    issuer: 'CN=Partner Client CA,O=Partner',
    notBefore: '2026-06-01T00:00:00Z',
    notAfter: '2027-06-30T12:00:00Z',
    fingerprint: '3f'.repeat(32),
    hosts: ['registry.partner.example', '*.cdn.partner.example'],
    repositories: [],
    createdAt: '2026-12-01T09:00:00Z',
    ...over,
  };
}

/**
 * The client certificates in memory: a list, a create that refuses a taken name (`409 already_exists`) and a bundle without a key
 * (`422`), a delete that refuses a certificate a repository names (`409 certificate_in_use`). `failure` makes the next call fail.
 */
@Injectable()
export class FakeClientCertificatesApi extends ClientCertificatesApi {
  certificates: ClientCertificate[] = [clientCertificate()];
  failure: ApiError | null = null;
  readonly calls: { op: string; name?: string; body?: unknown }[] = [];

  private fail(): void {
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
  }

  async list(): Promise<readonly ClientCertificate[]> {
    this.calls.push({ op: 'list' });
    this.fail();
    return this.certificates;
  }

  async create(input: ClientCertificateInput): Promise<ClientCertificate> {
    this.calls.push({ op: 'create', body: input });
    this.fail();
    if (this.certificates.some((c) => c.name === input.name)) {
      throw new ApiError(409, { code: 'already_exists', detail: `A client certificate named "${input.name}" exists.` }, null);
    }
    if (!input.pem.value.includes('PRIVATE KEY')) {
      throw new ApiError(
        422,
        {
          code: 'validation_failed',
          detail: 'The client certificate breaks one or more rules.',
          errors: [{ pointer: '/pem/value', code: 'invalid_value', reason: 'refused', problem: 'invalid_certificate', detail: 'holds no private key: give the key beside the certificate in the same bundle' }],
        },
        null,
      );
    }
    const c = clientCertificate({ name: input.name, hosts: input.hosts });
    this.certificates = [...this.certificates, c];
    return c;
  }

  async remove(name: string): Promise<void> {
    this.calls.push({ op: 'remove', name });
    this.fail();
    const c = this.certificates.find((x) => x.name === name);
    if (!c) throw new ApiError(404, { code: 'not_found', detail: 'The client certificate does not exist.' }, null);
    if (c.repositories.length > 0) {
      throw new ApiError(409, { code: 'certificate_in_use', detail: `Remote repositories name the certificate: ${c.repositories.join(', ')}.` }, null);
    }
    this.certificates = this.certificates.filter((x) => x.name !== name);
  }
}

/** The fake of the client certificates; `provideFakeApis` spreads it. */
export function provideClientCertificatesFakes(): Provider[] {
  return [{ provide: ClientCertificatesApi, useClass: FakeClientCertificatesApi }];
}
