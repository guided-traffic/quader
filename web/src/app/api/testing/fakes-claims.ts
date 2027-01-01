import { Injectable, Provider } from '@angular/core';
import { ClaimReservationOwner, ClaimsApi, ReleasedName, RepositoryClaim, RepositoryClaims, RepositoryClaimsInput } from '../claims-api';
import { ApiError } from '../problem';
import { Versioned } from '../repositories-api';

/** A manual claim of scope `members` without a reservation, created on 2026-12-01. */
export function claim(over: Partial<RepositoryClaim> = {}): RepositoryClaim {
  return { pattern: '@acme/*', source: 'manual', scope: 'members', createdAt: '2026-12-01T09:00:00Z', reservation: null, ...over };
}

/** A reservation's owner as the read answers it: its identity, its name, a user's ID and display name, added by `user:priya`. */
export function reservationOwner(owner: string, displayName: string | null = null): ClaimReservationOwner {
  const name = owner.slice(owner.indexOf(':') + 1);
  const id = owner.startsWith('user:') ? `id-${name}` : null;
  return { owner, display: name, id, displayName, avatarUrl: null, addedAt: '2026-12-01T09:00:00Z', addedBy: 'user:priya' };
}

/**
 * The claims of each repository in memory (R-REPO-023), manual and automatic; an answer lists the manual ones and counts the automatic
 * ones, as the server's does, against `autoLimit`. A write needs the loaded `ETag` (`412` otherwise), replaces the manual claims,
 * keeps the automatic ones and moves the tag. `writes` records every write with its tag and confirmation; `failure` makes the next write
 * fail once; `beforeWrite` runs before a write is applied, to simulate a publish or another writer in between.
 */
@Injectable()
export class FakeClaimsApi extends ClaimsApi {
  readonly claims = new Map<string, RepositoryClaim[]>();
  readonly versions = new Map<string, number>();
  readonly writes: { ref: string; input: RepositoryClaimsInput; etag: string; confirmShadowing: string | null }[] = [];
  reads = 0;
  /** The reads of the automatic claims, which a screen makes only when they changed. */
  autoReads = 0;
  /** Who serves a name without its claim, by name; for every other one no remote repository. */
  readonly serves = new Map<string, ReleasedName | null>();
  /** The most automatic claims a repository takes, set low by a test of the limit. */
  autoLimit = 10_000;
  failure: ApiError | null = null;
  readFailure: ApiError | null = null;
  beforeWrite: ((ref: string) => void) | null = null;
  /** The warnings the next successful write answers. */
  warnings: RepositoryClaims['warnings'] = [];

  private etag(ref: string): string {
    return `"${this.versions.get(ref) ?? 1}"`;
  }

  private answer(ref: string): RepositoryClaims {
    const all = structuredClone(this.claims.get(ref) ?? []);
    const claims = all.filter((c) => c.source === 'manual');
    return { claims, auto: { count: all.length - claims.length, limit: this.autoLimit } };
  }

  override async get(ref: string): Promise<Versioned<RepositoryClaims>> {
    this.reads++;
    if (this.readFailure) throw this.readFailure;
    return { value: this.answer(ref), etag: this.etag(ref) };
  }

  override async auto(ref: string): Promise<readonly RepositoryClaim[]> {
    this.autoReads++;
    if (this.readFailure) throw this.readFailure;
    return structuredClone((this.claims.get(ref) ?? []).filter((c) => c.source === 'auto'));
  }

  override async released(_ref: string, name: string): Promise<ReleasedName | null> {
    const said = this.serves.get(name);
    return said === undefined ? { holds: true, asked: false, pairs: [], more: false } : said;
  }

  override async put(
    ref: string,
    input: RepositoryClaimsInput,
    etag: string,
    confirmShadowing: string | null = null,
  ): Promise<Versioned<RepositoryClaims>> {
    this.writes.push({ ref, input: structuredClone(input), etag, confirmShadowing });
    this.beforeWrite?.(ref);
    const failure = this.failure;
    if (failure) {
      this.failure = null;
      throw failure;
    }
    if (etag !== this.etag(ref)) throw new ApiError(412, { code: 'precondition_failed', detail: 'Stale.', currentEtag: this.etag(ref) }, null);
    const before = this.claims.get(ref) ?? [];
    const removed = input.removeAuto ?? [];
    const gone = removed.findIndex((name) => !before.some((c) => c.source === 'auto' && c.pattern === name));
    if (gone >= 0) {
      const errors = [{ pointer: `/removeAuto/${gone}`, code: 'invalid_value' as const, detail: 'the repository has no automatic claim with this pattern' }];
      throw new ApiError(422, { code: 'validation_failed', detail: 'The request has invalid fields.', errors }, null);
    }
    const auto = before.filter((c) => c.source === 'auto' && !removed.includes(c.pattern) && !input.claims.some((m) => m.pattern === c.pattern));
    const manual = input.claims.map((c): RepositoryClaim => {
      const was = before.find((b) => b.pattern === c.pattern);
      const owners = c.reservation?.owners ?? null;
      return {
        pattern: c.pattern,
        source: 'manual',
        scope: c.scope ?? 'members',
        createdAt: was?.createdAt ?? '2026-12-06T10:00:00Z',
        reservation:
          owners === null
            ? null
            : { owners: owners.map((o) => was?.reservation?.owners?.find((w) => w.owner === o) ?? reservationOwner(o)) },
      };
    });
    this.claims.set(ref, [...manual, ...auto]);
    this.versions.set(ref, (this.versions.get(ref) ?? 1) + 1);
    const warnings = this.warnings;
    this.warnings = [];
    return { value: { ...this.answer(ref), warnings }, etag: this.etag(ref) };
  }
}

export function provideClaimsFakes(): Provider[] {
  return [{ provide: ClaimsApi, useClass: FakeClaimsApi }];
}
