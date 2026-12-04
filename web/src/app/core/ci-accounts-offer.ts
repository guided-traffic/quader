import { Injectable, computed, inject, signal } from '@angular/core';
import { CiAccountsApi, CiProviderChoices } from '../api/ci-accounts-api';

/**
 * Whether the user settings show **Connected accounts** (R-UI-280): to a user who can write CI mappings somewhere (`ci:write`, or
 * Owner of a project) or who has an account connected, as the server decides it (GET /api/v1/users/me/ci-providers). Read once per
 * sign-in, again after a connect or a disconnect changed it; not known reads as "not offered".
 */
@Injectable({ providedIn: 'root' })
export class CiAccountsOffer {
  private readonly api = inject(CiAccountsApi);
  private readonly value = signal<CiProviderChoices | null>(null);
  private reading: Promise<void> | null = null;

  readonly offered = computed(() => this.value()?.offered ?? false);
  readonly providers = computed(() => this.value()?.items ?? []);

  /** Reads the offer once; a second call waits for the first read. */
  load(): Promise<void> {
    this.reading ??= this.read();
    return this.reading;
  }

  /** Reads it again: after a connect or a disconnect. */
  reload(): Promise<void> {
    this.reading = this.read();
    return this.reading;
  }

  private async read(): Promise<void> {
    try {
      this.value.set(await this.api.offer());
    } catch {
      // Not known: the entry stays hidden, and the next caller reads again.
      this.reading = null;
    }
  }
}
