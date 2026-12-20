-- quader:phase expand
--
-- remote_examinations.files (00115) holds the paths of two whole downloads: a run stores up to 10,000 files (formats.MaxProbeFiles,
-- repositories-and-proxy.md Q-REPO-363, formats/ollama.md Q-OLL-71), and RemoteExaminationPut keeps at most 20,000 paths of a
-- version. Beyond the 2,000 of before, a discard would have left the files of a large model in the cache (Q-CUR-140). The check is
-- validated in the step's transaction: one row per examined version.
ALTER TABLE remote_examinations
    DROP CONSTRAINT remote_examinations_files_check,
    ADD CONSTRAINT remote_examinations_files_check CHECK (cardinality(files) <= 20000);
