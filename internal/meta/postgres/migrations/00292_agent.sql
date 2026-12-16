-- quader:phase expand
--
-- The assistant (agent.md R-AGENT-001, R-AGENT-002, R-AGENT-009): the model endpoint an instance administrator enters,
-- one row with who may use the chat and the budgets, the users and groups listed for it, and each caller's turns, tokens and tool calls
-- of a UTC day. Without an endpoint and a model the assistant is off. The key is sealed with the key ring (R-ARCH-021), NULL without
-- one as every sealed column, or a reference to a file of config_as_code.secrets_dir; neither is ever answered. The server keeps no
-- message of a conversation (R-AGENT-007): these counters are all it stores of a turn. The package internal/agent is the one door to
-- every table here.
CREATE TABLE agent_settings (
    singleton                boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    endpoint_url             text        NOT NULL DEFAULT '' CHECK (char_length(endpoint_url) <= 2048),
    model                    text        NOT NULL DEFAULT '' CHECK (char_length(model) <= 256),
    api_key                  text        NULL,
    api_key_ref              text        NOT NULL DEFAULT '',
    docs_search_url          text        NOT NULL DEFAULT '' CHECK (char_length(docs_search_url) <= 2048),
    turns_per_day            integer     NOT NULL DEFAULT 200 CHECK (turns_per_day BETWEEN 1 AND 100000),
    tokens_per_day           bigint      NOT NULL DEFAULT 2000000 CHECK (tokens_per_day BETWEEN 1000 AND 1000000000),
    -- How long a day of agent_usage is kept (R-AGENT-009); the task agent-usage-cleanup deletes older days.
    usage_retention_days     integer     NOT NULL DEFAULT 90 CHECK (usage_retention_days BETWEEN 1 AND 730),
    -- Every signed-in user may use the chat; agent_access narrows it (R-AGENT-001).
    signed_in                boolean     NOT NULL DEFAULT true,
    -- Callers without a credential may use it, within their own limits (R-AGENT-002).
    anonymous                boolean     NOT NULL DEFAULT false,
    anonymous_turns_per_hour integer     NOT NULL DEFAULT 20 CHECK (anonymous_turns_per_hour BETWEEN 1 AND 3600),
    anonymous_tokens_per_day bigint      NOT NULL DEFAULT 200000 CHECK (anonymous_tokens_per_day BETWEEN 1000 AND 1000000000),
    anonymous_turns_at_once  integer     NOT NULL DEFAULT 4 CHECK (anonymous_turns_at_once BETWEEN 1 AND 100),
    revision                 bigint      NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_at               timestamptz NOT NULL DEFAULT now(),
    updated_by               uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    CHECK (api_key IS NULL OR api_key_ref = '')
);
INSERT INTO agent_settings (singleton) VALUES (true);

-- The users and groups the setting lists (R-AGENT-001): `allow` lets them in while signed_in is off, `deny` keeps them out either way.
-- A principal may stand on both lists, and is then denied. A deleted user or group leaves the lists with its row.
CREATE TABLE agent_access (
    list         text NOT NULL CHECK (list IN ('allow', 'deny')),
    principal_id uuid NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
    PRIMARY KEY (list, principal_id)
);
CREATE INDEX agent_access_principal ON agent_access (principal_id);

-- One row per caller and UTC day (R-AGENT-009): the prompt and completion tokens apart, the turns, the tool calls and the
-- last turn's start. Anonymous callers share the row of the built-in principal anonymous. Kept for usage_retention_days.
CREATE TABLE agent_usage (
    principal_id      uuid        NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
    day               date        NOT NULL,
    turns             integer     NOT NULL DEFAULT 0 CHECK (turns >= 0),
    prompt_tokens     bigint      NOT NULL DEFAULT 0 CHECK (prompt_tokens >= 0),
    completion_tokens bigint      NOT NULL DEFAULT 0 CHECK (completion_tokens >= 0),
    tool_calls        integer     NOT NULL DEFAULT 0 CHECK (tool_calls >= 0),
    last_used_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (principal_id, day)
);
CREATE INDEX agent_usage_day ON agent_usage (day);

-- The turns that run (R-AGENT-009, Q-AGENT-33): a user's one slot, or one of the slots of anonymous_turns_at_once that anonymous callers
-- share (R-AGENT-002). The admission claims a slot and the turn deletes its row before its last event; a row whose replica died with
-- the turn lapses at `until`, the turn's bound and a grace past the claim. The time is the database's, so the replicas' clocks decide
-- nothing.
CREATE TABLE agent_turn (
    principal_id uuid        NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
    slot         smallint    NOT NULL CHECK (slot >= 0),
    turn_id      uuid        NOT NULL,
    until        timestamptz NOT NULL,
    PRIMARY KEY (principal_id, slot)
);
