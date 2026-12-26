-- quader:phase expand
--
-- The maintainer scripts of a Debian package file (formats/debian.md R-DEB-3980): the members of its control archive that run as root on
-- the machine that installs the package. The job deb-contents reads them with the data archive and writes them with the file's row of
-- deb_contents, with which they go. scripts_read is false while the reader that reads them has not run and when the control archive could
-- not be read to its end: a file without a row here has no script only when scripts_read is true. Derived data like deb_contents: a
-- backup does not export it and a restore reads the files again.
--
-- body is the text of a script of the kind text, null for one that is named only: too_large (over 128 KiB), binary (it holds a NUL byte)
-- or not_file (no regular file). It may be longer than the script, up to twice, where a byte that is not UTF-8 is read as ISO-8859-1.
-- bidi and controls count the bidirectional and the other control characters that were left out of it.
ALTER TABLE deb_contents ADD COLUMN scripts_read boolean NOT NULL DEFAULT false;

CREATE TABLE deb_scripts (
    item_id  bigint  NOT NULL REFERENCES deb_contents (item_id) ON DELETE CASCADE,
    name     text    NOT NULL CHECK (name IN ('config', 'preinst', 'postinst', 'prerm', 'postrm')),
    kind     text    NOT NULL CHECK (kind IN ('text', 'too_large', 'binary', 'not_file')),
    size     bigint  NOT NULL CHECK (size >= 0),
    lines    integer NOT NULL DEFAULT 0 CHECK (lines >= 0),
    bidi     integer NOT NULL DEFAULT 0 CHECK (bidi >= 0),
    controls integer NOT NULL DEFAULT 0 CHECK (controls >= 0),
    body     text    CHECK (octet_length(body) <= 262144),
    PRIMARY KEY (item_id, name),
    CHECK ((kind = 'text') = (body IS NOT NULL))
);
