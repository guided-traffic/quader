-- quader:phase expand
--
-- A remote's documentation set left in part is taken up again by the task describe, and its listed count stays right while it is
-- (formats/terraform.md R-TF-024, Q-TF-116, Q-TF-117).
--
-- not_served are the pages ("<kind>/<slug>") the upstream's index lists and its host does not serve (404, an error page): listed counts
-- none of them, and a later run of the job neither asks for them again nor counts them back into listed. A set holds at most 5,000
-- pages (Q-TF-79), so at most as many keys.
--
-- resumes counts the runs of the task describe that queued the job for the set since a run last added a page: the task takes a set up
-- at most five times without progress, and a run that adds a page or finds one not served sets it back to 0.
ALTER TABLE tf_doc_sets
    ADD COLUMN not_served text[] NOT NULL DEFAULT '{}' CHECK (cardinality(not_served) <= 5000),
    ADD COLUMN resumes    integer NOT NULL DEFAULT 0 CHECK (resumes >= 0);
