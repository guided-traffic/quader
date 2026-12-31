import { Injectable, Provider } from '@angular/core';
import { FileLink, FileLinksApi, RevealedFileLink } from '../file-links-api';
import type { Page } from '../pagination';
import { problem } from './access-fakes';

/** The base URL and the path a revealed link has, whichever it is. */
export const LINK_URL = 'https://quader.internal.example/files/-/qdr_lnk_7Hq2000000000000000000000000000000000000002Xb9Qa/installer-2.4.1.msi';
export const LINK_ADDRESS = new URL(LINK_URL).pathname;

/** A link to `tools/installer-2.4.1.msi`, downloaded three times. */
export function fileLink(id: string, hint: string, state: FileLink['state'], createdByCaller: boolean, createdBy: string, over: Partial<FileLink> = {}): FileLink {
  return {
    id, path: 'tools/installer-2.4.1.msi', name: 'installer-2.4.1.msi', hint, state, createdAt: '2026-12-01T10:00:00Z', createdBy,
    createdByCaller, revokedAt: null, revokedBy: null, downloads: 3, lastUsedAt: null, ...over,
  };
}

/**
 * The links in memory (R-API-088), none at first, whichever repository is asked for. A page's cursor is the index of its first link; a
 * link in `kept` is one of a file the caller may not publish to, which a repository's list passes over, so a page can be short or empty
 * while its cursor is set, and only a file's list has a `total`.
 */
@Injectable()
export class FakeFileLinksApi extends FileLinksApi {
  links: FileLink[] = [];
  readonly kept = new Set<string>();
  /** Each read of the list: its path, cursor and size. */
  readonly reads: { readonly path: string | null; readonly cursor: string | null; readonly limit: number }[] = [];
  readonly reveals: string[] = [];
  readonly revokes: string[] = [];
  /** The IDs of links revoked since the list was read: their reveal answers 404. */
  readonly ended = new Set<string>();
  /** The link's address where the page's host opens links or another one is named; null where none is (endpoints.md Q-EP-65420). */
  url: string | null = LINK_URL;
  /** The failure the next read answers with. */
  fails: Error | null = null;

  override async list(_repository: string, path: string | null, cursor: string | null, limit: number): Promise<Page<FileLink>> {
    this.reads.push({ path, cursor, limit });
    const failure = this.fails;
    this.fails = null;
    if (failure) throw failure;
    const from = Number(cursor ?? 0);
    const to = from + limit;
    const page = { items: this.links.slice(from, to).filter((l) => !this.kept.has(l.id)), nextCursor: to < this.links.length ? String(to) : null };
    return path === null ? page : { ...page, total: this.links.length };
  }

  override async create(): Promise<RevealedFileLink> {
    const made = fileLink('new', 'qdr_lnk_New4', 'active', true, 'user:priya');
    this.links = [made, ...this.links];
    return { ...made, address: LINK_ADDRESS, url: this.url };
  }

  override async reveal(_repository: string, id: string): Promise<RevealedFileLink> {
    this.reveals.push(id);
    const l = this.links.find((x) => x.id === id);
    if (!l || this.ended.has(id)) throw problem(404, 'not_found');
    return { ...l, address: LINK_ADDRESS, url: this.url };
  }

  override async revoke(_repository: string, id: string): Promise<void> {
    this.revokes.push(id);
    this.links = this.links.map((l) => (l.id === id ? { ...l, state: 'revoked', revokedAt: '2026-12-02T10:00:00Z', revokedBy: 'user:priya' } : l));
  }
}

export function provideFileLinksFakes(): Provider[] {
  return [{ provide: FileLinksApi, useClass: FakeFileLinksApi }];
}
