const PREFIX = 'quader.agent.';

/**
 * The local storage key of a user's conversation with the assistant (R-AGENT-008): one per principal ID, on the installation's origin,
 * which local storage is kept per. `SessionStore` removes it when the session ends: at sign-out, in the tab that signs out and in every
 * other tab of the browser, and when the session ended without a sign-out; the panel reads and writes it (`AgentChat`).
 */
export function agentHistoryKey(principalId: string): string {
  return `${PREFIX}${principalId}`;
}

/** Whether a key of local storage holds a conversation with the assistant, of any principal. */
export function isAgentHistoryKey(key: string): boolean {
  return key.startsWith(PREFIX);
}
