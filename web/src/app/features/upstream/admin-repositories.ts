import { Injectable, inject } from '@angular/core';
import { RepositoriesApi, RepositorySummary } from '../../api/repositories-api';
import { UpstreamApi, UpstreamRepository } from '../../api/upstream-api';
import { SessionStore } from '../../core/session-store';
import { UPSTREAM_PROJECT } from '../../core/upstream-project';

/**
 * The repositories a screen of the admin area names and offers (the endpoints' exposure rules, the audit log): every repository the
 * caller lists and, for a reader of every repository's configuration, the registries of the project `upstream` that are off. The
 * main area's list leaves those out for every caller (R-UI-190, the owner's Q-UI-2396); the admin area, where they are switched,
 * keeps them, read from its own list (`listUpstreamRepositories`). Sorted by project and key, as the list is.
 */
@Injectable({ providedIn: 'root' })
export class AdminRepositories {
  private readonly repositories = inject(RepositoriesApi);
  private readonly upstream = inject(UpstreamApi);
  private readonly session = inject(SessionStore);

  async listAll(): Promise<readonly RepositorySummary[]> {
    const off = this.session.has('repositories:read-config') ? this.offRegistries() : Promise.resolve([]);
    const [listed, unlisted] = await Promise.all([this.repositories.listAll(), off]);
    if (unlisted.length === 0) return listed;
    return [...listed, ...unlisted].sort((a, b) => (a.project === b.project ? cmp(a.key, b.key) : cmp(a.project, b.project)));
  }

  private async offRegistries(): Promise<readonly RepositorySummary[]> {
    return (await this.upstream.list()).filter((r) => r.kind === 'preset' && r.state !== 'active').map(offSummary);
  }
}

/** Byte order, the list's order of keys. */
function cmp(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

/** A registry that is off as a row of the list would show it: a disabled remote of the project `upstream` at its level. */
function offSummary(r: UpstreamRepository): RepositorySummary {
  return {
    key: r.key,
    class: 'remote',
    format: r.format,
    description: r.displayName,
    avatarUrl: null,
    visibility: { artifacts: r.visibility, wiki: r.visibility },
    bastions: r.bastions,
    addresses: [],
    disabled: true,
    lastActivityAt: null,
    project: UPSTREAM_PROJECT,
    logicalBytes: r.storedBytes,
  };
}
