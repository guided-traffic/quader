import { SignatureAnchor } from '../../api/signatures-api';

/** What the end of a timestamping authority does, null for every other anchor: an authority knows no signer, it proves a time (R-SIG-007). */
export function authorityEndText(anchor: Pick<SignatureAnchor, 'ca'>): string | null {
  return anchor.ca?.use === 'timestamping'
    ? $localize`:@@sig.anchor.end-text-timestamping:Signatures whose time only this authority proved are checked again without it.`
    : null;
}

/** What the removal of a trust anchor does, in the question before it (R-SIG-036, R-SIG-037). */
export function anchorRemovalText(anchor: Pick<SignatureAnchor, 'ca'>): string {
  return (
    authorityEndText(anchor) ??
    $localize`:@@sig.anchor.remove-text:The signatures it knows read "Signed · signer not trusted" unless another anchor knows their signer.`
  );
}
