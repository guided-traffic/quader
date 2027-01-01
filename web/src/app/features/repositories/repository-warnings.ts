import { Repository, RepositoryWarning } from '../../api/repositories-api';
import { clientsLoweredWarning } from '../upstream/upstream-words';
import { memberInactiveText } from './well-known-members';

/** The warnings of a stored setting, which the settings page shows as long as the setting stands (`standingWarnings`). */
const STANDING: readonly RepositoryWarning['code'][] = [
  'rpm_expired_keys_accepted',
  'deb_expired_keys_accepted',
  'deb_expired_releases_accepted',
];

/** The warnings a write answered, in words, without those the settings page shows for the stored document anyway. */
export function writeWarnings(warnings: readonly RepositoryWarning[] | undefined, members: readonly string[] = []): readonly string[] {
  return (warnings ?? []).filter((w) => !STANDING.includes(w.code)).map((w) => repositoryWarningText(w, members));
}

/**
 * What the settings page of a repository warns of while it is stored so: a remote that accepts signatures of expired keys (Q-RPM-14500), a
 * Debian remote that accepts releases past their Valid-Until (Q-DEB-23060).
 */
export function standingWarnings(repo: Repository | null): readonly string[] {
  const codes: RepositoryWarning['code'][] = [];
  if (repo?.rpm?.acceptExpiredKeys === true || repo?.deb?.acceptExpiredKeys === true) codes.push('rpm_expired_keys_accepted');
  if (repo?.deb?.acceptExpiredReleases === true) codes.push('deb_expired_releases_accepted');
  return codes.map((code) => repositoryWarningText({ code, detail: '' }));
}

/**
 * The sentence of a warning a repository's write answered (R-UI-214): the screen says it per code in its own language and never
 * shows the API's English `detail`, which is written for a reader of the API. `members` names a virtual repository's members, so
 * that `member_inactive` can name the member it is about.
 */
export function repositoryWarningText(w: RepositoryWarning, members: readonly string[] = []): string {
  switch (w.code) {
    case 'member_inactive':
      return memberInactiveText(w.pointer, members);
    case 'no_members':
      return $localize`:@@repo.warning.no-members:The virtual repository has no members, so it resolves nothing.`;
    case 'dependency_confusion_unprotected':
      return $localize`:@@repo.warning.unprotected:The virtual repository has local and remote members, no pin rule, and its local members claim no names: a public package can take the place of an internal name that is not published yet.`;
    case 'pattern_unscoped_only':
      return $localize`:@@repo.warning.unscoped-only:The pattern * matches names without a scope only. Add @*/* for every scoped name, or use ** for every name.`;
    case 'claim_overlaps':
      // A repository switched on again: its stored claims, whose number only the API's sentence names.
      if (w.pointer === '/disabled') {
        return $localize`:@@repo.warning.claims-overlap:At least one claim of this repository overlaps a claim of another repository; the more specific claim decides where a name is resolved from.`;
      }
      return $localize`:@@repo.warning.claim-overlaps:A pattern overlaps a claim of another repository; the more specific claim decides where a name is resolved from.`;
    case 'reservation_names_owned':
      return $localize`:@@repo.warning.reservation-names-owned:Names under a reservation that already have other owners keep them; the reservation decides only who publishes a new name.`;
    case 'reservations_inert':
      return $localize`:@@repo.warning.reservations-inert:Package ownership is off, so the reservations of this repository decide nothing until it is switched on again.`;
    case 'deb_upstream_unverified':
      return $localize`:@@repo.warning.deb-unverified:The remote has no upstream keys: it stores what its upstream sends, and its clients verify it with their own keyrings.`;
    case 'rpm_expired_keys_accepted':
    case 'deb_expired_keys_accepted':
      return $localize`:@@repo.warning.expired-keys-accepted:The remote accepts signatures of keys that have expired since: right for an archive that no longer changes, wrong for a repository that is still updated.`;
    case 'deb_expired_releases_accepted':
      return $localize`:@@repo.warning.expired-releases-accepted:The remote takes releases past their Valid-Until, so an old state held back or replayed on the way is not noticed: right for an archive that no longer changes, wrong for a repository that is still updated.`;
    case 'plain_http_upstream':
      return $localize`:@@repo.warning.plain-http:The upstream is reached over plain http: credentials and content cross the network unprotected.`;
    case 'source_network_single_address':
      return $localize`:@@repo.warning.single-address:The source network holds a single address, which fits one replica at most. Enter the network the replicas' addresses come from.`;
    case 'unused_cache_removed':
      return $localize`:@@repo.warning.unused-cache-removed:Cached content no client used for this period is removed. What the upstream no longer has cannot be fetched again.`;
    case 'mirror_unbounded':
      return $localize`:@@repo.warning.mirror-unbounded:The mirror has neither a scope with a fixed prefix nor a storage limit: it stores everything the upstream offers and the rules deliver.`;
    case 'public_populates_remote':
      return $localize`:@@repo.warning.public-fills:A request without a credential at this installation fills the cache of this repository, because filling it needs only the right to read; one through a Bastion never does. To let only a caller who may deploy fill it, set its cache fill action to deploy through the API.`;
    case 'public_not_allowed_lowered':
      return clientsLoweredWarning();
  }
}
