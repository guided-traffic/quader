-- quader:phase expand
--
-- The runtime switch of the global offline mode (repositories-and-proxy.md R-REPO-031): one row, off until an administrator switches
-- it on through PUT /api/v1/system/proxy-offline. While it is on, or while the configuration key proxy.global_offline is, no remote
-- repository contacts its upstream. Every replica holds the row in memory and reads it again on a note in the change area
-- upstream_state, which the changing transaction writes, so the switch takes effect on every replica within the bound of R-ARCH-018,
-- with or without Valkey. The package internal/proxy/offline is the one door to the table.
CREATE TABLE proxy_offline_switch (
    singleton  boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    enabled    boolean     NOT NULL DEFAULT false,
    reason     text        NOT NULL DEFAULT '' CHECK (char_length(reason) <= 500),
    revision   bigint      NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid        NULL REFERENCES principal (id) ON DELETE SET NULL
);
INSERT INTO proxy_offline_switch (singleton) VALUES (true);
