import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient } from './client';
import { Versioned, repositoryUrl } from './repositories-api';
import { Schema } from './types';

/**
 * One namespace claim of a local repository (R-REPO-023), with its reservation (R-AUTHZ-018 rule 1) or `null`. The reservation's `owners`
 * are `null` for a caller who neither manages the repository nor reads its configuration (Q-API-629), `[]` when none is left.
 */
export type RepositoryClaim = Schema<'RepositoryClaim'>;
/** One owner of a reservation: its identity, its name when recorded, when and by whom. */
export type ClaimReservationOwner = Schema<'ClaimReservationOwner'>;
/** The manual claims of a repository and the number of its automatic ones; a write's answer carries its warnings. */
export type RepositoryClaims = Schema<'RepositoryClaims'>;
/** How many names first publishes claimed, and the most a repository takes (Q-REPO-747). */
export type RepositoryAutoClaims = Schema<'RepositoryAutoClaims'>;
/** The complete set of manual claims a write stores. */
export type RepositoryClaimsInput = Schema<'RepositoryClaimsInput'>;

/**
 * The namespace claims of a local repository and their reservations (R-REPO-023, R-AUTHZ-018, Q-AUTHZ-344): the read for `read` on the
 * repository, the write of every manual claim for `manage` (a claim of scope `global` also `repositories:write-config`), with the
 * loaded `ETag` and recent authentication. `ref` is the repository's `<project>/<key>`.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpClaimsApi) })
export abstract class ClaimsApi {
  /** `GET …/repositories/{key}/claims`: the manual claims and the number of the automatic ones, with the `ETag` a write takes. */
  abstract get(ref: string): Promise<Versioned<RepositoryClaims>>;
  /**
   * `PUT …/repositories/{key}/claims`: replaces the manual claims; the automatic ones stay. `confirmShadowing` is the `confirmation` of
   * a refusal `shadowing_unconfirmed` (R-REPO-048, Q-REPO-502).
   */
  abstract put(ref: string, input: RepositoryClaimsInput, etag: string, confirmShadowing?: string | null): Promise<Versioned<RepositoryClaims>>;
}

@Injectable()
export class HttpClaimsApi extends ClaimsApi {
  private readonly client = inject(ApiClient);

  override async get(ref: string): Promise<Versioned<RepositoryClaims>> {
    const r = await this.client.getJson<RepositoryClaims>(`${repositoryUrl(ref)}/claims`);
    return { value: r.body, etag: r.etag ?? '' };
  }

  override async put(
    ref: string,
    input: RepositoryClaimsInput,
    etag: string,
    confirmShadowing: string | null = null,
  ): Promise<Versioned<RepositoryClaims>> {
    const r = await this.client.put<RepositoryClaims>(
      `${repositoryUrl(ref)}/claims`,
      input,
      etag,
      confirmShadowing ? { confirmShadowing } : undefined,
    );
    return { value: r.body, etag: r.etag ?? '' };
  }
}
