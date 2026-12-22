import type { QueryParams } from './client';

/** Drops empty filter values so that a cleared field does not become `?q=`. */
export function cleanQuery(filters: object): QueryParams {
  const out: Record<string, string | number | boolean | readonly string[]> = {};
  for (const [name, value] of Object.entries(filters)) {
    if (value === undefined || value === null || value === '') continue;
    out[name] = value as string | number | boolean | readonly string[];
  }
  return out;
}

/** The sort of an address or of a column header where it is one of the list's own, else undefined: an address edited by hand never reaches the API. */
export function knownSort<S extends string>(value: string | undefined, known: readonly S[]): S | undefined {
  return known.find((s) => s === value);
}

/**
 * One segment of a path the UI requests, in the main installation's application and the Bastion's (R-API-002, R-BAS-103): every byte
 * but the unreserved characters of RFC 3986 as `%XX`, so a username's `@` and `+`, a principal reference's `:` and a catalogue path
 * are read back as written, and the address a person copies is the one the server reads. A segment `.` or `..` is refused before any
 * request: the browser's URL parser removes a dot segment, escaped as `%2E` too, so the request would address another resource.
 */
export function seg(value: string): string {
  if (value === '.' || value === '..') throw new DotSegmentError(value);
  return encodeURIComponent(value).replace(/[!'()*]/g, (c) => `%${c.charCodeAt(0).toString(16).toUpperCase()}`);
}

/** A value that would be a dot segment of a request's path: no request is made with it. */
export class DotSegmentError extends Error {
  constructor(readonly value: string) {
    super(`"${value}" cannot be one segment of a request's path: the browser would resolve it to another address.`);
    this.name = 'DotSegmentError';
  }
}

/** The query parameters of a write's confirmations, the shadowing's and the terms', each only where given; none without either. */
export function confirmations(
  confirmShadowing: string | null,
  termsAccepted: string | null,
): Readonly<Record<string, string>> | undefined {
  if (!confirmShadowing && !termsAccepted) return undefined;
  return { ...(confirmShadowing ? { confirmShadowing } : {}), ...(termsAccepted ? { termsAccepted } : {}) };
}
