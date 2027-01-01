-- quader:phase expand
--
-- The fold of a name whose ownership is recorded (R-AUTHZ-018 rule 1): the key under which the format takes several spellings for one
-- name, written with the claim; NULL where the format compares names as they are written. The index finds the claimed name of another
-- spelling and the names under the folds of a reservation's pattern.
ALTER TABLE package_ownership ADD COLUMN name_fold text COLLATE "C" NULL CHECK (name_fold <> '');

-- The key of every stored claim, as the format's catalog entry folds the name (catalog.NameFold): the letters A to Z in lower
-- case, in npm also without '-', '_' and '.'.
UPDATE package_ownership
   SET name_fold = NULLIF(translate(package_name, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ' || CASE format WHEN 'npm' THEN '-_.' ELSE '' END,
                                    'abcdefghijklmnopqrstuvwxyz'), '')
 WHERE format IN ('cran', 'go', 'helm', 'npm', 'pub', 'rubygems');

CREATE INDEX package_ownership_fold ON package_ownership (domain, format, name_fold) WHERE name_fold IS NOT NULL;
