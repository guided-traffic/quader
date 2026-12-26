-- quader:phase expand
--
-- A .gem a remote RubyGems repository stores without reading it is a version of the name its path gives (formats/rubygems.md R-GEMS-017,
-- Q-GEMS-2010). Its row holds what is known without reading, the path's facts, the size and the SHA-256, and an empty specification. The
-- column says so beside spec, because the documents of an index are rendered without reading a specification.
ALTER TABLE rubygems_files ADD COLUMN unread boolean NOT NULL DEFAULT false CHECK (NOT unread OR spec = '{}'::jsonb);
