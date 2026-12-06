-- quader:phase expand
-- quader:no-transaction
--
-- The bound on the bytes one principal stages in open upload sessions across every repository and replica (storage.md R-STOR-011,
-- H-590, storage.uploads.max_staged_bytes): a start and every chunk sum the received counts of the principal's live sessions
-- (UploadStagedBytes). The index of 00058 leads with the repository and cannot serve a sum over all of them. A session without a
-- principal counts as the all-zero uuid, as for the cap on open sessions; received rides along so that the sum reads the index only.
-- Built beside the table without blocking the sessions' writes.
CREATE INDEX CONCURRENTLY IF NOT EXISTS upload_sessions_staged_per_principal ON upload_sessions
    ((COALESCE(principal_id, '00000000-0000-0000-0000-000000000000'::uuid))) INCLUDE (received)
    WHERE state IN ('open', 'completing', 'assembled');
