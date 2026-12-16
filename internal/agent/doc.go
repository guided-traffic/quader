// Package agent is the server half of Quader's assistant (docs/spec/agent.md): the instance setting of the model endpoint
// (R-AGENT-001), the turn's loop on openai-go with one dispatch point for every tool call (R-AGENT-002, R-AGENT-003), the per-user
// budget of turns and tokens with one running turn per user (R-AGENT-009, Q-AGENT-33) and the MCP client of the manual's search
// (R-AGENT-020).
//
// The server keeps nothing of a conversation (R-AGENT-007): the history is the browser's and comes with every turn; a turn writes the
// counters of agent_usage and its claim in agent_turn and nothing else, and no log line, audit event or metric label holds a message,
// a tool's arguments or its result.
package agent
