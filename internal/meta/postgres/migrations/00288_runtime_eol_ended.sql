-- quader:phase expand
--
-- A release line the end-of-life data marks ended without the day it ended (vulnerability-scanning.md R-VULN-056, Q-VULN-379): the file
-- of 2026-12-16 lists Node.js 1, 2 and 3 (io.js) with isEol true and eolFrom null. Such a line is ended, so a version only it runs is at
-- its runtime's end of life; eol_from stays NULL, since the data names no day. false for every other line, whose eol_from decides.
ALTER TABLE runtime_eol_line
    ADD COLUMN ended boolean NOT NULL DEFAULT false;
