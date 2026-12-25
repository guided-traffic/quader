import type { OutboundProxy, OutboundProxyInput, OutboundProxyPatch, OutboundProxyScope } from '../../api/outbound-proxies-api';
import { addressText } from '../../shared/drafts';

/*
 * The editor of a named outbound proxy (repositories-and-proxy.md R-REPO-037) as a draft: the name, the address, the user, the password
 * (write-only: what was typed in this session, and whether the proxy holds one), the scopes it is the default for and the host patterns
 * that bypass it, one per line. The server checks again and its refusal is shown whole.
 */

/** The name's rule, the server's and the table's (`outbound_proxies.name`). */
export const PROXY_NAME = /^[a-z0-9][a-z0-9._-]{0,63}$/;
export const BYPASS_MAX = 256;
export const SCOPES: readonly OutboundProxyScope[] = ['repositories', 'system'];

export interface ProxyDraft {
  readonly name: string;
  readonly url: string;
  readonly username: string;
  /** What was typed; sent as `{"value": ...}` and never read back. */
  readonly password: string;
  /** The proxy holds a sealed value or a reference to a file of the installation. */
  readonly passwordStored: 'none' | 'sealed' | 'reference';
  /** Remove the stored password (`"password": null`). */
  readonly clearPassword: boolean;
  readonly defaults: readonly OutboundProxyScope[];
  /** The host patterns as the field holds them, one per line. */
  readonly bypass: string;
}

export function emptyDraft(): ProxyDraft {
  return { name: '', url: '', username: '', password: '', passwordStored: 'none', clearPassword: false, defaults: [], bypass: '' };
}

/**
 * What a draft keeps of the form over the sign-in a save asked for (R-UI-042, Q-API-1400): the public entries, and that a password was
 * typed, never the password (R-UI-043); a user and a password typed into the address, which the server refuses, are cut from it.
 */
export interface KeptProxyDraft extends Pick<ProxyDraft, 'name' | 'url' | 'username' | 'clearPassword' | 'defaults' | 'bypass'> {
  readonly passwordTyped: boolean;
}

export function keptOf(d: ProxyDraft): KeptProxyDraft {
  return {
    name: d.name,
    url: addressText(d.url),
    username: d.username,
    clearPassword: d.clearPassword,
    defaults: d.defaults,
    bypass: d.bypass,
    passwordTyped: d.password !== '',
  };
}

/** The form's draft from the proxy as it is stored now and the entries kept; the password is typed again. */
export function restoredFrom(base: ProxyDraft, kept: KeptProxyDraft): ProxyDraft {
  const { name, url, username, clearPassword, defaults, bypass } = kept;
  return { ...base, name: base.name || name, url, username, clearPassword, defaults, bypass };
}

export function draftOf(p: OutboundProxy): ProxyDraft {
  return {
    name: p.name,
    url: p.proxyUrl,
    username: p.username,
    password: '',
    passwordStored: p.password?.secretRef ? 'reference' : p.password?.set ? 'sealed' : 'none',
    clearPassword: false,
    defaults: SCOPES.filter((s) => p.defaultScopes.includes(s)),
    bypass: p.bypassHosts.join('\n'),
  };
}

/** The host patterns of the field: one per line, trimmed, in lower case, without blank lines, each once. */
export function bypassOf(d: ProxyDraft): string[] {
  return [
    ...new Set(
      d.bypass
        .split('\n')
        .map((l) => l.trim().toLowerCase())
        .filter((l) => l !== ''),
    ),
  ];
}

export function inputOf(d: ProxyDraft): OutboundProxyInput {
  return {
    name: d.name.trim(),
    proxyUrl: d.url.trim(),
    ...(d.username.trim() !== '' ? { username: d.username.trim() } : {}),
    ...(d.password !== '' ? { password: { value: d.password } } : {}),
    bypassHosts: bypassOf(d),
    defaultScopes: [...d.defaults],
  };
}

/** The merge patch from base to d: only what changed; a stored password stays unless one is typed or its removal is asked. */
export function patchOf(base: ProxyDraft, d: ProxyDraft): OutboundProxyPatch {
  const out: OutboundProxyPatch = {};
  if (d.url.trim() !== base.url) out.proxyUrl = d.url.trim();
  if (d.username.trim() !== base.username) out.username = d.username.trim();
  if (d.password !== '') out.password = { value: d.password };
  else if (d.clearPassword && base.passwordStored !== 'none') out.password = null;
  const bypass = bypassOf(d);
  if (bypass.join('\n') !== bypassOf(base).join('\n')) out.bypassHosts = bypass;
  if (d.defaults.join() !== base.defaults.join()) out.defaultScopes = [...d.defaults];
  return out;
}

export function sameDraft(a: ProxyDraft, b: ProxyDraft): boolean {
  return Object.keys(patchOf(a, b)).length === 0 && a.name === b.name;
}

/** The scheme, host and port of a proxy address, or null when it is no URL yet. */
function originOf(url: string): string | null {
  try {
    return new URL(url.trim()).origin;
  } catch {
    return null;
  }
}

/**
 * Whether the save would keep a sealed password for another scheme, host or port (Q-REPO-572): the server refuses it and asks for the
 * password again, so that a password given for one proxy never goes to another.
 */
export function passwordAskedAgain(base: ProxyDraft, d: ProxyDraft): boolean {
  return base.passwordStored === 'sealed' && d.password === '' && !d.clearPassword && originOf(d.url) !== originOf(base.url);
}

export type ProblemKind = 'name' | 'url' | 'url-port' | 'username' | 'bypass-many';

export interface DraftProblem {
  readonly field: 'name' | 'url' | 'username' | 'bypass';
  readonly kind: ProblemKind;
}

/** What the form refuses before it asks the server: the server's own rules, said where the field is. */
export function draftProblems(d: ProxyDraft, creating: boolean): DraftProblem[] {
  const out: DraftProblem[] = [];
  if (creating && !PROXY_NAME.test(d.name.trim())) out.push({ field: 'name', kind: 'name' });
  const url = d.url.trim();
  let parsed: URL | null;
  try {
    parsed = new URL(url);
  } catch {
    parsed = null;
  }
  if (!parsed || (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') || parsed.hostname === '') {
    out.push({ field: 'url', kind: 'url' });
  } else if (!/:\d+\/?$/.test(url)) {
    // URL drops a scheme's default port, so the text says whether one was given.
    out.push({ field: 'url', kind: 'url-port' });
  }
  if (/[:\r\n]/.test(d.username)) out.push({ field: 'username', kind: 'username' });
  if (bypassOf(d).length > BYPASS_MAX) out.push({ field: 'bypass', kind: 'bypass-many' });
  return out;
}
