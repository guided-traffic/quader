import { SessionStore } from '../../core/session-store';
import { ExplainParams, explainRoute } from './explanation-words';

/** The address of the explainer an entry point links to (R-UI-003): what `[routerLink]` and `[queryParams]` take. */
export type ExplainLink = ReturnType<typeof explainRoute>;

/**
 * Whether the reader may use **Explain access** of the admin area: the page names a principal, which needs `policies:read` and
 * `identities:read` (Q-AUTHZ-401); a reader without both is offered no entry into it.
 */
export function mayExplain(session: SessionStore): boolean {
  return session.has('policies:read') && session.has('identities:read');
}

/**
 * The entry into the explainer for the reader's own account on a coordinate (the no-access state, Q-UI-1813): the reader's user
 * reference as the principal, for a reader who may explain; null otherwise, and for a session that names no user.
 */
export function ownExplainLink(session: SessionStore, question: Omit<ExplainParams, 'principal' | 'token'>): ExplainLink | null {
  if (!mayExplain(session)) return null;
  const me = session.principals().find((p) => p.startsWith('user:'));
  return me ? explainRoute({ principal: me, ...question }) : null;
}
