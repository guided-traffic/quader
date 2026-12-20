-- The mode and the theme are two choices of a user's preferences (api-and-ui.md R-API-021, R-UI-293, Q-UI-2421): the column theme held
-- the mode, light or dark, and is renamed scheme with its check; the new column theme holds the colours, cold or warm, or NULL for the
-- installation's theme (R-UI-294, kept in system_state under the key theme). Pre-alpha, no data migration (Q-ARCH-340): the rows keep
-- their mode under the new name, and no reader has a theme yet.
ALTER TABLE user_preferences RENAME COLUMN theme TO scheme;
ALTER TABLE user_preferences RENAME CONSTRAINT user_preferences_theme_check TO user_preferences_scheme_check;
ALTER TABLE user_preferences ADD COLUMN theme text CHECK (theme IN ('cold', 'warm'));
