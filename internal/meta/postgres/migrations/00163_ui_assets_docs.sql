-- quader:phase expand
--
-- The documentation site's hashed styles, script and fonts join the UI's shared asset store (R-API-054, R-HA-020, Q-UI-1669): a
-- replica publishes them under the directory docs beside its UI locales, so that a page of the documentation that one release
-- served finds its files on a replica of the other during a rolling upgrade. The directory is no locale code, so the CHECK of
-- 00043 admits it by name.
ALTER TABLE ui_assets DROP CONSTRAINT ui_assets_locale_check,
    ADD CONSTRAINT ui_assets_locale_check CHECK (locale = 'docs' OR locale ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$');
