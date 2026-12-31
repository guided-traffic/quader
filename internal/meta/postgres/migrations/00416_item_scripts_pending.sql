-- quader:phase expand
-- quader:no-transaction
--
-- What the task describe looks for (formats/conda.md R-CONDA-11570): the files with a script that waits for a job, a few at any time. Built
-- without blocking writes (R-HA-018).
CREATE INDEX CONCURRENTLY IF NOT EXISTS item_scripts_pending ON item_scripts (item_id) WHERE kind = 'pending';
