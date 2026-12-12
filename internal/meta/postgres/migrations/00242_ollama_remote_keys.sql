-- quader:phase expand
--
-- The own key of an Ollama remote (formats/ollama.md R-OLL-011, Q-OLL-10): one ed25519 key per remote repository, generated in the
-- transaction that creates it. When the upstream challenges a request with a realm on its own host, the remote signs the token request
-- with it as Ollama signs its own; a person adds the public half at the upstream to read private models there. public_key is the key in
-- the form of an authorized_keys line ("ssh-ed25519 AAAA…"); private_key the 32-byte seed, sealed with the stored-secret key ring
-- (R-ARCH-021, registered in internal/secrets with the row key repo_id), so a sealed key copied to another row does not open. The row goes
-- with its repository.
CREATE TABLE ollama_remote_keys (
    repo_id     bigint      PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    public_key  text        NOT NULL CHECK (public_key LIKE 'ssh-ed25519 %' AND length(public_key) <= 128),
    private_key text        NOT NULL CHECK (length(private_key) <= 1024),
    created_at  timestamptz NOT NULL DEFAULT now()
);
