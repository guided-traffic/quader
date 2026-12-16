-- quader:phase expand
--
-- The name the assistant's panel gives the language model service its questions go to (agent.md R-AGENT-001, R-AGENT-013,
-- Q-AGENT-60): empty means the endpoint's host, which then follows a change of the endpoint.
ALTER TABLE agent_settings
    ADD COLUMN service_name text NOT NULL DEFAULT '' CHECK (char_length(service_name) <= 64);
