-- quader:phase expand
--
-- The links to one stored file (storage.md R-STOR-112, R-STOR-113): a link's secret is a token of the type lnk, which a request on
-- /files/-/<link>/<name> presents in its path. The database knows the secret by its SHA-256, as every token (R-AUTH-023), and keeps it
-- sealed by the key ring as well (R-ARCH-021), so that whoever may create links on the file can be shown it again (Q-STOR-535).
--
-- A link opens the item it was created for: item_id, which an overwrite in place keeps (R-STOR-005) and which no later upload to the
-- path takes again, since identities are never reused. There is no foreign key on it: the delete of a file revokes its links in the
-- removing transaction (revoked_reason file_deleted, journaled), and a removal that does not tell the items' hooks (a generated file,
-- the rows of a deleted repository) leaves a link whose item is gone, which opens nothing as well. The path is the item's path when
-- the link was created, which the publisher's lists show after the file is gone.

CREATE TABLE file_link (
    id             uuid        PRIMARY KEY,
    repository_id  bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    item_id        bigint      NOT NULL,
    path           text        COLLATE "C" NOT NULL CHECK (path <> '' AND length(path) <= 4096),
    secret_sha256  bytea       NOT NULL UNIQUE CHECK (octet_length(secret_sha256) = 32),
    -- the prefix and the first four characters of the random part (R-AUTH-022), which tell links apart in a list
    hint           text        NOT NULL CHECK (hint ~ '^qdr_lnk_[0-9A-Za-z]{4}$'),
    -- v1:<key id>:<base64>, registered with internal/secrets: the secret the publisher is shown again; dropped when the link is
    -- revoked, so the key ring and the database together hold only the live links
    sealed_secret  text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    created_by     uuid,
    revoked_at     timestamptz,
    revoked_by     uuid,
    revoked_reason text        CHECK (revoked_reason IN ('revoked', 'file_deleted')),
    -- the downloads the replicas counted and the last one, written in batches (R-STOR-113)
    downloads      bigint      NOT NULL DEFAULT 0 CHECK (downloads >= 0),
    last_used_at   timestamptz,
    CHECK ((revoked_at IS NULL) = (revoked_reason IS NULL)),
    CHECK ((revoked_at IS NULL) = (sealed_secret IS NOT NULL))
);

CREATE INDEX file_link_item ON file_link (item_id) WHERE revoked_at IS NULL;
CREATE INDEX file_link_repository ON file_link (repository_id, path, created_at);
