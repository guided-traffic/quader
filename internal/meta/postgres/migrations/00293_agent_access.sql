-- Who may use the assistant and what each caller used (agent.md R-AGENT-001, R-AGENT-002, R-AGENT-009): the switches for signed-in
-- users and for callers without a credential with the visitors' budgets, the users and groups listed for it, the usage's retention,
-- prompt and completion tokens counted apart with the last turn's start, and the visitors' shared slots of running turns.
-- Pre-alpha, no data path (Q-ARCH-340): a day's counted tokens and the claims of running turns go with their columns.

ALTER TABLE agent_settings
    -- How long a day of agent_usage is kept (R-AGENT-009); the task agent-usage-cleanup deletes older days.
    ADD COLUMN usage_retention_days     integer NOT NULL DEFAULT 90 CHECK (usage_retention_days BETWEEN 1 AND 730),
    -- Every signed-in user may use the chat; agent_access narrows it (R-AGENT-001).
    ADD COLUMN signed_in                boolean NOT NULL DEFAULT true,
    -- Callers without a credential may use it, within their own limits (R-AGENT-002).
    ADD COLUMN anonymous                boolean NOT NULL DEFAULT false,
    ADD COLUMN anonymous_turns_per_hour integer NOT NULL DEFAULT 20 CHECK (anonymous_turns_per_hour BETWEEN 1 AND 3600),
    ADD COLUMN anonymous_tokens_per_day bigint  NOT NULL DEFAULT 200000 CHECK (anonymous_tokens_per_day BETWEEN 1000 AND 1000000000),
    ADD COLUMN anonymous_turns_at_once  integer NOT NULL DEFAULT 4 CHECK (anonymous_turns_at_once BETWEEN 1 AND 100);

-- The users and groups the setting lists (R-AGENT-001): `allow` lets them in while signed_in is off, `deny` keeps them out either way.
-- A principal may stand on both lists, and is then denied. A deleted user or group leaves the lists with its row.
CREATE TABLE agent_access (
    list         text NOT NULL CHECK (list IN ('allow', 'deny')),
    principal_id uuid NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
    PRIMARY KEY (list, principal_id)
);
CREATE INDEX agent_access_principal ON agent_access (principal_id);

-- One row per caller and UTC day (R-AGENT-009): the prompt and completion tokens apart, the turns, the tool calls and the last turn's
-- start. Anonymous callers share the row of the built-in principal anonymous. Kept for usage_retention_days.
ALTER TABLE agent_usage
    DROP COLUMN tokens,
    ADD COLUMN prompt_tokens     bigint      NOT NULL DEFAULT 0 CHECK (prompt_tokens >= 0),
    ADD COLUMN completion_tokens bigint      NOT NULL DEFAULT 0 CHECK (completion_tokens >= 0),
    ADD COLUMN last_used_at      timestamptz NOT NULL DEFAULT now();
CREATE INDEX agent_usage_day ON agent_usage (day);

-- The turns that run (R-AGENT-009, Q-AGENT-33): a user's one slot, or one of the slots of anonymous_turns_at_once that anonymous callers
-- share (R-AGENT-002). A claim lapses within the turn's bound anyway, so the claims of turns running during the upgrade go.
DELETE FROM agent_turn;
ALTER TABLE agent_turn
    DROP CONSTRAINT agent_turn_pkey,
    ADD COLUMN slot smallint NOT NULL CHECK (slot >= 0),
    ADD PRIMARY KEY (principal_id, slot);
