/**
 * A key named by its owner's words, never by its fingerprint or key ID (R-UI-283): an X.509 certificate's subject by its common name,
 * else its organisation ("CN=Acme Release Signing,O=Acme Corp" is "Acme Release Signing"); an OpenPGP key by its user ID as the key states
 * it ("Debian Archive Automatic Signing Key (12/bookworm) <ftpmaster@debian.org>"); null where the material names nobody (a bare public
 * key, whose only name is npm's key ID, a hash).
 */
export function keyOwnerName(subject: string | null | undefined): string | null {
  const s = subject?.trim() ?? '';
  if (s === '' || /^sha(?:1|256|384|512):/i.test(s) || /^[0-9A-Fa-f\s:]{16,}$/.test(s)) return null;
  // A distinguished name: its attributes split at the commas that do not stand escaped in a value.
  if (/^(?:[A-Za-z][\w.-]*|\d+(?:\.\d+)+)=/.test(s)) {
    const attrs = new Map<string, string>();
    for (const part of s.split(/(?<!\\),/)) {
      const at = part.indexOf('=');
      if (at > 0) attrs.set(part.slice(0, at).trim().toUpperCase(), part.slice(at + 1).trim().replace(/\\(.)/g, '$1'));
    }
    return attrs.get('CN') || attrs.get('O') || attrs.get('OU') || null;
  }
  return s;
}
