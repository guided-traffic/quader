import { BastionContact } from '../../api/bastions-api';

interface Entry {
  readonly presence: BastionContact['presence'];
}

/**
 * The entries, contacts or reports, of the replicas that run or are silent: no figure or warning of the card comes from one that said
 * goodbye or was replaced, or from a contact outside the listed networks (R-UI-240). The main installation decides which is which
 * (`presence`, Q-BAS-78240, Q-BAS-152060), never the browser.
 */
export function standing<T extends Entry>(entries: readonly T[]): T[] {
  return entries.filter((e) => e.presence === 'running' || e.presence === 'silent');
}

/** The entries of the registration's replicas, the earlier ones included: every one but the contacts from outside the listed networks. */
export function replicasOf<T extends Entry>(entries: readonly T[]): T[] {
  return entries.filter((e) => e.presence !== 'unlisted');
}
