-- quader:phase expand
--
-- The assistant (agent.md R-AGENT-001, R-AGENT-009): the model endpoint an instance administrator enters, one row, and each user's turns,
-- tokens and tool calls of a UTC day. Without an endpoint and a model the assistant is off. The key is sealed with the key ring
-- (R-ARCH-021), NULL without one as every sealed column, or a reference to a file of config_as_code.secrets_dir; neither is ever answered. The server keeps no message of a
-- conversation (R-AGENT-007): these counters are all it stores of a turn. The package internal/agent is the one door to both tables.
CREATE TABLE agent_settings (
    singleton       boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    endpoint_url    text        NOT NULL DEFAULT '' CHECK (char_length(endpoint_url) <= 2048),
    model           text        NOT NULL DEFAULT '' CHECK (char_length(model) <= 256),
    api_key         text        NULL,
    api_key_ref     text        NOT NULL DEFAULT '',
    docs_search_url text        NOT NULL DEFAULT '' CHECK (char_length(docs_search_url) <= 2048),
    turns_per_day   integer     NOT NULL DEFAULT 200 CHECK (turns_per_day BETWEEN 1 AND 100000),
    tokens_per_day  bigint      NOT NULL DEFAULT 2000000 CHECK (tokens_per_day BETWEEN 1000 AND 1000000000),
    revision        bigint      NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    updated_by      uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    CHECK (api_key IS NULL OR api_key_ref = '')
);
INSERT INTO agent_settings (singleton) VALUES (true);

-- One row per user and UTC day; a turn's admission deletes the user's rows of earlier days, so a user keeps at most one.
CREATE TABLE agent_usage (
    principal_id uuid    NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
    day          date    NOT NULL,
    turns        integer NOT NULL DEFAULT 0 CHECK (turns >= 0),
    tokens       bigint  NOT NULL DEFAULT 0 CHECK (tokens >= 0),
    tool_calls   integer NOT NULL DEFAULT 0 CHECK (tool_calls >= 0),
    PRIMARY KEY (principal_id, day)
);

-- The turn each user runs (R-AGENT-009, Q-AGENT-33): one at a time, whichever replica takes it. The admission claims the row and the
-- turn deletes it before its last event; a row whose replica died with the turn lapses at `until`, the turn's bound and a grace
-- past the claim. The time is the database's, so the replicas' clocks decide nothing.
CREATE TABLE agent_turn (
    principal_id uuid        PRIMARY KEY REFERENCES principal (id) ON DELETE CASCADE,
    turn_id      uuid        NOT NULL,
    until        timestamptz NOT NULL
);
