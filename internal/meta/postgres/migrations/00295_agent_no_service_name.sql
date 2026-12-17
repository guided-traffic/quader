-- The assistant's panel names no service (agent.md Q-AGENT-60, reversed by the owner on 2026-12-17): the name it gave the language
-- model service goes. Pre-alpha, no data path (Q-ARCH-340).

ALTER TABLE agent_settings DROP COLUMN service_name;
