import { Injectable, Provider } from '@angular/core';
import { ClaimReservationOwner, ClaimsApi, RepositoryClaim, RepositoryClaims, RepositoryClaimsInput } from '../claims-api';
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
    const auto = before.filter((c) => c.source === 'auto' && !input.claims.some((m) => m.pattern === c.pattern));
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
