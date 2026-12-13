-- quader:phase expand
--
-- Named outbound proxies (repositories-and-proxy.md R-REPO-037): the proxies an administrator defines under Settings, the one a
-- remote repository names (outboundProxy.mode named, stored in its document) and the default of each scope, repositories for the
-- remote repositories in default mode and system for every other outbound client but the object store's. Every replica reads the
-- table into a snapshot that the change area outbound_proxies refreshes, and the outbound factory picks the proxy from it per
-- request, so a change of a default reaches every client without rewriting a repository or building a client again. The store
-- internal/outboundproxies is the one door to the table.
--
-- password holds the sealed value (R-ARCH-021, row key the name), password_ref a reference to a file under
-- config_as_code.secrets_dir ({"file": "<domain>/<name>"}); at most one of them. At most one row is the default of a scope: every
-- write locks the table in share row exclusive mode first and checks it (409 proxy_default_taken).
CREATE TABLE outbound_proxies (
    name           text        PRIMARY KEY CHECK (name ~ '^[a-z0-9][a-z0-9._-]{0,63}$'),
    proxy_url      text        NOT NULL CHECK (char_length(proxy_url) BETWEEN 1 AND 2048),
    username       text        NOT NULL DEFAULT '' CHECK (char_length(username) <= 1024),
    password       text        NULL,
    password_ref   jsonb       NULL CHECK (password_ref IS NULL OR jsonb_typeof(password_ref) = 'object'),
    bypass_hosts   text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(bypass_hosts) <= 256),
    default_scopes text[]      NOT NULL DEFAULT '{}' CHECK (default_scopes <@ ARRAY['repositories', 'system']::text[]),
    revision       bigint      NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at     timestamptz NOT NULL DEFAULT now(),
    created_by     uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    updated_by     uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    CHECK (password IS NULL OR password_ref IS NULL)
);

INSERT INTO cluster_epoch (area) VALUES ('outbound_proxies');
