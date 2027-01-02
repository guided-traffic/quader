-- quader:phase expand
--
-- The failures of the units of a Bastion's public catalogue (bastion.md R-BAS-105, Q-BAS-182335). failure is how a unit stands whose
-- last render failed: reduced, its documents without a part the page works without; kept, as it was before; withheld, without a
-- document. '' is a unit rendered whole, which has none of the other columns.
--
-- failed_at is the first failure since the last whole render, state_at since when the unit stands as it does, until_at the end of the
-- hour a kept unit has whose content is behind, tried_at and attempts the last attempt and their number, which decide the next one.
-- reason, code, target and status say what failed: the class of the failure, the problem code, the read and the answer's status (0 for
-- none). failed_print is the unit's fingerprint at the last attempt, whose change is tried at once. subject names the unit for the card:
-- kind, format, name, key, version, repository.
ALTER TABLE bastion_catalogue_unit
    ADD COLUMN failure      text        NOT NULL DEFAULT '' CHECK (failure IN ('', 'reduced', 'kept', 'withheld')),
    ADD COLUMN failed_at    timestamptz NULL,
    ADD COLUMN state_at     timestamptz NULL,
    ADD COLUMN until_at     timestamptz NULL,
    ADD COLUMN tried_at     timestamptz NULL,
    ADD COLUMN attempts     integer     NOT NULL DEFAULT 0,
    ADD COLUMN reason       text        NOT NULL DEFAULT '',
    ADD COLUMN code         text        NOT NULL DEFAULT '',
    ADD COLUMN target       text        NOT NULL DEFAULT '',
    ADD COLUMN status       integer     NOT NULL DEFAULT 0,
    ADD COLUMN failed_print bytea       NOT NULL DEFAULT '\x'::bytea,
    ADD COLUMN subject      jsonb       NOT NULL DEFAULT '{}'::jsonb,
    ADD CHECK ((failure = '') = (failed_at IS NULL) AND (failure = '') = (state_at IS NULL) AND (failure = '') = (tried_at IS NULL));

-- The card's list: the failing units of a registration, the longest first.
CREATE INDEX bastion_catalogue_unit_by_failure ON bastion_catalogue_unit (bastion_id, failed_at, unit) WHERE failed_at IS NOT NULL;
