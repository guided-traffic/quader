-- quader:phase expand
--
-- Cleanup rules (storage.md R-STOR-037 to R-STOR-042, the owner's #82 of 2026-12-05): rules over the versions of packages (the files of a
-- format without versions) of one repository, or instance-wide over the repositories their selectors name, permanent or one-time,
-- deleting directly or marking a scheduled deletion that a person's button or a time executes. A rule, its marks and its exceptions are
-- a person's decisions (export class data); runs and their items are the history (data, R-STOR-047).

-- The rules. repo_id NULL is an instance-wide rule (system administrator); a repository's rule goes with its repository. The key is unique
-- per scope; 'disable-all' is reserved, because POST /api/v1/cleanup-rules/disable-all sits where an instance rule's key would.
CREATE TABLE cleanup_rules (
    id                 uuid        PRIMARY KEY,                                  -- UUIDv7 from the application
    repo_id            bigint      NULL REFERENCES repositories (id) ON DELETE CASCADE,
    key                text        NOT NULL CHECK (key ~ '^[A-Za-z0-9_-]{3,64}$' AND key <> 'disable-all'),
    description        text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 256),
    enabled            boolean     NOT NULL DEFAULT true,
    lifetime           text        NOT NULL CHECK (lifetime IN ('once', 'permanent')),
    schedule           text        NULL,                                         -- permanent: five fields, UTC (R-STOR-025)
    run_at             timestamptz NULL,                                         -- once: when it runs; NULL ran at its creation
    action             text        NOT NULL CHECK (action IN ('delete', 'schedule')),
    execute_mode       text        NOT NULL CHECK (execute_mode IN ('button', 'at', 'afterDays')),
    execute_at         timestamptz NULL,                                         -- execute_mode 'at' (a one-time rule)
    execute_after_days integer     NULL CHECK (execute_after_days BETWEEN 1 AND 3650), -- execute_mode 'afterDays' (a permanent rule)
    spec               jsonb       NOT NULL,                                     -- conditions, patterns, formats, repository selectors
    next_run_at        timestamptz NULL,                                         -- the dispatch starts the rule's next run at or after it
    revision           bigint      NOT NULL DEFAULT 1 CHECK (revision >= 1),     -- the ETag (R-API-012)
    created_at         timestamptz NOT NULL DEFAULT now(),
    created_by         uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    updated_at         timestamptz NOT NULL DEFAULT now(),
    updated_by         uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    CHECK ((lifetime = 'permanent') = (schedule IS NOT NULL)),
    CHECK (lifetime = 'once' OR run_at IS NULL),
    CHECK ((execute_mode = 'at') = (execute_at IS NOT NULL)),
    CHECK ((execute_mode = 'afterDays') = (execute_after_days IS NOT NULL))
);
CREATE UNIQUE INDEX cleanup_rules_key ON cleanup_rules (COALESCE(repo_id, 0), key);
CREATE INDEX cleanup_rules_repo ON cleanup_rules (repo_id, key) WHERE repo_id IS NOT NULL;
CREATE INDEX cleanup_rules_due ON cleanup_rules (next_run_at) WHERE enabled AND next_run_at IS NOT NULL;

-- The runs: a preview (nothing changed), an apply (the rule's action) or an execution of its marks. A run keeps the rule's configuration as
-- it ran; the rule's row may be gone (rule_id SET NULL), and so may the repository of a repository's rule (scope tells them apart).
CREATE TABLE cleanup_runs (
    id            uuid        PRIMARY KEY,
    rule_id       uuid        NULL REFERENCES cleanup_rules (id) ON DELETE SET NULL,
    scope         text        NOT NULL CHECK (scope IN ('repository', 'instance')),
    repo_id       bigint      NULL REFERENCES repositories (id) ON DELETE SET NULL,
    rule_key      text        NOT NULL,
    rule_snapshot jsonb       NOT NULL,
    kind          text        NOT NULL CHECK (kind IN ('preview', 'apply', 'execute')),
    trigger       text        NOT NULL CHECK (trigger IN ('person', 'schedule')),
    triggered_by  uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    status        text        NOT NULL CHECK (status IN ('queued', 'running', 'stopping', 'completed', 'completed-with-errors',
                                                         'stopped', 'stopped-limit', 'failed')),
    job_id        uuid        NULL,
    queued_at     timestamptz NOT NULL DEFAULT now(),
    started_at    timestamptz NULL,
    finished_at   timestamptz NULL,
    evaluated     bigint      NOT NULL DEFAULT 0,
    selected      bigint      NOT NULL DEFAULT 0,
    marked        bigint      NOT NULL DEFAULT 0,
    unmarked      bigint      NOT NULL DEFAULT 0,
    removed       bigint      NOT NULL DEFAULT 0,
    unmatched     bigint      NOT NULL DEFAULT 0,
    failed        bigint      NOT NULL DEFAULT 0,
    bytes         bigint      NOT NULL DEFAULT 0,                                -- logical size of what was selected or removed
    bytes_freed   bigint      NOT NULL DEFAULT 0,                                -- of it, content no other item holds
    error_code    text        NULL,
    error_detail  text        NULL
);
-- A rule never runs twice at the same time (R-STOR-040).
CREATE UNIQUE INDEX cleanup_runs_active ON cleanup_runs (rule_id) WHERE status IN ('queued', 'running', 'stopping');
CREATE INDEX cleanup_runs_rule ON cleanup_runs (rule_id, queued_at DESC, id) WHERE rule_id IS NOT NULL;
CREATE INDEX cleanup_runs_open ON cleanup_runs (status, queued_at, id) WHERE status IN ('queued', 'running', 'stopping');
CREATE INDEX cleanup_runs_list ON cleanup_runs (queued_at DESC, id);
CREATE INDEX cleanup_runs_finished ON cleanup_runs (finished_at) WHERE finished_at IS NOT NULL;

-- What a run did to each version (or file): kept for cleanup.item_detail_retention, the report is read from them (R-STOR-042). No foreign key
-- to the content: the history outlives it.
CREATE TABLE cleanup_run_items (
    run_id           uuid        NOT NULL REFERENCES cleanup_runs (id) ON DELETE CASCADE,
    seq              bigint      GENERATED ALWAYS AS IDENTITY,
    repo_id          bigint      NOT NULL,
    repository       text        NOT NULL,
    package          text        NOT NULL,
    version          text        NOT NULL,
    path             text        NOT NULL,
    version_id       bigint      NULL,
    item_id          bigint      NULL,
    size             bigint      NOT NULL DEFAULT 0,
    bytes_freed      bigint      NOT NULL DEFAULT 0,
    created_at       timestamptz NULL,
    last_download_at timestamptz NULL,
    status           text        NOT NULL CHECK (status IN ('selected', 'marked', 'unmarked', 'removed', 'unmatched', 'failed')),
    message          text        NULL,
    PRIMARY KEY (run_id, seq)
);

-- A version (or a file of a format without versions) a rule marked for a scheduled deletion; execute_at NULL waits for the button.
CREATE TABLE cleanup_marks (
    id         uuid        PRIMARY KEY,
    rule_id    uuid        NOT NULL REFERENCES cleanup_rules (id) ON DELETE CASCADE,
    repo_id    bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    version_id bigint      NULL REFERENCES package_versions (id) ON DELETE CASCADE,
    item_id    bigint      NULL REFERENCES items (id) ON DELETE CASCADE,
    run_id     uuid        NULL,
    marked_at  timestamptz NOT NULL,
    execute_at timestamptz NULL,
    CHECK ((version_id IS NULL) <> (item_id IS NULL))
);
CREATE UNIQUE INDEX cleanup_marks_rule_version ON cleanup_marks (rule_id, version_id) WHERE version_id IS NOT NULL;
CREATE UNIQUE INDEX cleanup_marks_rule_item ON cleanup_marks (rule_id, item_id) WHERE item_id IS NOT NULL;
CREATE INDEX cleanup_marks_version ON cleanup_marks (version_id) WHERE version_id IS NOT NULL;
CREATE INDEX cleanup_marks_item ON cleanup_marks (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX cleanup_marks_repo ON cleanup_marks (repo_id, marked_at, id);
CREATE INDEX cleanup_marks_due ON cleanup_marks (execute_at) WHERE execute_at IS NOT NULL;

-- A version (or file) a person kept against a rule: the rule never marks or deletes it again, until the exception is removed.
CREATE TABLE cleanup_exceptions (
    id         uuid        PRIMARY KEY,
    rule_id    uuid        NOT NULL REFERENCES cleanup_rules (id) ON DELETE CASCADE,
    repo_id    bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    version_id bigint      NULL REFERENCES package_versions (id) ON DELETE CASCADE,
    item_id    bigint      NULL REFERENCES items (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    CHECK ((version_id IS NULL) <> (item_id IS NULL))
);
CREATE UNIQUE INDEX cleanup_exceptions_rule_version ON cleanup_exceptions (rule_id, version_id) WHERE version_id IS NOT NULL;
CREATE UNIQUE INDEX cleanup_exceptions_rule_item ON cleanup_exceptions (rule_id, item_id) WHERE item_id IS NOT NULL;
CREATE INDEX cleanup_exceptions_version ON cleanup_exceptions (version_id) WHERE version_id IS NOT NULL;
CREATE INDEX cleanup_exceptions_item ON cleanup_exceptions (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX cleanup_exceptions_repo ON cleanup_exceptions (repo_id);
CREATE INDEX cleanup_exceptions_rule ON cleanup_exceptions (rule_id, created_at DESC, id);

-- The one row whose lock serialises the start of runs across replicas, so that at most cleanup.max_concurrent_runs run (R-STOR-040).
CREATE TABLE cleanup_run_gate (id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1));
INSERT INTO cleanup_run_gate (id) VALUES (1);
