-- quader:phase expand
--
-- Storage quotas (storage.md R-STOR-029, R-STOR-049, the owner's #68 of 2026-12-06). A repository's quota is the member
-- storage.quota of its document (repositories.config); a project's is a row here, set by an instance administrator (limits:write).
-- Both bound the gross figure the column Size shows: the folded repository_usage rows plus the deltas the fold has not taken yet.
-- An upload that would cross a quota is refused with 507 quota_exceeded before its body is read; nothing is deleted at a limit.
--
-- project_storage_quota: data, one row per project with a quota; no row is no quota. version is the ETag (R-API-012), registered
-- as a revision column. The row goes with its project.
CREATE TABLE project_storage_quota (
    project_id  uuid        PRIMARY KEY REFERENCES project (id) ON DELETE CASCADE,
    quota_bytes bigint      NOT NULL CHECK (quota_bytes >= 1048576),
    version     bigint      NOT NULL DEFAULT 1 CHECK (version >= 1),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    updated_by  uuid        NULL REFERENCES principal (id) ON DELETE SET NULL
);

-- storage_limit_state: transient, one row per scope that is at or above its limit, so that the task quota-watch writes one audit
-- event per transition whichever worker runs it: a reached event with the row that it inserted, a cleared one with the row that it
-- deleted. scope_id is the repository's id or the project's uuid as text; a row whose scope is gone is removed by the next run
-- without an event. A restore brings none back: the next run writes the transitions of the restored state.
CREATE TABLE storage_limit_state (
    scope       text        NOT NULL CHECK (scope IN ('repository', 'project')),
    scope_id    text        NOT NULL,
    reached_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (scope, scope_id)
);
