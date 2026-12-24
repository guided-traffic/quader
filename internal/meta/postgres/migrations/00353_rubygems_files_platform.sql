-- quader:phase expand
--
-- A file of a gem has one platform outside its specification: the one it is served at, which its file name, the compact index and the
-- specs files name (formats/rubygems.md R-GEMS-006). The spelling the gem was built for stays in the kept specification (spec), which
-- its .rz is rendered from.
ALTER TABLE rubygems_files DROP COLUMN original_platform;
