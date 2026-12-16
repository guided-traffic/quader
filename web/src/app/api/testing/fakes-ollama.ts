import { Injectable, Provider } from '@angular/core';
import { CreateOllamaKeyRequest, OllamaApi, OllamaKey, OllamaRemoteKey } from '../ollama-api';
import { PageFetcher } from '../pagination';
import { ApiError } from '../problem';
import { arrayPages } from './access-fakes';

/*
 * The Ollama operations against memory (api-and-ui.md R-UI-284, formats/ollama.md R-OLL-011). A public key is assembled from its parts
 * here, so that no line in the source looks like a key someone holds: the ed25519 prefix and a body of one repeated letter.
 */

/** A public key line of the ed25519 form, its body made of `fill`; with a comment where one is given. */
export function ollamaPublicKey(fill: string, comment = ''): string {
  const body = ['AAAAC3NzaC1lZDI1NTE5', 'AAAAI', fill.repeat(43)].join('');
  return ['ssh-ed25519', body, comment].filter((p) => p !== '').join(' ');
}

export function ollamaKey(n: number, over: Partial<OllamaKey> = {}): OllamaKey {
  return {
    id: `00000000-0000-7000-8000-0000000000c${n}`,
    fingerprint: `SHA256:${String.fromCharCode(0x41 + n).repeat(43)}`,
    publicKey: ollamaPublicKey(String.fromCharCode(0x41 + n), `ollama@gpu-0${n}`),
    comment: `ollama@gpu-0${n}`,
    description: `gpu-0${n}`,
    scope: { inherit: true },
    unknownEndpoints: [],
    createdAt: '2026-12-01T09:00:00Z',
    createdVia: 'ui',
    expiresAt: '2027-03-01T09:00:00Z',
    lastUsedAt: '2026-12-11T08:00:00Z',
    lastUsedAddr: '10.0.4.7',
    state: 'active',
    revokedAt: null,
    revocationReason: null,
    ...over,
  };
}

@Injectable()
export class FakeOllamaApi extends OllamaApi {
  readonly calls: string[] = [];
  keyList: OllamaKey[] = [ollamaKey(1)];
  remote: OllamaRemoteKey = {
    publicKey: ollamaPublicKey('R', 'quader-remote'),
    fingerprint: `SHA256:${'R'.repeat(43)}`,
    createdAt: '2026-12-01T09:00:00Z',
  };
  /** Rejects the next write once. */
  failure: ApiError | null = null;
  lastRequest: CreateOllamaKeyRequest | null = null;

  private fail(): void {
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
  }

  override keys(state: 'active' | 'all'): PageFetcher<OllamaKey> {
    return arrayPages(() => this.keyList.filter((k) => state === 'all' || k.state === 'active'));
  }

  override async createKey(request: CreateOllamaKeyRequest): Promise<OllamaKey> {
    this.calls.push(`create ${request.description}`);
    this.lastRequest = request;
    this.fail();
    const key = ollamaKey(this.keyList.length + 1, { publicKey: request.publicKey, description: request.description, comment: '' });
    this.keyList = [key, ...this.keyList];
    return key;
  }

  override async revokeKey(id: string): Promise<void> {
    this.calls.push(`revoke ${id}`);
    this.fail();
    this.keyList = this.keyList.map((k) => (k.id === id ? { ...k, state: 'revoked', revokedAt: '2026-12-12T09:00:00Z', revocationReason: 'owner' } : k));
  }

  override async remoteKey(ref: string): Promise<OllamaRemoteKey> {
    this.calls.push(`remote-key ${ref}`);
    return this.remote;
  }
}

export function provideOllamaFakes(): Provider[] {
  return [{ provide: OllamaApi, useClass: FakeOllamaApi }];
}
