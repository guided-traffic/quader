-- The suggestions of the search field (R-API-060 to R-API-064): internal/packages/view (packages), internal/auth/principal (users
-- and groups) and internal/api/v1 (projects). Each statement reads a bounded number of rows; the repositories are matched over the
-- request's grant index and need no statement (Q-API-273).

-- name: SearchCustomPlans :exec
-- The package statements of a request run after this one, in its transaction: each is planned for the text it gets. A prepared
-- statement may otherwise take a generic plan after its fifth run, and a generic plan cannot know whether the text makes the
-- word index or the name order the cheaper read; it chose a walk over every package for a rare word (R-API-064). The transaction's
-- similarity of a similar name is set by view.Service.read (textfold.SimilarityThreshold).
SET LOCAL plan_cache_mode = force_custom_plan;

-- name: SearchPackagesByPrefix :many
-- Statement A of R-API-064: the packages whose folded name starts with the folded text (name_fold, Q-HA-511), in the repositories the
-- caller reads whole or in part, in the order of packages_name_fold. low is the text and high the least string above every string that
-- starts with it: in byte order a name starts with the text exactly when it lies in [low, high), and the bounds are values, not a
-- pattern, so the B-tree serves a generic plan too and no character of the text is an operator. A package needs a live version its
-- format serves (withheld are the versions the formats do not serve, as on GET /api/v1/packages), checked per candidate: OFFSET 0 keeps
-- the EXISTS a check per row, which the planner otherwise flattened into a join that read every version of the installation and every
-- package by its id before the first candidate (about 100 ms with 50,000 packages, whatever the text).
SELECT p.id, p.repo_id, (p.name COLLATE "C")::text AS name, p.display_name, r.format
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id
 WHERE p.repo_id = ANY(sqlc.arg(repos)::bigint[])
   AND p.name_fold >= sqlc.arg(low)::text
   AND p.name_fold < sqlc.arg(high)::text
   AND EXISTS (SELECT 1 FROM package_version_listing pv
                WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[])) OFFSET 0)
 ORDER BY p.name_fold, r.format, p.repo_id
 LIMIT sqlc.arg(max_rows)::int;

-- name: SearchPackagesByWords :many
-- Statement B of R-API-064: the packages each of whose query words begins a word of the name or of the display name (packages.name_words,
-- the vector of search_words: the folded words of both, Q-HA-511; an Ansible role's display name is <owner>.<name>), in the same
-- repositories, without the packages of statement A (skip). query is a text of the folded words of the text (textfold.PrefixQuery:
-- 'w1':* & 'w2':*), so no operator of the tsquery syntax reaches it from a request, read by prefix_tsquery (00287, Q-NPM-124). It runs
-- after SearchCustomPlans: planned for its text (the plan reads the question once), it reads packages_name_words for a rare word and
-- may walk packages_name_fold for a word so common that the first max_rows names in order hold enough matches. Its check of a served
-- version is statement A's, per candidate.
SELECT p.id, p.repo_id, (p.name COLLATE "C")::text AS name, p.display_name, r.format
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id
 WHERE p.repo_id = ANY(sqlc.arg(repos)::bigint[])
   AND p.name_words @@ prefix_tsquery(sqlc.arg(query)::text)
   AND NOT (p.id = ANY(sqlc.arg(skip)::bigint[]))
   AND EXISTS (SELECT 1 FROM package_version_listing pv
                WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[])) OFFSET 0)
 ORDER BY p.name_fold, r.format, p.repo_id
 LIMIT sqlc.arg(max_rows)::int;

-- name: SearchPackagesByTrigram :many
-- Statement C of R-API-064, only when A and B leave room: the packages whose folded name or display name holds the text (contains,
-- textfold.Contains; a text of 3 characters or more) or holds a similar word as a whole word (similar_re, textfold.WholeWords of the
-- words SearchSimilarWords found; a text of 4 or more), through packages_name_trgm (00214), without the packages of A and B (skip). The
-- parts come before the similar names, the most similar first (score), then by name. Its check of a served version is A's.
SELECT p.id, p.repo_id, (p.name COLLATE "C")::text AS name, p.display_name, r.format,
       GREATEST(strict_word_similarity(sqlc.arg(name_text)::text, COALESCE(p.name_fold, '')),
                strict_word_similarity(sqlc.arg(name_text)::text, COALESCE(p.display_fold, '')))::real AS score
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id
 WHERE p.repo_id = ANY(sqlc.arg(repos)::bigint[])
   AND ((sqlc.arg(contains)::text <> '' AND (p.name_fold LIKE sqlc.arg(contains)::text OR p.display_fold LIKE sqlc.arg(contains)::text))
        OR (sqlc.arg(similar_re)::text <> '' AND (p.name_fold ~ sqlc.arg(similar_re)::text OR p.display_fold ~ sqlc.arg(similar_re)::text)))
   AND NOT (p.id = ANY(sqlc.arg(skip)::bigint[]))
   AND EXISTS (SELECT 1 FROM package_version_listing pv
                WHERE pv.package_id = p.id AND pv.trashed_at IS NULL AND NOT (pv.id = ANY(sqlc.arg(withheld)::bigint[])) OFFSET 0)
 ORDER BY (CASE WHEN sqlc.arg(contains)::text <> '' AND (p.name_fold LIKE sqlc.arg(contains)::text OR p.display_fold LIKE sqlc.arg(contains)::text)
                THEN 0 ELSE 1 END),
          score DESC, p.name_fold, r.format, p.repo_id
 LIMIT sqlc.arg(max_rows)::int;

-- name: SearchSimilarWords :many
-- The words of the names of files and packages (search_words, 00214) like the text: pg_trgm's similarity of at least the transaction's
-- pg_trgm.similarity_threshold (textfold.SimilarityThreshold) through search_words_trgm, the most similar first, at most max_rows
-- (textfold.SimilarWords). The similar rung of every search reads the names that hold these words (Q-API-500). A word that holds the
-- text is left out: its names are on the rung of a part already.
SELECT s.word, similarity(sqlc.arg(name_text)::text, s.word)::real AS score
  FROM search_words s
 WHERE s.word % sqlc.arg(name_text)::text AND strpos(s.word, sqlc.arg(name_text)::text) = 0
 ORDER BY score DESC, s.word
 LIMIT sqlc.arg(max_rows)::int;

-- name: SearchProjects :many
-- Every project with what the suggestions show and decide: the key, the display name and the level (R-AUTHZ-035 rule 8). The
-- caller filters to the projects it may see.
SELECT p.key, p.display_name, p.visibility
  FROM project p
 ORDER BY p.key COLLATE "C";

-- name: SearchUsers :many
-- The users of which every term is part of the username or of the display name, best first by the ranks of R-API-062: 0 the username
-- equals the text, 1 it starts with it, 2 the display name or one of its words starts with it, 3 any other; then by the name a match shows (app_user.list_key, Q-UI-2610). A
-- username holds no capital letter (R-AUTH-007), so it is compared with the folded terms and text; the display name is matched by the
-- patterns of textfold (terms side by side with their patterns, text_pattern the text's), so a letter outside ASCII matches in either
-- case (Q-HA-511). At most max_rows; the caller asks for one more than it shows. The avatar's digest is what a field that names a
-- person shows beside the name (R-UI-150).
--
-- Here and in the three statements after it, a name that does not hold the text but is like it comes last, the most similar first
-- (Q-API-7500): m.score is 2 for a name every term is part of, else pg_trgm's strict_word_similarity of the text and the name when it
-- reaches least (textfold.LeastSimilarity: 2 for a text without the similar rung), OFFSET 0 computes it once a row.
SELECT p.id::text AS id, p.name AS username, u.display_name, (p.status = 'disabled')::boolean AS disabled,
       coalesce(encode(a.blob_sha256, 'hex'), '')::text AS avatar_sha256, u.origin
  FROM principal p
  JOIN app_user u ON u.principal_id = p.id
  LEFT JOIN avatars a ON a.user_id = p.id AND a.part = 'icon'
 CROSS JOIN LATERAL (
       SELECT CASE WHEN NOT EXISTS (SELECT 1 FROM generate_series(1, cardinality(sqlc.arg(terms)::text[])) AS i
                                     WHERE strpos(p.name, (sqlc.arg(terms)::text[])[i]) = 0
                                       AND coalesce(u.display_name, '') !~ (sqlc.arg(patterns)::text[])[i]) THEN 2
                   WHEN sqlc.arg(least)::real <= 1 THEN GREATEST(strict_word_similarity(sqlc.arg(text)::text, p.name),
                                                                 strict_word_similarity(sqlc.arg(text)::text, coalesce(u.display_name, '')))
                   ELSE 0 END AS score OFFSET 0) m
 WHERE p.kind = 'user' AND m.score >= sqlc.arg(least)::real
 ORDER BY CASE WHEN p.name = sqlc.arg(text)::text THEN 0
               WHEN starts_with(p.name, sqlc.arg(text)::text) THEN 1
               WHEN coalesce(u.display_name, '') ~ ('(^|[\u0020\u0009\u000a\u000d])' || sqlc.arg(text_pattern)::text) THEN 2
               ELSE 3 END,
          m.score DESC, u.list_key
 LIMIT sqlc.arg(max_rows)::int;

-- name: SearchGroups :many
-- The groups of which every term is part of the name, best first: 0 the name equals the text, 1 it starts with it, 3 any other; then
-- by name. A group's name holds no capital letter (R-AUTH-018), so the folded terms and text are compared as they are. At most
-- max_rows.
SELECT p.name, g.description
  FROM principal p
  JOIN user_group g ON g.principal_id = p.id
 CROSS JOIN LATERAL (
       SELECT CASE WHEN NOT EXISTS (SELECT 1 FROM unnest(sqlc.arg(terms)::text[]) t WHERE strpos(p.name, t) = 0) THEN 2
                   WHEN sqlc.arg(least)::real <= 1 THEN strict_word_similarity(sqlc.arg(text)::text, p.name)
                   ELSE 0 END AS score OFFSET 0) m
 WHERE p.kind = 'group' AND m.score >= sqlc.arg(least)::real
 ORDER BY CASE WHEN p.name = sqlc.arg(text)::text THEN 0
               WHEN starts_with(p.name, sqlc.arg(text)::text) THEN 1
               ELSE 3 END,
          m.score DESC, p.name COLLATE "C"
 LIMIT sqlc.arg(max_rows)::int;

-- name: SearchServiceAccounts :many
-- The service accounts of which every term is part of the name, active only, best first: 0 the name equals the text, 1 it starts with
-- it, 3 any other; then by name. A name holds no capital letter (R-AUTH-020), so the folded terms and text are compared as they are. A
-- project's account (<project key>/<name>, Q-AUTHZ-209) matches by its stored name; project_key is empty for an instance-wide account.
-- At most max_rows.
SELECT p.name, s.description, coalesce(pr.key, '')::text AS project_key
  FROM principal p
  JOIN service_account s ON s.principal_id = p.id
  LEFT JOIN project pr ON pr.id = s.project_id
 CROSS JOIN LATERAL (
       SELECT CASE WHEN NOT EXISTS (SELECT 1 FROM unnest(sqlc.arg(terms)::text[]) t WHERE strpos(p.name, t) = 0) THEN 2
                   WHEN sqlc.arg(least)::real <= 1 THEN strict_word_similarity(sqlc.arg(text)::text, p.name)
                   ELSE 0 END AS score OFFSET 0) m
 WHERE p.kind = 'service_account' AND p.status = 'active' AND m.score >= sqlc.arg(least)::real
 ORDER BY CASE WHEN p.name = sqlc.arg(text)::text THEN 0
               WHEN starts_with(p.name, sqlc.arg(text)::text) THEN 1
               ELSE 3 END,
          m.score DESC, p.name COLLATE "C"
 LIMIT sqlc.arg(max_rows)::int;

-- name: SearchTokens :many
-- The tokens of the audit log's search (api-and-ui.md R-UI-037, R-API-060): personal and service-account tokens (pat, sat) of which every
-- term is part of the description, of the hint, of the owner's name or of the technical token's name (the description and the hint are
-- matched by the patterns of textfold, as a display name is, the names, which hold no capital letter, by the folded terms), or whose hint
-- begins the text as typed (value, not folded: a token's value has capitals), so that a token pasted whole finds its token. A CI token (cit) is left out: a job's token lives minutes, and its events are found by the CI identity,
-- the actor. Active tokens first, then the newest; revoked and expired ones are found too, their events stay in the log. A token whose
-- description or one of whose names is like the text (never its hint) comes last. At most
-- max_rows. The statement reads the table of tokens through no index of the text: its cost grows with the tokens of pat and sat kept.
SELECT t.id::text AS id, t.type, t.description, t.hint, p.kind AS owner_kind, p.name AS owner_name,
       coalesce(tt.name, '')::text AS technical_token,
       CASE WHEN t.revoked_at IS NOT NULL THEN 'revoked'
            WHEN t.expires_at IS NOT NULL AND t.expires_at <= now() THEN 'expired'
            ELSE 'active' END::text AS state
  FROM api_token t
  JOIN principal p ON p.id = t.principal_id
  LEFT JOIN technical_token tt ON tt.id = t.technical_token_id
 CROSS JOIN LATERAL (
       SELECT CASE WHEN starts_with(sqlc.arg(value)::text, t.hint)
                     OR NOT EXISTS (SELECT 1 FROM generate_series(1, cardinality(sqlc.arg(terms)::text[])) AS i
                                     WHERE t.hint !~ (sqlc.arg(patterns)::text[])[i]
                                       AND strpos(p.name, (sqlc.arg(terms)::text[])[i]) = 0
                                       AND strpos(coalesce(tt.name, ''), (sqlc.arg(terms)::text[])[i]) = 0
                                       AND t.description !~ (sqlc.arg(patterns)::text[])[i]) THEN 2
                   WHEN sqlc.arg(least)::real <= 1 THEN GREATEST(strict_word_similarity(sqlc.arg(text)::text, p.name),
                                                                 strict_word_similarity(sqlc.arg(text)::text, coalesce(tt.name, '')),
                                                                 strict_word_similarity(sqlc.arg(text)::text, t.description))
                   ELSE 0 END AS score OFFSET 0) m
 WHERE t.type IN ('pat', 'sat') AND m.score >= sqlc.arg(least)::real
 ORDER BY m.score DESC, (t.revoked_at IS NULL AND (t.expires_at IS NULL OR t.expires_at > now())) DESC, t.created_at DESC, t.id
 LIMIT sqlc.arg(max_rows)::int;
