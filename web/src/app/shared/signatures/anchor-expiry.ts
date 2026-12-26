import { SignatureAnchor } from '../../api/signatures-api';

/** What the expiries of an anchor's keys or certificates say about the anchor as a whole ({@link anchorExpiry}). */
export interface AnchorExpiry {
  /** The next expiry among the valid members, or the last one once every member has expired; null where no valid member has one. */
  readonly at: string | null;
  /** Every member has expired: the anchor verifies no signature made since. */
  readonly allExpired: boolean;
  /** How many members have expired, of how many. */
  readonly expired: number;
  readonly members: number;
}

/**
 * When an anchor stops verifying new signatures (R-SIG-036, Q-UI-1876): an anchor holds up to 32 keys or certificates, and one that is
 * valid at `now` keeps it alive, so an expired member beside it, kept to judge the signatures made in its time, is no expiry of the anchor.
 */
export function anchorExpiry(anchor: Pick<SignatureAnchor, 'fingerprints'>, now: number): AnchorExpiry {
  const ends = anchor.fingerprints.map((f) => f.notAfter ?? null);
  const isPast = (at: string | null): at is string => at !== null && Date.parse(at) <= now;
  const past = ends.filter(isPast);
  const allExpired = past.length > 0 && past.length === ends.length;
  const byTime = (allExpired ? past : ends.filter((at): at is string => at !== null && !isPast(at))).sort((x, y) => Date.parse(x) - Date.parse(y));
  return { at: (allExpired ? byTime.at(-1) : byTime[0]) ?? null, allExpired, expired: past.length, members: ends.length };
}

/** The line under the expiry of an anchor some of whose members have expired: "2 of 3 expired, kept for older signatures". */
export function expiredMembersText(e: AnchorExpiry): string {
  return $localize`:@@sig.anchor.expired-members:${e.expired}:expired: of ${e.members}:members: expired, kept for older signatures`;
}

/** {@link expiredMembersText} as a sentence that names the members by the anchor's kind, its tooltip (R-UI-300). */
export function expiredMembersTip(kind: SignatureAnchor['kind'], e: AnchorExpiry): string {
  if (kind === 'ca') {
    return e.expired === 1
      ? $localize`:@@sig.anchor.expired-certificates-one:1 of ${e.members}:members:\u00a0certificates has expired. It is kept so that older signatures still verify.`
      : $localize`:@@sig.anchor.expired-certificates:${e.expired}:expired: of ${e.members}:members:\u00a0certificates have expired. They are kept so that older signatures still verify.`;
  }
  return e.expired === 1
    ? $localize`:@@sig.anchor.expired-keys-one:1 of ${e.members}:members:\u00a0keys has expired. It is kept so that older signatures still verify.`
    : $localize`:@@sig.anchor.expired-keys:${e.expired}:expired: of ${e.members}:members:\u00a0keys have expired. They are kept so that older signatures still verify.`;
}

/** What "expired" means for an anchor without a valid member, the word's tooltip: a timestamping anchor knows no signer (R-SIG-008). */
export function expiredAnchorTip(anchor: Pick<SignatureAnchor, 'ca'>): string {
  return anchor.ca?.use === 'timestamping'
    ? $localize`:@@sig.anchor.expired-tip-timestamping:This anchor has expired: it confirms no timestamp made since.`
    : $localize`:@@sig.anchor.expired-tip:This anchor has expired: it verifies no signature made since.`;
}
