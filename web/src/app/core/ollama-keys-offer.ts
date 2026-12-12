import { Injectable, inject, signal } from '@angular/core';
import { OllamaApi } from '../api/ollama-api';
import { RepositoriesApi } from '../api/repositories-api';

/**
 * Whether the user settings show **Ollama keys** (api-and-ui.md R-UI-284, Q-UI-1981): while the user sees a repository of the format
 * `ollama` or has a key, of any state. Two reads of one entry each, once per sign-in and again after a key was added; not known reads as
 * "not offered". A user who sees no Ollama repository and has no key has nothing the page could help with.
 */
@Injectable({ providedIn: 'root' })
export class OllamaKeysOffer {
  private readonly repositories = inject(RepositoriesApi);
  private readonly ollama = inject(OllamaApi);
  private readonly value = signal(false);
  private reading: Promise<void> | null = null;

  readonly offered = this.value.asReadonly();

  /** Reads the offer once; a second call waits for the first read. */
  load(): Promise<void> {
    this.reading ??= this.read();
    return this.reading;
  }

  /** Reads it again: after a key was added. */
  reload(): Promise<void> {
    this.reading = this.read();
    return this.reading;
  }

  private async read(): Promise<void> {
    try {
      const [repos, keys] = await Promise.all([this.repositories.list({ format: 'ollama' })(null, 1), this.ollama.keys('all')(null, 1)]);
      this.value.set(repos.items.length > 0 || keys.items.length > 0);
    } catch {
      // Not known: the entry stays hidden, and the next caller reads again.
      this.reading = null;
    }
  }
}
