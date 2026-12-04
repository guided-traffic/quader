/*
 * The addresses of the audit log's search (api-and-ui.md R-UI-037): an IPv4 or IPv6 address or a network in CIDR notation is recognised
 * as it is typed and becomes the `address` filter, which the server reads as PostgreSQL `inet` and matches with `<<=`
 * (operations-and-observability.md R-OPS-017). The browser only recognises the text; the server decides and refuses a malformed one.
 */

/** A recognised address or network: its text as the filter sends it and whether it is a network. */
export interface AddressText {
  readonly value: string;
  readonly network: boolean;
}

const V4_PART = /^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)$/;

/** The 4 bytes of an IPv4 address, or null. */
function v4(text: string): number[] | null {
  const parts = text.split('.');
  if (parts.length !== 4 || !parts.every((p) => V4_PART.test(p))) return null;
  return parts.map(Number);
}

/** The 8 groups of an IPv6 address (an IPv4 tail counts as two), or null; no zone. */
function v6(text: string): number[] | null {
  if (!text.includes(':') || text.includes('%')) return null;
  const halves = text.split('::');
  if (halves.length > 2) return null;
  const groups = (s: string): number[] | null => {
    if (s === '') return [];
    const out: number[] = [];
    const parts = s.split(':');
    for (let i = 0; i < parts.length; i++) {
      const p = parts[i]!;
      if (i === parts.length - 1 && p.includes('.')) {
        const b = v4(p);
        if (!b) return null;
        out.push((b[0]! << 8) | b[1]!, (b[2]! << 8) | b[3]!);
      } else if (/^[0-9a-fA-F]{1,4}$/.test(p)) {
        out.push(parseInt(p, 16));
      } else {
        return null;
      }
    }
    return out;
  };
  const head = groups(halves[0]!);
  const tail = halves.length === 2 ? groups(halves[1]!) : [];
  if (!head || !tail) return null;
  if (halves.length === 1) return head.length === 8 ? head : null;
  const fill = 8 - head.length - tail.length;
  return fill >= 1 ? [...head, ...Array<number>(fill).fill(0), ...tail] : null;
}

/** An address or a network as typed, or null for any other text. */
export function addressOf(text: string): AddressText | null {
  const t = text.trim();
  const slash = t.indexOf('/');
  const host = slash < 0 ? t : t.slice(0, slash);
  const bits = slash < 0 ? null : t.slice(slash + 1);
  const width = v4(host) ? 32 : v6(host) ? 128 : 0;
  if (width === 0) return null;
  if (bits === null) return { value: host, network: false };
  if (!/^\d{1,3}$/.test(bits) || Number(bits) > width) return null;
  return { value: `${host}/${Number(bits)}`, network: true };
}

/** The bits of an address, most significant first: 32 for IPv4, 128 for IPv6 (an IPv4 written as IPv6 is IPv4). */
function bitsOf(address: string): string | null {
  const four = v4(address);
  if (four) return four.map((b) => b.toString(2).padStart(8, '0')).join('');
  const six = v6(address);
  if (!six) return null;
  const all = six.map((g) => g.toString(2).padStart(16, '0')).join('');
  // ::ffff:a.b.c.d is the IPv4 address a.b.c.d, as the server stores it.
  return all.startsWith('0'.repeat(80) + '1'.repeat(16)) ? all.slice(96) : all;
}

/** Whether an address lies in an address or a network (`<<=`), each family alone. */
export function inNetwork(address: string, network: string): boolean {
  const [host, bits] = network.split('/');
  const a = bitsOf(address);
  const n = bitsOf(host ?? '');
  if (a === null || n === null || a.length !== n.length) return false;
  const len = bits === undefined ? n.length : Number(bits);
  return a.slice(0, len) === n.slice(0, len);
}
