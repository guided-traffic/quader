import { ApiError } from '../../api/problem';
import { SigningIdentity } from '../../api/signing-api';
import { fieldMessage } from '../field-errors';
import { reasonWords } from '../field-words';

const DAY_MS = 86_400_000;
/** The validity is shown amber from 14 days before the certificate's end (R-SIG-045, R-SIG-056, R-SIG-057). */
export const SIGNING_WARN_DAYS = 14;

/** The validity of an identity's certificate against `now`: ended, ending within the warning window, or fine. */
export function signingValidity(identity: Pick<SigningIdentity, 'notAfter'>, now: number): 'expired' | 'soon' | 'ok' {
  if (!identity.notAfter) return 'ok';
  const left = Date.parse(identity.notAfter) - now;
  if (left <= 0) return 'expired';
  return left < SIGNING_WARN_DAYS * DAY_MS ? 'soon' : 'ok';
}

/** Whole days left until the certificate's end, rounded up: "expires in 12 days" (R-SIG-056). */
export function signingDaysLeft(identity: Pick<SigningIdentity, 'notAfter'>, now: number): number {
  return identity.notAfter ? Math.max(1, Math.ceil((Date.parse(identity.notAfter) - now) / DAY_MS)) : 0;
}

/** The key types a key request makes, the default first (Q-SIG-425). */
export const SIGNING_REQUEST_KEY_TYPES = ['ecdsa-p256', 'ecdsa-p384', 'rsa-3072'] as const;

/** A key type as a signature's signer names it (Q-SIG-53): "ECDSA P-256", "RSA 3072". The names are the algorithms', not translated. */
export function signingKeyTypeText(type: SigningIdentity['keyType']): string {
  switch (type) {
    case 'ecdsa-p256':
      return 'ECDSA P-256';
    case 'ecdsa-p384':
      return 'ECDSA P-384';
    case 'rsa-2048':
      return 'RSA 2048';
    case 'rsa-3072':
      return 'RSA 3072';
    case 'rsa-4096':
      return 'RSA 4096';
  }
}

/**
 * The check a refusal of R-SIG-045 names, in plain words (R-SIG-055): the server writes `<its detail> (<check>)` into a field error of
 * the upload and the import, and into the refused pair of the Helm values' files (R-SIG-046). Null for a check this UI does not know.
 */
export function signingCheckText(check: string): string | null {
  return check ? reasonWords(`signing_${check}`) : null;
}

/**
 * A refusal of R-SIG-045 in two parts (the refused pair of the Helm values' files): the check in the page's words (null for a text
 * without a check) and the server's detail, which is English whatever the page's language, so that a page marks it as such
 * (`lang="en"`) and keeps it apart.
 */
export function signingRefusalParts(reason: string): { readonly plain: string | null; readonly detail: string } {
  const trimmed = reason.trim();
  const match = /\(([a-z_]+)\)$/.exec(trimmed);
  const plain = match ? signingCheckText(match[1] ?? '') : null;
  const detail = trimmed.charAt(0).toUpperCase() + trimmed.slice(1) + (trimmed.endsWith('.') ? '' : '.');
  return { plain, detail };
}

/**
 * The error under a field of the material (`/chain`, `/ca`, `/key`): a refusal of R-SIG-045 says its check in plain words by the reason
 * `signing_<check>` (Q-UI-2557); the server's detail with the dates of a certificate stands under the technical details.
 */
export function signingFieldError(error: ApiError | null, pointer: string): string | null {
  const problem = error?.fieldErrors.get(pointer);
  return problem ? fieldMessage(problem) : null;
}

/** The state of an identity in words (R-SIG-045); the colour of a badge is a second signal, never the only one. */
export function signingStateText(identity: SigningIdentity): string {
  switch (identity.state) {
    case 'pending':
      return $localize`:@@signing.state.pending:Waiting for its certificate`;
    case 'announced':
      return $localize`:@@signing.state.announced:Announced: listed, does not sign yet`;
    case 'current':
      return $localize`:@@signing.state.current:Current: signs`;
    case 'previous':
      return $localize`:@@signing.state.previous:Previous: its npm signatures stay valid`;
    default:
      return $localize`:@@signing.state.retired:Retired`;
  }
}

/** Where an identity comes from (R-SIG-046, R-SIG-047). */
export function signingSourceText(identity: Pick<SigningIdentity, 'source'>): string {
  return identity.source === 'configuration'
    ? $localize`:@@signing.source.configuration:From the Helm configuration`
    : $localize`:@@signing.source.upload:Uploaded in the admin area`;
}
