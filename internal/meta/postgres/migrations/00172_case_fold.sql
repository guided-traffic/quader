-- quader:phase expand
--
-- Case is folded by Quader, not by the database (ha-and-helm.md R-HA-013, Q-HA-511). The database orders and classifies text like C
-- (Q-HA-510), so lower(), ILIKE and the 'simple' dictionary of the text search change ASCII letters only: a search for `ölmann` missed
-- `Ölmann`. Every index and stored column a search reads is now built of text Quader folded (internal/textfold: NFC, then simple case
-- folding), when the value is written and, for the rows stored before this step, by the migration Job after its steps (the fill of
-- TextFolds, which writes every row whose folded column is NULL). No index, stored column or function of the schema folds or
-- classifies a letter any more; TestR_HA_013_NoIndexOrStoredColumnFoldsCase holds that for the migrated schema.

-- 1. Packages (api-and-ui.md R-API-064): name_fold and display_fold are the folded name and display name, search_words the words of
--    both (textfold.Words). The search field's statement A reads name_fold in byte order, statement B the vector of search_words; they
--    replace the index on lower(name) and the vectors of the lower-cased name and display name (00076, 00135).
ALTER TABLE packages ADD COLUMN name_fold text COLLATE "C", ADD COLUMN display_fold text COLLATE "C", ADD COLUMN search_words text;
DROP INDEX packages_name_lower;
DROP INDEX packages_display_words;
ALTER TABLE packages DROP COLUMN name_words;
ALTER TABLE packages ADD COLUMN name_words tsvector GENERATED ALWAYS AS (to_tsvector('simple'::regconfig, COALESCE(search_words, ''))) STORED;
CREATE INDEX packages_name_words ON packages USING gin (name_words);
CREATE INDEX packages_name_fold ON packages (name_fold);

-- 2. The find of Ansible collections (formats/ansible.md R-ANS-057): the weighted vector of the folded words of the namespace and name
--    (A), the tags (B) and the description (C), written with the row; it replaces the expression index of 00138, whose vector the
--    dictionary lowered.
DROP INDEX ansible_collection_versions_search;
ALTER TABLE ansible_collection_versions ADD COLUMN search tsvector;
CREATE INDEX ansible_collection_versions_search ON ansible_collection_versions USING gin (search);

-- 3. The roles of a remote Ansible repository (R-ANS-057): the same vector of the owner and name, the tags and the description, written
--    with the row instead of built from the stored text at every find.
ALTER TABLE ansible_roles ADD COLUMN search tsvector;

-- 4. NuGet (formats/nuget.md R-NUGET-010): the field terms (title:, tags:, author:, description:, summary:) read the folded words of
--    the field, written with the row; search_doc is built of folded words too. A row without search_fields is one the fill has yet to
--    reach, and it writes both.
ALTER TABLE nuget_version ADD COLUMN search_fields jsonb;

-- 5. The order of image tags (formats/oci.md R-OCI-031): a pre-release suffix is matched letter by letter in both cases instead of
--    through lower(). The suffix holds ASCII only (the tag rule above it), so every key and flag stays what it was.
CREATE OR REPLACE FUNCTION oci_tag_sort_key(tag text) RETURNS bytea
    LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE AS $$
DECLARE
  text_end constant bytea := '\x0001';
  m        text[];
  nums     text[];
  n        text;
  last     int;
  suffix   text;
  rank     int;
  k        bytea;
BEGIN
  m := regexp_match(tag, '^v?([0-9]+(?:\.[0-9]+)*)(?:-(.+))?$');
  IF tag !~ '^[a-zA-Z0-9_][a-zA-Z0-9._-]{0,127}$' OR m IS NULL THEN
    RETURN '\x00'::bytea || convert_to(tag, 'UTF8') || text_end;
  END IF;
  nums := string_to_array(m[1], '.');
  last := 0;
  FOR i IN 1 .. cardinality(nums) LOOP
    nums[i] := ltrim(nums[i], '0');
    IF nums[i] <> '' THEN
      last := i;
    END IF;
  END LOOP;
  k := '\x0101'::bytea;
  FOR i IN 1 .. last LOOP
    n := nums[i];
    k := k || '\x01'::bytea || int2send(length(n)::smallint) || convert_to(n, 'UTF8');
  END LOOP;
  suffix := COALESCE(m[2], '');
  rank := CASE WHEN suffix = '' THEN 2
               WHEN suffix ~ '^([aA][lL][pP][hH][aA]|[bB][eE][tT][aA]|[rR][cC]|[pP][rR][eE]|[dD][eE][vV])[0-9.]*$' THEN 0
               ELSE 1 END;
  RETURN k || '\x00'::bytea || set_byte('\x00'::bytea, 0, rank) || convert_to(suffix, 'UTF8') || text_end
           || convert_to(tag, 'UTF8') || text_end;
END $$;

CREATE OR REPLACE FUNCTION oci_tag_prerelease(tag text) RETURNS boolean
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
  SELECT COALESCE(tag ~ '^[a-zA-Z0-9_][a-zA-Z0-9._-]{0,127}$'
                  AND (regexp_match(tag, '^v?[0-9]+(?:\.[0-9]+)*-(.+)$'))[1]
                      ~ '^([aA][lL][pP][hH][aA]|[bB][eE][tT][aA]|[rR][cC]|[pP][rR][eE]|[dD][eE][vV])[0-9.]*$', false)
$$;
