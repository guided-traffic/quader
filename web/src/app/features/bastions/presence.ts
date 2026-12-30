import { BastionContact } from '../../api/bastions-api';

/**
 * The entries, contacts or reports, of the replicas that run or are silent: no figure, warning or offer of the card comes from one that
 * said goodbye or was replaced (R-UI-240). The main installation decides which is which (`presence`, Q-BAS-78240), never the browser.
 */
export function standing<T extends { readonly presence: BastionContact['presence'] }>(entries: readonly T[]): T[] {
  return entries.filter((e) => e.presence !== 'earlier');
}
