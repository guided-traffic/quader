-- quader:phase expand
--
-- The signs of a Bastion registration (bastion.md R-BAS-9350): what only a Bastion that no longer behaves like one can cause. One row per
-- registration and rule, open while closed_at is NULL; a new case after the closing starts the row anew.
--   kind         certain, likely or through. The rules are a list in Go (bastionmain.SignRule), so a new one needs no step here.
--   seen         what was seen and expected what a Bastion does, as the API answers them: no path, no package and no credential.
--   replica      the name the caller gave itself, address where it called from, both of the case that opened the sign.
--   event_at     when the last event about the row was written and event_count the count it told, so that the hourly event of a sign
--                that goes on is written once whichever replica adds to the row.
CREATE TABLE bastion_sign (
    bastion_id  uuid        NOT NULL REFERENCES bastion (principal_id) ON DELETE CASCADE,
    rule        text        NOT NULL CHECK (rule ~ '^[a-z_]{1,40}$'),
    kind        text        NOT NULL CHECK (kind IN ('certain', 'likely', 'through')),
    first_at    timestamptz NOT NULL,
    last_at     timestamptz NOT NULL,
    count       bigint      NOT NULL CHECK (count > 0),
    seen        jsonb       NOT NULL CHECK (jsonb_typeof(seen) = 'object'),
    expected    jsonb       NOT NULL CHECK (jsonb_typeof(expected) = 'object'),
    replica     text        NOT NULL,
    address     inet        NULL,
    event_at    timestamptz NOT NULL,
    event_count bigint      NOT NULL,
    closed_at   timestamptz NULL,
    PRIMARY KEY (bastion_id, rule)
);
