import { Injectable, inject } from '@angular/core';
import { CiAccountsApi, CiProviderChoice } from '../api/ci-accounts-api';
import { BrowserNavigation } from '../core/browser-navigation';

/**
 * The address that starts a connect (R-AUTH-047) and brings the browser back to `returnTo`, a path of the UI with its query. `startUrl` is
 * the one the server gave this session, with the session's key in its query, which stays as it is.
 */
export function connectHref(startUrl: string, returnTo: string): string {
  const [path, query = ''] = startUrl.split('?', 2);
  const params = new URLSearchParams(query);
  params.set('return_to', returnTo);
  return `${path}?${params}`;
}

/** Leaves the page for a provider to connect an account there (R-AUTH-047): every place that offers **Connect** through an app. */
@Injectable({ providedIn: 'root' })
export class CiConnect {
  private readonly api = inject(CiAccountsApi);
  private readonly navigation = inject(BrowserNavigation);

  /**
   * Starts the connect and brings the browser back to `returnTo`. The address is read at the press, since its key is of the session that
   * read it and the page may be open since before a new sign-in (Q-AUTH-58710). Where that read fails the page's own address is taken, and
   * the server says what the connect ended with.
   */
  async start(provider: CiProviderChoice, returnTo: string): Promise<void> {
    const now = await this.api.offer().then(
      (offer) => offer.items.find((p) => p.name === provider.name)?.startUrl,
      () => null,
    );
    const startUrl = now ?? provider.startUrl;
    if (startUrl) this.navigation.assign(connectHref(startUrl, returnTo));
  }
}
