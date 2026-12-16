import type { AgentEndpointTestRequest, AgentSettings, AgentSettingsPatch } from '../../api/agent-settings-api';

/*
 * The assistant's setting (agent.md R-AGENT-001) as a draft: the endpoint, the model, the key (write-only: what was typed here, and
 * whether one is stored), and, behind Advanced, the docs address and the daily limits of each user. The limits are values in their
 * fields, 200 turns and 2,000,000 tokens until an administrator changes them. The server checks again and its refusal is shown whole.
 */

export const TURNS_MIN = 1;
export const TURNS_MAX = 100_000;
export const TOKENS_MIN = 1_000;
export const TOKENS_MAX = 1_000_000_000;

export interface AgentDraft {
  readonly endpoint: string;
  readonly model: string;
  /** What was typed; sent as `{"value": ...}` and never read back. */
  readonly key: string;
  /** The setting holds a sealed key or a reference to a file of the installation. */
  readonly keyStored: 'none' | 'sealed' | 'reference';
  /** Remove the stored key (`"apiKey": null`). */
  readonly clearKey: boolean;
  readonly docs: string;
  /** The limits as the fields hold them, text until they are saved. */
  readonly turns: string;
  readonly tokens: string;
}

export function draftOf(s: AgentSettings): AgentDraft {
  const key = s.apiKey;
  return {
    endpoint: s.endpointUrl,
    model: s.model,
    key: '',
    keyStored: key?.secretRef ? 'reference' : key?.set ? 'sealed' : 'none',
    clearKey: false,
    docs: s.docsSearchUrl,
    turns: String(s.limits.turnsPerDay),
    tokens: String(s.limits.tokensPerDay),
  };
}

/** The merge patch from base to d: only what changed; a stored key stays unless one is typed or its removal is asked. */
export function patchOf(base: AgentDraft, d: AgentDraft, docsDeclared: boolean): AgentSettingsPatch {
  const out: { -readonly [K in keyof AgentSettingsPatch]: AgentSettingsPatch[K] } = {};
  if (d.endpoint.trim() !== base.endpoint) out.endpointUrl = d.endpoint.trim();
  if (d.model.trim() !== base.model) out.model = d.model.trim();
  if (d.key !== '') out.apiKey = { value: d.key };
  else if (d.clearKey && base.keyStored !== 'none') out.apiKey = null;
  if (!docsDeclared && d.docs.trim() !== base.docs) out.docsSearchUrl = d.docs.trim();
  const limits: { turnsPerDay?: number; tokensPerDay?: number } = {};
  if (d.turns.trim() !== base.turns) limits.turnsPerDay = Number(d.turns.trim());
  if (d.tokens.trim() !== base.tokens) limits.tokensPerDay = Number(d.tokens.trim());
  if (Object.keys(limits).length > 0) out.limits = limits;
  return out;
}

export function sameDraft(a: AgentDraft, b: AgentDraft): boolean {
  return Object.keys(patchOf(a, b, false)).length === 0;
}

/** The endpoint test of what the form holds: the typed key, or the stored one (`{"set": true}`) while nothing else was asked. */
export function testOf(base: AgentDraft, d: AgentDraft): AgentEndpointTestRequest {
  const req: { -readonly [K in keyof AgentEndpointTestRequest]: AgentEndpointTestRequest[K] } = { endpointUrl: d.endpoint.trim() };
  if (d.model.trim() !== '') req.model = d.model.trim();
  if (d.key !== '') req.apiKey = { value: d.key };
  else if (base.keyStored !== 'none' && !d.clearKey) req.apiKey = { set: true };
  return req;
}

/** The host of an address, lower case, or null when it is no URL yet. */
export function hostOf(url: string): string | null {
  try {
    return new URL(url.trim()).hostname.toLowerCase();
  } catch {
    return null;
  }
}

/** A loopback host: the name localhost, 127.0.0.0/8 or ::1, as the server's rule reads it. */
function loopback(host: string): boolean {
  const h = host.toLowerCase();
  return h === 'localhost' || h === '[::1]' || /^127\.\d{1,3}\.\d{1,3}\.\d{1,3}$/.test(h);
}

/**
 * Whether an address is allowed for the endpoint and the docs search (Q-AGENT-28, Q-AGENT-29): https, or http to a loopback host; no
 * user information, query or fragment.
 */
export function endpointAllowed(url: string): boolean {
  let parsed: URL;
  try {
    parsed = new URL(url.trim());
  } catch {
    return false;
  }
  if (parsed.hostname === '' || parsed.username !== '' || parsed.password !== '' || parsed.search !== '' || parsed.hash !== '') return false;
  if (parsed.protocol === 'https:') return true;
  return parsed.protocol === 'http:' && loopback(parsed.hostname);
}

/**
 * Whether the save would keep a sealed key for another host (Q-AGENT-28): the server refuses it and asks for the key again, so that a
 * key given for one endpoint never goes to another.
 */
export function keyAskedAgain(base: AgentDraft, d: AgentDraft): boolean {
  return base.keyStored === 'sealed' && d.key === '' && !d.clearKey && d.endpoint.trim() !== '' && hostOf(d.endpoint) !== hostOf(base.endpoint);
}

export type Field = 'endpoint' | 'model' | 'key' | 'docs' | 'turns' | 'tokens';

export interface DraftProblem {
  readonly field: Field;
  readonly kind: 'endpoint' | 'docs' | 'turns' | 'tokens';
}

function whole(text: string, min: number, max: number): boolean {
  const t = text.trim();
  return /^\d+$/.test(t) && Number(t) >= min && Number(t) <= max;
}

/** What the form refuses before it asks the server: the server's own rules, said where the field is. */
export function draftProblems(d: AgentDraft, docsDeclared: boolean): DraftProblem[] {
  const out: DraftProblem[] = [];
  if (d.endpoint.trim() !== '' && !endpointAllowed(d.endpoint)) out.push({ field: 'endpoint', kind: 'endpoint' });
  if (!docsDeclared && d.docs.trim() !== '' && !endpointAllowed(d.docs)) out.push({ field: 'docs', kind: 'docs' });
  if (!whole(d.turns, TURNS_MIN, TURNS_MAX)) out.push({ field: 'turns', kind: 'turns' });
  if (!whole(d.tokens, TOKENS_MIN, TOKENS_MAX)) out.push({ field: 'tokens', kind: 'tokens' });
  return out;
}
