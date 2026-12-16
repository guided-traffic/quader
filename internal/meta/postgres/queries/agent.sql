-- The assistant (agent.md R-AGENT-001, R-AGENT-002, R-AGENT-009, 00292 to 00294): the one row of the model endpoint and who may use it, read by
-- every turn and by the management API and written by PATCH /api/v1/settings/agent under If-Match; the users and groups it lists; the
-- counters of a caller's day, taken before a turn calls the model, charged after each call, read per period and kept for the setting's
-- retention. The package internal/agent is the one door.

-- name: AgentSettings :one
SELECT st.endpoint_url, st.model, st.service_name, COALESCE(st.api_key, '')::text AS api_key, st.api_key_ref, st.docs_search_url,
       st.turns_per_day, st.tokens_per_day, st.usage_retention_days, st.signed_in, st.anonymous, st.anonymous_turns_per_hour, st.anonymous_tokens_per_day,
       st.anonymous_turns_at_once, st.revision, st.updated_at
  FROM agent_settings st
 WHERE st.singleton;

-- name: AgentSettingsForUpdate :one
SELECT endpoint_url, model, service_name, COALESCE(api_key, '')::text AS api_key, api_key_ref, docs_search_url, turns_per_day, tokens_per_day,
       usage_retention_days, signed_in, anonymous, anonymous_turns_per_hour, anonymous_tokens_per_day, anonymous_turns_at_once, revision
  FROM agent_settings
 WHERE singleton
   FOR UPDATE;

-- name: UpdateAgentSettings :execrows
-- Replaces the settings when the revision matches, and raises it.
UPDATE agent_settings
   SET endpoint_url = sqlc.arg(endpoint_url)::text, model = sqlc.arg(model)::text, service_name = sqlc.arg(service_name)::text,
       api_key = NULLIF(sqlc.arg(api_key)::text, ''),
       api_key_ref = sqlc.arg(api_key_ref)::text, docs_search_url = sqlc.arg(docs_search_url)::text,
       turns_per_day = sqlc.arg(turns_per_day)::integer, tokens_per_day = sqlc.arg(tokens_per_day)::bigint,
       usage_retention_days = sqlc.arg(usage_retention_days)::integer, signed_in = sqlc.arg(signed_in)::boolean,
       anonymous = sqlc.arg(anonymous)::boolean, anonymous_turns_per_hour = sqlc.arg(anonymous_turns_per_hour)::integer,
       anonymous_tokens_per_day = sqlc.arg(anonymous_tokens_per_day)::bigint,
       anonymous_turns_at_once = sqlc.arg(anonymous_turns_at_once)::integer, revision = revision + 1,
       updated_at = now(), updated_by = (SELECT pr.id FROM principal pr WHERE pr.id::text = sqlc.arg(actor)::text)
 WHERE singleton AND revision = sqlc.arg(revision)::bigint;

-- name: AgentSettingsSealed :one
-- The walk of secrets-reencrypt over agent_settings.api_key: the one row, locked.
SELECT COALESCE(api_key, '')::text AS api_key FROM agent_settings WHERE singleton FOR UPDATE;

-- name: AgentSettingsUpdateSealed :exec
UPDATE agent_settings SET api_key = sqlc.arg(sealed)::text WHERE singleton;

-- name: AgentAccessEntries :many
-- The users and groups of both lists (R-AGENT-001), with what the API shows of each, in the lists' order of kind and name.
SELECT a.list, a.principal_id::text AS principal_id, p.kind, p.name, COALESCE(u.display_name, '')::text AS display_name
  FROM agent_access a
  JOIN principal p ON p.id = a.principal_id
  LEFT JOIN app_user u ON u.principal_id = p.id
 ORDER BY a.list, p.kind DESC, p.name;

-- name: AgentAccessResolve :many
-- The rows of the users and groups a write names by their references; a reference without a row comes back as none.
SELECT p.id::text AS id, p.kind, p.name
  FROM principal p
 WHERE (p.kind = 'user' AND p.name = ANY(sqlc.arg(users)::text[]))
    OR (p.kind = 'group' AND p.name = ANY(sqlc.arg(groups)::text[]));

-- name: AgentAccessClear :exec
DELETE FROM agent_access WHERE list = sqlc.arg(list)::text;

-- name: AgentAccessAdd :exec
INSERT INTO agent_access (list, principal_id)
SELECT sqlc.arg(list)::text, unnest(sqlc.arg(ids)::text[]::uuid[])
ON CONFLICT DO NOTHING;

-- name: AgentAccessListed :many
-- The lists that name the caller or one of its groups (R-AGENT-001): what the admission decides by.
SELECT DISTINCT list FROM agent_access WHERE principal_id = ANY(sqlc.arg(ids)::text[]::uuid[]);

-- name: AgentAdmitTurn :many
-- Counts a turn when the day's turns and tokens are below their budgets; no row is a refusal (R-AGENT-009). The row of a day starts
-- with this turn. The row's lock holds until the admission's transaction ends, so the claim after it is decided one admission of the
-- caller at a time.
INSERT INTO agent_usage AS u (principal_id, day, turns, last_used_at)
VALUES (sqlc.arg(principal_id)::text::uuid, sqlc.arg(day)::text::date, 1, now())
ON CONFLICT (principal_id, day) DO UPDATE
   SET turns = u.turns + 1, last_used_at = now()
 WHERE u.turns < sqlc.arg(turns_per_day)::integer AND u.prompt_tokens + u.completion_tokens < sqlc.arg(tokens_per_day)::bigint
RETURNING u.turns;

-- name: AgentClaimTurn :many
-- Claims one of the caller's `slots` running turns (R-AGENT-009, Q-AGENT-33, R-AGENT-002): the first slot that is free or whose time ran
-- out, while fewer than `slots` turns of the caller run. No row back is a refusal. A user has one slot.
INSERT INTO agent_turn AS t (principal_id, slot, turn_id, until)
SELECT sqlc.arg(principal_id)::text::uuid, s.slot, sqlc.arg(turn_id)::text::uuid, now() + make_interval(secs => sqlc.arg(seconds)::integer)
  FROM generate_series(0, sqlc.arg(slots)::integer - 1) AS s(slot)
 WHERE NOT EXISTS (SELECT 1 FROM agent_turn r
                    WHERE r.principal_id = sqlc.arg(principal_id)::text::uuid AND r.slot = s.slot AND r.until >= now())
   AND (SELECT count(*) FROM agent_turn r
         WHERE r.principal_id = sqlc.arg(principal_id)::text::uuid AND r.until >= now()) < sqlc.arg(slots)::integer
 ORDER BY s.slot
 LIMIT 1
ON CONFLICT (principal_id, slot) DO UPDATE
   SET turn_id = EXCLUDED.turn_id, until = EXCLUDED.until
 WHERE t.until < now()
RETURNING t.slot;

-- name: AgentReleaseTurn :exec
-- Ends a turn's claim; a claim another turn took over after it lapsed is not this turn's to end.
DELETE FROM agent_turn WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND turn_id = sqlc.arg(turn_id)::text::uuid;

-- name: AgentChargeCall :one
-- Charges one call of the model: its prompt and completion tokens and the tool calls it asked for. Returns the day's tokens after the
-- charge.
UPDATE agent_usage
   SET prompt_tokens = prompt_tokens + sqlc.arg(prompt_tokens)::bigint,
       completion_tokens = completion_tokens + sqlc.arg(completion_tokens)::bigint,
       tool_calls = tool_calls + sqlc.arg(tool_calls)::integer
 WHERE principal_id = sqlc.arg(principal_id)::text::uuid AND day = sqlc.arg(day)::text::date
RETURNING (prompt_tokens + completion_tokens)::bigint AS tokens;

-- name: AgentUsageSums :many
-- Each caller's sums of the days from `from` to `to`, both included (R-AGENT-009): one row per user who took a turn in them, and one
-- for the anonymous callers together.
SELECT u.principal_id::text AS principal_id, p.kind, p.name, COALESCE(us.display_name, '')::text AS display_name,
       sum(u.turns)::bigint AS turns, sum(u.prompt_tokens)::bigint AS prompt_tokens,
       sum(u.completion_tokens)::bigint AS completion_tokens, sum(u.tool_calls)::bigint AS tool_calls,
       max(u.last_used_at)::timestamptz AS last_used_at
  FROM agent_usage u
  JOIN principal p ON p.id = u.principal_id
  LEFT JOIN app_user us ON us.principal_id = p.id
 WHERE u.day BETWEEN sqlc.arg(from_day)::text::date AND sqlc.arg(to_day)::text::date
 GROUP BY u.principal_id, p.kind, p.name, us.display_name;

-- name: AgentUsageSweep :execrows
-- Deletes the days before `before` (R-AGENT-009): the retention of the setting. The admission never deletes a day.
DELETE FROM agent_usage WHERE day < sqlc.arg(before)::text::date;
