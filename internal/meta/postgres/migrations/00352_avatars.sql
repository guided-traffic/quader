-- quader:phase expand
--
-- The picture of a user, a project or a repository (R-API-055, Q-API-616, Q-API-617). It replaces user_avatars (00047): one table for the
-- three kinds of owner, and two blobs a picture. The source is the whole picture the server made of the upload, the icon the square of the
-- cut, scaled; each is a row of its own, because a row names one blob in blob_sha256 (R-STOR-003). Exactly one of the three owner columns is
-- set, and an owner has at most one row a part. The numbers of the cut stand on the icon's row, the size in pixels on the source's.
--
-- The blob reference follows 00047: a foreign key and an index, a guard for a new reference and two triggers that queue the old blob for
-- collection, also when the deletion of the owner cascades to the row (R-STOR-024).
--
-- avatarUrl is a member of the user's record, so a change of the icon bumps principal.revision, its ETag (R-API-012); the source and the
-- numbers of the cut are not in the record. A project's version and a repository's config_version do not follow the picture (Q-API-623).
--
-- Export class data (R-BAK-004, tables_avatar.go). The bounds of size are avatar.MaxUpload and avatar.MaxSource, those of the numbers
-- avatar.MaxZoom, MinSide and MaxPixels.

-- Pre-alpha, no data path (Q-ARCH-340): the stored avatars go. The delete comes first, so that the triggers queue their blobs.
DELETE FROM user_avatars;
DROP TABLE user_avatars;

CREATE TABLE avatars (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id       uuid             NULL REFERENCES app_user (principal_id) ON DELETE CASCADE,
    project_id    uuid             NULL REFERENCES project (id) ON DELETE CASCADE,
    repository_id bigint           NULL REFERENCES repositories (id) ON DELETE CASCADE,
    part          text             NOT NULL CHECK (part IN ('icon', 'source')),
    blob_sha256   bytea            NOT NULL REFERENCES blobs (sha256),
    size          bigint           NOT NULL CHECK (size > 0 AND size <= CASE part WHEN 'icon' THEN 1048576 ELSE 5242880 END),
    zoom          double precision NULL CHECK (zoom BETWEEN 1 AND 8),
    x             double precision NULL CHECK (x BETWEEN 0 AND 1),
    y             double precision NULL CHECK (y BETWEEN 0 AND 1),
    width         integer          NULL CHECK (width >= 32),
    height        integer          NULL CHECK (height >= 32),
    updated_at    timestamptz      NOT NULL DEFAULT now(),
    CONSTRAINT avatars_one_owner CHECK (num_nonnulls(user_id, project_id, repository_id) = 1),
    CONSTRAINT avatars_part_numbers CHECK (CASE part
        WHEN 'icon' THEN num_nonnulls(zoom, x, y) = 3 AND num_nonnulls(width, height) = 0
        ELSE num_nonnulls(zoom, x, y) = 0 AND num_nonnulls(width, height) = 2 AND width::bigint * height <= 1048576 END)
);
CREATE UNIQUE INDEX avatars_user ON avatars (user_id, part) WHERE user_id IS NOT NULL;
CREATE UNIQUE INDEX avatars_project ON avatars (project_id, part) WHERE project_id IS NOT NULL;
CREATE UNIQUE INDEX avatars_repository ON avatars (repository_id, part) WHERE repository_id IS NOT NULL;
CREATE INDEX avatars_blob ON avatars (blob_sha256);

CREATE TRIGGER avatars_blob_guard BEFORE INSERT OR UPDATE OF blob_sha256 ON avatars
    FOR EACH ROW EXECUTE FUNCTION blob_ref_guard();
CREATE TRIGGER avatars_blob_release_del AFTER DELETE ON avatars
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION blob_ref_release();
CREATE TRIGGER avatars_blob_release_upd AFTER UPDATE ON avatars
    REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION blob_ref_release_update();

CREATE TRIGGER avatars_user_revision_set AFTER INSERT ON avatars
    FOR EACH ROW WHEN (NEW.user_id IS NOT NULL AND NEW.part = 'icon')
    EXECUTE FUNCTION principal_revision_bump('user_id');
CREATE TRIGGER avatars_user_revision_removed AFTER DELETE ON avatars
    FOR EACH ROW WHEN (OLD.user_id IS NOT NULL AND OLD.part = 'icon')
    EXECUTE FUNCTION principal_revision_bump('user_id');
CREATE TRIGGER avatars_user_revision_replaced AFTER UPDATE ON avatars
    FOR EACH ROW WHEN (NEW.user_id IS NOT NULL AND NEW.part = 'icon' AND OLD.blob_sha256 IS DISTINCT FROM NEW.blob_sha256)
    EXECUTE FUNCTION principal_revision_bump('user_id');

-- The built-in project upstream and its repositories have no picture of their own (R-AUTHZ-041, R-REPO-069), whatever a writer checked
-- first (AI010, 00086). No repository moves into the project, so a row that passed stays right.
CREATE FUNCTION avatars_not_upstream() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.project_id = '00000000-0000-0000-0000-000000000100'
       OR EXISTS (SELECT 1 FROM repositories WHERE id = NEW.repository_id AND project_id = '00000000-0000-0000-0000-000000000100') THEN
        RAISE EXCEPTION 'the built-in project upstream and its repositories have no picture of their own' USING ERRCODE = 'AI010';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER avatars_upstream BEFORE INSERT OR UPDATE OF project_id, repository_id ON avatars
    FOR EACH ROW WHEN (NEW.user_id IS NULL) EXECUTE FUNCTION avatars_not_upstream();
