-- quader:phase expand
--
-- The check of 00414 is validated here, under a lock that lets reads and writes through (R-HA-018).
ALTER TABLE item_scripts VALIDATE CONSTRAINT item_scripts_kind_check;
