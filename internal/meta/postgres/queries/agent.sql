-- The assistant (agent.md R-AGENT-001, R-AGENT-009, 00291): the one row of the model endpoint, read by every turn and by the management
-- API and written by PATCH /api/v1/settings/agent under If-Match; the counters of a user's day, taken before a turn calls the model and
-- charged after each call. The package internal/agent is the one door.

-- name: AgentSettings :one
SELECT st.endpoint_url, st.model, COALESCE(st.api_key, '')::text AS api_key, st.api_key_ref, st.docs_search_url, st.turns_per_day, st.tokens_per_day, st.revision,
       st.updated_at
  FROM agent_settings st
 WHERE st.singleton;

-- name: AgentSettingsForUpdate :one
SELECT endpoint_url, model, COALESCE(api_key, '')::text AS api_key, api_key_ref, docs_search_url, turns_per_day, tokens_per_day, revision
  FROM agent_settings
 WHERE singleton
   FOR UPDATE;

-- name: UpdateAgentSettings :execrows
-- Replaces the settings when the revision matches, and raises it.
UPDATE agent_settings
   SET endpoint_url = sqlc.arg(endpoint_url)::text, model = sqlc.arg(model)::text, api_key = NULLIF(sqlc.arg(api_key)::text, ''),
       api_key_ref = sqlc.arg(api_key_ref)::text, docs_search_url = sqlc.arg(docs_search_url)::text,
       turns_per_day = sqlc.arg(turns_per_day)::integer, tokens_per_day = sqlc.arg(tokens_per_day)::bigint, revision = revision + 1,
       updated_at = now(), updated_by = (SELECT pr.id FROM principal pr WHERE pr.id::text = sqlc.arg(actor)::text)
 WHERE singleton AND revision = sqlc.arg(revision)::bigint;

-- name: AgentSettingsSealed :one
-- The walk of secrets-reencrypt over agent_settings.api_key: the one row, locked.
SELECT COALESCE(api_key, '')::text AS api_key FROM agent_settings WHERE singleton FOR UPDATE;

-- name: AgentSettingsUpdateSealed :exec
UPDATE agent_settings SET api_key = sqlc.arg(sealed)::text WHERE singleton;

-- name: AgentForgetEarlierDays :exec
-- A user keeps the row of the day only (R-AGENT-009): what the day before counted decides nothing any more.
DELETE FROM agent_usage WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND day < sqlc.arg(day)::text::date;

-- name: AgentAdmitTurn :many
-- Counts a turn when the day's turns and tokens are below their budgets; no row is a refusal (R-AGENT-009). The row of a day starts
-- with this turn.
INSERT INTO agent_usage AS u (principal_id, day, turns)
VALUES (sqlc.arg(principal_id)::text::uuid, sqlc.arg(day)::text::date, 1)
ON CONFLICT (principal_id, day) DO UPDATE
   SET turns = u.turns + 1
 WHERE u.turns < sqlc.arg(turns_per_day)::integer AND u.tokens < sqlc.arg(tokens_per_day)::bigint
RETURNING u.turns, u.tokens;

-- name: AgentClaimTurn :many
-- Claims the user's one running turn (R-AGENT-009, Q-AGENT-33): a row whose time ran out is taken over; while another turn's row
-- runs, no row comes back and the turn is refused.
INSERT INTO agent_turn AS t (principal_id, turn_id, until)
VALUES (sqlc.arg(principal_id)::text::uuid, sqlc.arg(turn_id)::text::uuid, now() + make_interval(secs => sqlc.arg(seconds)::integer))
ON CONFLICT (principal_id) DO UPDATE
   SET turn_id = EXCLUDED.turn_id, until = EXCLUDED.until
 WHERE t.until < now()
RETURNING t.turn_id;

-- name: AgentReleaseTurn :exec
-- Ends a turn's claim; a claim another turn took over after it lapsed is not this turn's to end.
DELETE FROM agent_turn WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND turn_id = sqlc.arg(turn_id)::text::uuid;

-- name: AgentChargeCall :one
-- Charges one call of the model: its tokens and the tool calls it asked for. Returns the day's tokens after the charge.
UPDATE agent_usage
   SET tokens = tokens + sqlc.arg(tokens)::bigint, tool_calls = tool_calls + sqlc.arg(tool_calls)::integer
 WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND day = sqlc.arg(day)::text::date
RETURNING tokens;
