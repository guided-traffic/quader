/*
 * The choice of a remote's client certificate (repositories-and-proxy.md R-REPO-034, Q-UI-2117): a certificate is presented only to the
 * hosts its patterns match, so the field offers those that match the upstream's host, each with its hosts; a stored choice that matches
 * none stays visible, marked, as the server refuses it at the save (422 certificate_host_refused, Q-REPO-593).
 */

/** What the field reads of a stored certificate. */
export interface CertificateHosts {
  readonly name: string;
  readonly hosts: readonly string[];
}

/** One option of the field; `unmatched` marks a stored choice whose hosts the upstream's host is outside. */
export interface CertificateOption {
  readonly value: string;
  readonly label: string;
  readonly unmatched: boolean;
}

/**
 * Whether a host matches a pattern of a certificate's hosts, the server's rule (`outbound.HostIn`, Go's `path.Match` with `*` and `?`,
 * compared in lower case): `*` stands for any run of characters, `?` for one; a pattern holds no other wildcard (internal/hostpattern).
 */
export function hostMatches(pattern: string, host: string): boolean {
  const source = [...pattern.toLowerCase()]
    .map((c) => (c === '*' ? '[^/]*' : c === '?' ? '[^/]' : c.replace(/[.*+?^${}()|[\]\\-]/g, '\\$&')))
    .join('');
  return new RegExp(`^${source}$`).test(host.toLowerCase());
}

/** The host of an upstream URL as the server reads it, without brackets; '' for a URL that does not read or has none. */
export function upstreamHost(url: string): string {
  try {
    return new URL(url.trim()).hostname.replace(/^\[|\]$/g, '').toLowerCase();
  } catch {
    return '';
  }
}

/**
 * The options of the field: None, then by name every certificate whose hosts match the upstream's host (every certificate while the URL
 * names no host), its hosts beside its name; a stored choice is always there, marked where it matches none, and by its name alone where
 * the list does not hold it (who may not read the list, or a certificate removed since).
 */
export function certificateChoices(
  certificates: readonly CertificateHosts[],
  stored: string,
  url: string,
  words: { readonly none: string; readonly notFor: (host: string) => string },
): CertificateOption[] {
  const host = upstreamHost(url);
  const fits = (c: CertificateHosts): boolean => host === '' || c.hosts.some((p) => hostMatches(p, host));
  const out = certificates
    .filter((c) => c.name === stored || fits(c))
    .map((c) => {
      const unmatched = !fits(c);
      const label = `${c.name} (${c.hosts.join(', ')})`;
      return { value: c.name, label: unmatched ? `${label} – ${words.notFor(host)}` : label, unmatched };
    });
  if (stored !== '' && !certificates.some((c) => c.name === stored)) out.push({ value: stored, label: stored, unmatched: false });
  out.sort((a, b) => a.value.localeCompare(b.value));
  return [{ value: '', label: words.none, unmatched: false }, ...out];
}
