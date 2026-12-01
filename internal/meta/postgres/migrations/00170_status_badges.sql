-- quader:phase expand
--
-- The kept status badges of public packages (api-and-ui.md R-API-087, vulnerability-scanning.md R-VULN-055): per repository, package
-- or file, and version ('' for the newest), the three pictures as an anonymous visitor's state renders them, kept so that a request
-- renders nothing and reads at most this one row. A row exists only for an address someone asked for and that named a public package;
-- the job status-badges keeps it current after every change that can move its state and deletes it once it names nothing public.
-- Derived and transient: a restore starts without rows, and the next request of each address writes its row again.

CREATE TABLE status_badge (
    repository_id bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    subject       text        NOT NULL CHECK (subject <> '' AND length(subject) <= 1024),
    version       text        NOT NULL CHECK (length(version) <= 256),
    -- the states of the three checks, which the job compares with what it reads now
    fingerprint   text        NOT NULL,
    -- {"<check>": {"svg": "<the picture>", "json": "<the endpoint document>"}} for vulnerabilities, malware and signature
    pictures      jsonb       NOT NULL CHECK (jsonb_typeof(pictures) = 'object'),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repository_id, subject, version)
);

INSERT INTO cluster_epoch (area) VALUES ('status_badge');
