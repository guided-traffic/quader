-- quader:phase expand
--
-- The rows of a local Hugging Face repository (formats/huggingface.md R-HF-020): a row per commit, a row per file of a commit's listing,
-- and a row per branch and tag. A commit is a version of its model (the package): its row hangs on the version row and goes with it,
-- a trashed version hides it from every route and a restore brings it back with the version (R-HF-036). A file of a commit is an item
-- of the commit's version at models/{id}/{commit}/{path}, which holds the bytes; the file row holds what the listing names and the item
-- does not: whether the file is an LFS file, and a regular file's git blob SHA-1. The rows carry no blob reference (storage.md R-STOR-003
-- rule 1): the items hold the blobs against garbage collection. No table references repositories itself, so a repository's rows go with
-- its versions and the purge of a retired repository of the built-in project upstream, a remote, has nothing of them to treat.
--
-- commit_id is the commit's ID, 40 lower-case hexadecimal characters drawn at random (Q-HF-76); parent_id the commit it was made on,
-- NULL for a model's first commit; repo_id and model repeat the version's repository and package name, so that a revision resolves
-- without the package rows.
CREATE TABLE huggingface_commits (
    version_id  bigint PRIMARY KEY REFERENCES package_versions (id) ON DELETE CASCADE,
    repo_id     bigint NOT NULL,
    model       text   COLLATE "C" NOT NULL CHECK (octet_length(model) BETWEEN 1 AND 96),
    commit_id   text   COLLATE "C" NOT NULL CHECK (commit_id ~ '^[0-9a-f]{40}$'),
    parent_id   text   COLLATE "C" CHECK (parent_id ~ '^[0-9a-f]{40}$'),
    summary     text   NOT NULL CHECK (octet_length(summary) <= 1024),
    description text   NOT NULL DEFAULT '' CHECK (octet_length(description) <= 65536),
    UNIQUE (repo_id, model, commit_id)
);

-- A file of a commit's listing: its path, size and SHA-256; git_sha1 is the git blob SHA-1 of a regular file and NULL for an LFS file,
-- whose tree oid is the git blob SHA-1 of its pointer, derived from the SHA-256 and the size (R-HF-020, R-HF-023).
CREATE TABLE huggingface_commit_files (
    version_id bigint NOT NULL REFERENCES huggingface_commits (version_id) ON DELETE CASCADE,
    path       text   COLLATE "C" NOT NULL CHECK (octet_length(path) BETWEEN 1 AND 1024),
    size       bigint NOT NULL CHECK (size >= 0),
    sha256     bytea  NOT NULL CHECK (octet_length(sha256) = 32),
    git_sha1   bytea  CHECK (octet_length(git_sha1) = 20),
    PRIMARY KEY (version_id, path)
);

-- A branch or a tag of a model and the commit it names (R-HF-026, Q-HF-77): one name is one branch or one tag. A name goes with the
-- commit it names only where its version row goes (a repository's deletion): a removal of a named commit is refused before (R-HF-036).
CREATE TABLE huggingface_refs (
    repo_id    bigint      NOT NULL,
    model      text        COLLATE "C" NOT NULL CHECK (octet_length(model) BETWEEN 1 AND 96),
    name       text        COLLATE "C" NOT NULL CHECK (octet_length(name) BETWEEN 1 AND 255),
    kind       text        NOT NULL CHECK (kind IN ('branch', 'tag')),
    version_id bigint      NOT NULL REFERENCES huggingface_commits (version_id) ON DELETE CASCADE,
    message    text        NOT NULL DEFAULT '' CHECK (octet_length(message) <= 65536),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, model, name)
);

-- The names of a commit: the question of every removal of a commit and of a cleanup rule's protection.
CREATE INDEX huggingface_refs_version ON huggingface_refs (version_id);
