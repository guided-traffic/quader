import type { ClientSetup } from '../../api/packages-api';
import { typedName } from '../../shared/sentence';

/**
 * What stands above the snippets of a client setup or a guide whose addresses are not the page's own (R-EP-005, Q-EP-64020): the host
 * the clients use, or whom to ask where the installation has none the reader may be told of; a visitor, who is told of none, may sign
 * in first. null where the page's host serves them. The host is marked as a name (`quader-sentence`).
 */
export function clientsElsewhere(host: ClientSetup['host'] | undefined, visitor: boolean): string | null {
  if (!host) return null;
  if (host.name === null) {
    return visitor
      ? $localize`:@@setup.host.visitor:This host serves no packages. Sign in, or ask an administrator, to learn which host does.`
      : servesNoPackages();
  }
  return $localize`:@@setup.host.elsewhere:Clients use ${typedName(host.name)}:host:: this host serves no packages.`;
}

/** The sentence of a page whose host serves no packages where no other can be named to its reader (Q-EP-65420). */
export function servesNoPackages(): string {
  return $localize`:@@setup.host.nowhere:This host serves no packages. Ask an administrator which host does.`;
}

/** What stands in the place of the button that creates a token where the clients' host takes none a reader creates; null everywhere else. */
export function noTokenHere(host: ClientSetup['host'] | undefined): string | null {
  return host?.name && !host.personalTokens
    ? $localize`:@@setup.host.no-token:A token created here is not accepted by ${typedName(host.name)}:host:. Ask an administrator for a token for that host.`
    : null;
}

/** What stands in the place of the publish snippets where the reader may publish and no host takes it; null everywhere else. */
export function publishNowhere(host: ClientSetup['host'] | undefined): string | null {
  return host?.publishLeftOut
    ? $localize`:@@setup.host.no-publish:No host of this installation takes a publish. Ask an administrator.`
    : null;
}
