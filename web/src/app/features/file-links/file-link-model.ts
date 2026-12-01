import type { FileLink, FileLinkState } from '../../api/file-links-api';
import { RepositoryDestinations, destinationLabel, mainDestinationLabel } from '../../views/packages/destinations';

/** One address a link works at: where it is, in words, and the link at its base URL. */
export interface LinkAddress {
  readonly label: string;
  readonly url: string;
  /** A Bastion's deployment, which faces the internet; false for this installation. */
  readonly bastion: boolean;
}

/**
 * The addresses of a live link (R-UI-278, bastion.md R-BAS-139): each deployment of a Bastion that distributes the repository first, in
 * the member's order (they face the internet, where a link is usually sent), then this installation's. The installation's is the API's
 * `url`; a Bastion's is its base URL and the link's `address`. A link without them (revoked, or listed) has none; where the repository's
 * destinations could not be read, the installation's alone.
 */
export function linkAddresses(link: Pick<FileLink, 'url' | 'address'>, destinations: RepositoryDestinations | null): readonly LinkAddress[] {
  const { url, address } = link;
  if (!url || !address) return [];
  const out: LinkAddress[] = [];
  const seen = new Set<string>();
  for (const d of destinations?.bastions ?? []) {
    const base = d.address.replace(/(?<!\/)\/+$/, '');
    if (base === '' || seen.has(base.toLowerCase())) continue;
    seen.add(base.toLowerCase());
    out.push({ label: destinationLabel(d), url: base + address, bastion: true });
  }
  out.push({ label: mainDestinationLabel(destinations?.main ?? null), url, bastion: false });
  return out;
}

/** The state of a link in a word (R-UI-278): it opens the file, a publisher revoked it, or its file was deleted. */
export function linkStateWord(state: FileLinkState): string {
  switch (state) {
    case 'active':
      return $localize`:@@file-links.state.active:Active`;
    case 'revoked':
      return $localize`:@@file-links.state.revoked:Revoked`;
    case 'fileDeleted':
      return $localize`:@@file-links.state.file-deleted:File deleted`;
  }
}

/** The links of a file as the dialog lists them: the live ones first, each group newest first as the API answers it. */
export function linksInOrder(links: readonly FileLink[]): readonly FileLink[] {
  return [...links.filter((l) => l.state === 'active'), ...links.filter((l) => l.state !== 'active')];
}
