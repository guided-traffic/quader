-- quader:phase expand
--
-- The abandoned packages of the Composer format (formats/composer.md R-COMPOSER-012, Q-COMPOSER-16): Composer's abandoned is the
-- platform's deprecation of a whole package (R-API-085), set and cleared in a local repository by the management operation. A row is a
-- package marked abandoned; replacement is the package to use instead, NULL for abandoned without one (Composer's abandoned: true).
-- Composer's metadata carries no message, so no row holds one. Every version's entry of the package's two documents carries it while the
-- row stands. Data (R-BAK-004): a backup exports it.
CREATE TABLE composer_abandoned (
    repo_id      bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name         text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 3 AND 214),
    replacement  text        COLLATE "C" CHECK (length(replacement) BETWEEN 3 AND 214),
    abandoned_by text        CHECK (length(abandoned_by) <= 256),
    abandoned_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, name)
);
