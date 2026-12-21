-- A finished download that failed keeps its failure in the download queue's form (remote-curation.md R-CUR-036, Q-CUR-331): the class,
-- whose it is, the step, the code, the file, the address asked without its query, the status, Quader's bound, the retry decision, the
-- exchanges and the server's sentence; never the upstream's answer, its headers or the earlier attempts. The top bar's downloads panel says
-- the sentence the tab Downloads says, and the API withholds the address as the queue does (Q-CUR-325). It replaces failure_class,
-- failure_code and failure_path; the table is transient and pre-alpha, so its rows go (Q-ARCH-340).
DELETE FROM upstream_download_finished;

ALTER TABLE upstream_download_finished
    DROP COLUMN failure_class,
    DROP COLUMN failure_code,
    DROP COLUMN failure_path,
    ADD COLUMN failure jsonb NULL CHECK (jsonb_typeof(failure) = 'object' AND octet_length(failure::text) <= 16384);
