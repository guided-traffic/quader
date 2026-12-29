-- quader:phase expand
--
-- The scripts a package file carries, which run on the machine that installs the package or builds with it, for every format alike
-- (api-and-ui.md R-UI-221; formats/debian.md R-DEB-3980). item_script_reads says of a stored file whether its scripts are known: read, or
-- unread because the package file could not be read to the end of them. A file without a row has not been read yet: only a row read tells
-- that a file without a row of item_scripts has no script. sha256 is the content they were read from, null for a file without any: a row
-- of other bytes than the file's counts as none, so that a file replaced in place never shows the scripts of the file before it.
--
-- item_scripts holds them in the order of position, the format's. interpreter is the program the package names beside the script, empty
-- where there is none. body is the text of a script of the kind text, null for one that is named only: too_large (over 128 KiB), binary
-- (it holds a NUL byte) or not_file (no regular file). It may be longer than the script, up to twice, where a byte that is not UTF-8 is
-- read as ISO-8859-1. bidi and controls count the bidirectional and the other control characters that were left out of it.
--
-- A backup exports both: a format that reads its package files as they are stored keeps the scripts nowhere else.
CREATE TABLE item_script_reads (
    item_id bigint PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    sha256  bytea  CHECK (octet_length(sha256) = 32),
    state   text   NOT NULL CHECK (state IN ('read', 'unread'))
);

CREATE TABLE item_scripts (
    item_id     bigint  NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    position    integer NOT NULL CHECK (position BETWEEN 1 AND 64),
    name        text    NOT NULL CHECK (octet_length(name) BETWEEN 1 AND 128),
    interpreter text    NOT NULL DEFAULT '' CHECK (octet_length(interpreter) <= 256),
    kind        text    NOT NULL CHECK (kind IN ('text', 'too_large', 'binary', 'not_file')),
    size        bigint  NOT NULL CHECK (size >= 0),
    lines       integer NOT NULL DEFAULT 0 CHECK (lines >= 0),
    bidi        integer NOT NULL DEFAULT 0 CHECK (bidi >= 0),
    controls    integer NOT NULL DEFAULT 0 CHECK (controls >= 0),
    body        text    CHECK (octet_length(body) <= 262144),
    PRIMARY KEY (item_id, position),
    CHECK ((kind = 'text') = (body IS NOT NULL))
);

-- What the Debian reader kept so far. A row its first version wrote (reader 1) says nothing of the scripts, so its file stays unread here
-- until the job deb-contents reads it again.
INSERT INTO item_script_reads (item_id, sha256, state)
SELECT c.item_id, i.blob_sha256, CASE WHEN c.scripts_read THEN 'read' ELSE 'unread' END
  FROM deb_contents c
  JOIN items i ON i.id = c.item_id
 WHERE c.reader >= 2;

INSERT INTO item_scripts (item_id, position, name, kind, size, lines, bidi, controls, body)
SELECT s.item_id, row_number() OVER (PARTITION BY s.item_id ORDER BY array_position(ARRAY['config', 'preinst', 'postinst', 'prerm', 'postrm'], s.name)),
       s.name, s.kind, s.size, s.lines, s.bidi, s.controls, s.body
  FROM deb_scripts s
  JOIN deb_contents c ON c.item_id = s.item_id AND c.reader >= 2;

DROP TABLE deb_scripts;
ALTER TABLE deb_contents DROP COLUMN scripts_read;
