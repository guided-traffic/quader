import { Injectable, inject } from '@angular/core';
import { ApiError } from '../../app/api/problem';
import { seg } from '../../app/api/query';
import type { MissingForNow } from '../../app/core/http/missing-for-now';
import { BastionData } from './http';

/** A package's state document (bastion.md R-BAS-103, Q-BAS-182335), which the catalogue holds only while one of its members is set. */
interface PackageStateDocument {
  /** The kinds of the package's documents that could not be read for the catalogue, which holds none of them until they can. */
  readonly unread?: readonly string[];
  /** The catalogue holds nothing else of the package, which is public still. */
  readonly withheld?: boolean;
}

/** How long one read of a package's state serves the documents of the package a page reads with it. */
const SHARED_MS = 5_000;

/**
 * The failure of a document the catalogue lacks for now: its `404` as a failure that may pass, so that a view shows its notice and reads
 * again by itself (api-and-ui.md R-UI-216), where a plain `404` is the answer "none".
 */
export function missingForNow(answer: ApiError, code: MissingForNow): ApiError {
  return new ApiError(503, { code }, answer.requestId, null, { ...answer.answer, body: null, bodyLength: null });
}

/**
 * Tells a document of a package that the catalogue has none of from one it lacks for now (bastion.md Q-BAS-182335). The state is asked for
 * only after a `404`, so a package that stands whole costs no read more.
 */
@Injectable({ providedIn: 'root' })
export class PackageStates {
  private readonly data = inject(BastionData);
  private readonly states = new Map<string, { readonly at: number; readonly state: Promise<PackageStateDocument | null> }>();

  /** The document, its `404` judged by the package's state; `grades` says that it is the one of the package's grades. */
  async judge<T>(packageId: string, doc: Promise<T>, grades = false): Promise<T> {
    try {
      return await doc;
    } catch (e) {
      if (!(e instanceof ApiError) || e.status !== 404) throw e;
      const state = await this.state(packageId);
      if (state?.withheld) throw missingForNow(e, 'package_withheld');
      if (grades && state?.unread?.includes('packageVulnerabilities')) throw missingForNow(e, 'package_grades_unread');
      throw e;
    }
  }

  private state(packageId: string): Promise<PackageStateDocument | null> {
    const kept = this.states.get(packageId);
    if (kept && Date.now() - kept.at < SHARED_MS) return kept.state;
    const state = this.data.get<PackageStateDocument>(`packages/${seg(packageId)}/state`).catch((e: unknown) => {
      // None, or none readable: the 404 stands as it is.
      if (e instanceof ApiError) return null;
      this.states.delete(packageId);
      throw e;
    });
    this.states.set(packageId, { at: Date.now(), state });
    return state;
  }
}
