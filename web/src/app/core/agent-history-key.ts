/**
 * The local storage key of a user's conversation with the assistant (R-AGENT-008): one per principal ID, on the installation's origin,
 * which local storage is kept per. `SessionStore` removes it at sign-out, in the tab that signs out and in every other tab of the
 * browser; the panel reads and writes it (`AgentChat`).
 */
export function agentHistoryKey(principalId: string): string {
  return `quader.agent.${principalId}`;
}
