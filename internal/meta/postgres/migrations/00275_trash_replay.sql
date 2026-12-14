-- quader:phase expand
--
-- The deletion a backup's replay stands for (storage.md R-STOR-022, Q-STOR-792): replay_of is the id of the journaled deletion (its trash
-- operation, or the journal entry of a removal that took the files for good) on a trash operation the replay of artifact.deleted wrote, or
-- on the operation of the restored database that the entry found already holding its files. The replay of artifact.restored lifts only
-- what an operation of the same replay_of holds, so a restore's entry brings back what its deletion's entry withheld and nothing a
-- person put into the trash. NULL on every other operation.
ALTER TABLE trash_operations ADD COLUMN replay_of uuid;
CREATE INDEX trash_operations_replay_of ON trash_operations (repo_id, replay_of) WHERE replay_of IS NOT NULL;
