import { Injectable, inject } from '@angular/core';
import { FormatDescriptor, RepositoriesApi, splitRef } from '../api/repositories-api';

/**
 * The path part of a client address: the format's `protocolBasePath` with the project and the key of the repository
 * (`ref`, `<project>/<key>`) filled in (R-REPO-002).
 */
export function protocolPath(format: FormatDescriptor, ref: string): string {
  const { project, key } = splitRef(ref);
  return format.protocolBasePath
    .replace('{project}', encodeURIComponent(project))
    .replace('{key}', encodeURIComponent(key));
}

/**
 * The public base URL of the page's own host (Q-UI-69, Q-UI-75), which serves the management API. A repository's client addresses and a
 * file's download address come from the server whole, each on the host that serves it (Q-EP-65420). Every address the UI shows or copies
 * is built from the server's configured base URL, never from the location of the page, which
 * differs behind a proxy or on another host name. The server hands the base URL to every caller
 * that may list the formats, in the same answer that carries the format's path template, so no
 * permission is needed to show a client address. `null` means that the server has no base URL
 * configured: the caller shows no address instead of a wrong one. A read that failed is thrown, not
 * answered as "none configured" (R-UI-216): a page's resource of it fails, and its notice's Retry reads
 * it again with the page (`failureOf(…, { also })`).
 */
@Injectable({ providedIn: 'root' })
export class ServerAddress {
  private readonly repositories = inject(RepositoriesApi);

  private known: string | null = null;
  private pending: Promise<string | null> | null = null;

  /** The base URL without a trailing slash, or `null`; a failed read is thrown. Neither is remembered. */
  baseUrl(): Promise<string | null> {
    if (this.known !== null) return Promise.resolve(this.known);
    this.pending ??= this.resolve().finally(() => {
      this.pending = null;
    });
    return this.pending;
  }

  /**
   * The base URL a format's clients use (endpoints.md R-EP-005, Q-EP-65420): `baseUrl()` where the page's host serves them, else the host
   * the client setup names; `null` where the server names none. A failed read is thrown.
   */
  async clientsUrl(format: string): Promise<string | null> {
    return (await this.repositories.formats()).find((f) => f.name === format)?.clientsBaseUrl ?? null;
  }

  private async resolve(): Promise<string | null> {
    const base = await this.repositories.baseUrl();
    if (base) this.known = base.replace(/(?<!\/)\/+$/, '');
    return this.known;
  }
}
