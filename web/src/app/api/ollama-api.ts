import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { PageFetcher } from './pagination';
import { seg } from './query';
import { repositoryUrl } from './refs';
import { Schema } from './types';

/*
 * The Ollama operations of the API: the caller's Ollama keys, the public keys of Ollama servers that sign in with them
 * (identity-and-authentication.md R-AUTH-049, api-and-ui.md R-UI-284), and the public key of an Ollama remote, which a person adds at
 * the upstream (formats/ollama.md R-OLL-011). Nothing here is secret: a key is registered by its public half and listed with it.
 */

export type OllamaKey = Schema<'OllamaKey'>;
export type CreateOllamaKeyRequest = Schema<'CreateOllamaKeyRequest'>;
export type OllamaRemoteKey = Schema<'OllamaRemoteKey'>;

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpOllamaApi) })
export abstract class OllamaApi {
  /** `GET /api/v1/ollama-keys`: the caller's keys, newest first; `all` adds the expired and the revoked ones. */
  abstract keys(state: 'active' | 'all'): PageFetcher<OllamaKey>;
  /** `POST /api/v1/ollama-keys`: registers the public key of an Ollama server for the caller. */
  abstract createKey(request: CreateOllamaKeyRequest): Promise<OllamaKey>;
  /** `DELETE /api/v1/ollama-keys/{id}`: revokes one of the caller's keys. */
  abstract revokeKey(id: string): Promise<void>;
  /** `GET …/repositories/{repoKey}/ollama/remote-key`: the public half of a remote's own key. */
  abstract remoteKey(ref: string): Promise<OllamaRemoteKey>;
}

@Injectable()
export class HttpOllamaApi extends OllamaApi {
  private readonly client = inject(ApiClient);

  override keys(state: 'active' | 'all'): PageFetcher<OllamaKey> {
    return this.client.page<OllamaKey>('/api/v1/ollama-keys', { state });
  }

  override async createKey(request: CreateOllamaKeyRequest): Promise<OllamaKey> {
    return (await this.client.post<OllamaKey>('/api/v1/ollama-keys', request)).body;
  }

  override async revokeKey(id: string): Promise<void> {
    await this.client.delete(`/api/v1/ollama-keys/${seg(id)}`);
  }

  override async remoteKey(ref: string): Promise<OllamaRemoteKey> {
    return (await this.client.getJson<OllamaRemoteKey>(`${repositoryUrl(ref)}/ollama/remote-key`)).body;
  }
}
