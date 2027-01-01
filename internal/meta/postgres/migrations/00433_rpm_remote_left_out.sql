-- quader:phase expand
--
-- left_out holds the names of the packages a root's primary lists and the parse leaves out (formats/rpm.md Q-RPM-9710), each once and at
-- most 1,000 a root. They have no row in rpm_remote_packages; the shadowing check counts them as served (R-RPM-018). A parse replaces
-- them with the rows. left_out_more says that the primary listed more such names than left_out holds: the check then counts every name
-- without a row as served.
ALTER TABLE rpm_remote_roots
    ADD COLUMN left_out text[] NOT NULL DEFAULT '{}',
    ADD COLUMN left_out_more boolean NOT NULL DEFAULT false;
