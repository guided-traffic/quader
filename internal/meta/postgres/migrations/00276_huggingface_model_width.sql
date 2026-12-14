-- quader:phase expand
--
-- A model ID holds 96 characters in each of its two segments, as huggingface_hub's validate_repo_id takes it (formats/huggingface.md
-- R-HF-002, Q-HF-124): the model columns of a local repository's rows hold both segments and the slash, 193 bytes.
ALTER TABLE huggingface_commits DROP CONSTRAINT huggingface_commits_model_check;
ALTER TABLE huggingface_commits ADD CONSTRAINT huggingface_commits_model_check CHECK (octet_length(model) BETWEEN 1 AND 193);
ALTER TABLE huggingface_refs DROP CONSTRAINT huggingface_refs_model_check;
ALTER TABLE huggingface_refs ADD CONSTRAINT huggingface_refs_model_check CHECK (octet_length(model) BETWEEN 1 AND 193);
