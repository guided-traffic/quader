CREATE INDEX packages_name_lower ON packages ((lower(name) COLLATE "C"));
