-- quader:phase expand
--
-- The words of a NuGet ID in search_doc are those of the ID as published, split at ".", "-", "_" and where a capital follows a
-- lower-case letter or a digit (formats/nuget.md R-NUGET-010): "NewtonsoftJson" is found by "json". The writer and the fill of 00172
-- built them of the lower-case ID, which has no capital to split at. This step empties search_fields, so that the fill of
-- `quader migrate` after the steps (TextFolds, ha-and-helm.md Q-HA-511) writes search_doc and search_fields of every stored version
-- again, from the ID as published and the metadata, as the writer writes them now.
UPDATE nuget_version SET search_fields = NULL WHERE search_fields IS NOT NULL;
