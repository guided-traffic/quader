import { Injectable, LOCALE_ID, inject } from '@angular/core';
import { ClaimsApi, ReleasedName, RepositoryClaims } from '../../api/claims-api';
import { ApiError } from '../../api/problem';
import { Versioned } from '../../api/repositories-api';
import { Confirm } from '../../shared/confirm-dialog';
import { pairWords } from '../../shared/in-front';
import { asApiError } from '../../shared/paged-resource';
import { inputOf, rowsOf } from './names-model';
import { ShadowingConfirm, shadowingOf } from './shadowing-dialog';

/** How often a removal is written again on a new tag, where a first publish claimed a name in between. */
const ATTEMPTS = 3;

/** What follows from the removal of an automatic claim of `local` (Q-UI-143400): which repository serves the package then. */
export function releasedText(local: string, said: ReleasedName | null, locale: string): string {
  if (!said?.asked) return $localize`:@@repo.names.released.nobody:Without the claim too, no virtual repository asks a remote repository for this package.`;
  const { where, from } = pairWords(said, locale);
  return said.holds
    ? $localize`:@@repo.names.released.held:Without the claim, the package comes from ${local}:local: first in ${where}:virtual:, then from ${from}:remote:.`
    : $localize`:@@repo.names.released.not-held:No version of this package is in ${local}:local:. Without the claim, it comes from ${from}:remote: in ${where}:virtual:.`;
}

/**
 * Removes the claim a first publish made of a name (R-REPO-023, R-UI-087), for the section **Names** and the page of all such names: the
 * question says which repository serves the package afterwards, and the write keeps every claim made by hand as the server holds it, not as
 * an open form shows it. The question is the confirmation of the shadowing check (R-REPO-048) where the check names this package alone and
 * the question said that a remote repository serves it; any other refusal asks in its own dialog.
 */
@Injectable({ providedIn: 'root' })
export class ReleaseName {
  private readonly api = inject(ClaimsApi);
  private readonly confirm = inject(Confirm);
  private readonly shadowing = inject(ShadowingConfirm);
  private readonly locale = inject(LOCALE_ID);

  /** Whether the claim is gone: removed now, or already before. False where the person cancelled. */
  async remove(ref: string, name: string): Promise<boolean> {
    const said = await this.api.released(ref, name);
    const answer = await this.confirm.ask({
      title: $localize`:@@repo.names.release.title:Remove the claim of ${name}:name:?`,
      agentForm: 'putRepositoryClaims',
      lines: [releasedText(ref, said, this.locale)],
      confirmLabel: $localize`:@@repo.names.release.confirm:Remove claim`,
    });
    if (answer === null) return false;
    for (let attempt = 1; ; attempt++) {
      try {
        return (await this.write(ref, name, said?.asked === true)) !== null;
      } catch (e) {
        const error = asApiError(e);
        if (error.status === 422 && error.fieldErrors.has('/removeAuto/0')) return true; // someone else removed it
        if (error.status !== 412 || attempt === ATTEMPTS) throw error;
      }
    }
  }

  private async write(ref: string, name: string, asked: boolean): Promise<Versioned<RepositoryClaims> | null> {
    const stored = await this.api.get(ref);
    const input = inputOf(rowsOf(stored.value.claims));
    if (input === null) {
      const detail = $localize`:@@repo.names.withheld:The owners of a reservation could not be shown just now, so the names cannot be changed.`;
      throw new ApiError(409, { code: 'conflict', detail }, null);
    }
    const put = (confirmation: string | null) => this.api.put(ref, { ...input, removeAuto: [name] }, stored.etag, confirmation);
    return this.shadowing.run(async (confirmation) => {
      try {
        return await put(confirmation);
      } catch (e) {
        const refusal = shadowingOf(asApiError(e));
        const only = refusal !== null && [...refusal.shadowed, ...refusal.unchecked].every((n) => n === name);
        if (confirmation !== null || !asked || !only) throw e;
        return put(refusal.confirmation);
      }
    }, 'claims');
  }
}
