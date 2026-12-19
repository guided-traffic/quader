-- A local Hugging Face repository holds datasets beside models (formats/huggingface.md R-HF-045, Q-HF-148): the rows of migration 00268
-- name the package, a model's ID or a dataset's datasets/{org}/{name}, which they already repeated from the version's package. The
-- column model becomes package, of 1 to 202 bytes: datasets/ and R-HF-002's 193. Pre-alpha, no data migration (Q-ARCH-340): the rows
-- keep their values under the new name.
ALTER TABLE huggingface_commits RENAME COLUMN model TO package;
ALTER TABLE huggingface_commits DROP CONSTRAINT huggingface_commits_model_check;
ALTER TABLE huggingface_commits ADD CONSTRAINT huggingface_commits_package_check CHECK (octet_length(package) BETWEEN 1 AND 202);
ALTER TABLE huggingface_commits RENAME CONSTRAINT huggingface_commits_repo_id_model_commit_id_key TO huggingface_commits_repo_id_package_commit_id_key;
ALTER TABLE huggingface_refs RENAME COLUMN model TO package;
ALTER TABLE huggingface_refs DROP CONSTRAINT huggingface_refs_model_check;
ALTER TABLE huggingface_refs ADD CONSTRAINT huggingface_refs_package_check CHECK (octet_length(package) BETWEEN 1 AND 202);
