-- Queries of the public catalogue of the Bastion registrations (bastion.md R-BAS-101 to R-BAS-108; W-35's package P6, the tables of
-- 00146_bastion_catalogue). The builder (internal/bastionmain/catalogue) writes them in the worker's job bastion-catalogue, one run at a
-- time in the cluster; the catalogue routes of the Bastion interface read them. Identifiers travel as text and are cast here. A row of
-- bastion_catalogue is keyed by the SHA-256 of its path (Q-BAS-602), which every statement that names a path computes from it.

-- name: BastionCatalogueRegistrations :many
-- Every registration with its name: the builder builds for those whose web interface is on, a disabled one's too, so that an enable
-- finds its catalogue current (R-BAS-133).
SELECT p.id::text AS id, p.name
  FROM principal p JOIN bastion b ON b.principal_id = p.id
 WHERE p.kind = 'bastion'
 ORDER BY p.name;

-- name: BastionCatalogueState :many
-- The builder's state of a registration; no row before its first build and after its catalogue was deleted.
SELECT floor, seq, salt, base_url, stopped, public, built_at, checked_at
  FROM bastion_catalogue_state WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid;

-- name: BastionCatalogueStateInit :exec
-- The state of a registration's first build. floor is above every number a catalogue of the registration handed out before (the
-- caller takes the clock in microseconds), so that a cursor of an earlier catalogue answers reset.
INSERT INTO bastion_catalogue_state (bastion_id, floor, seq)
VALUES (sqlc.arg(bastion_id)::text::uuid, sqlc.arg(floor)::bigint, sqlc.arg(floor)::bigint - 1)
ON CONFLICT (bastion_id) DO NOTHING;

-- name: BastionCatalogueReserve :one
-- Reserves n numbers of the change list and answers the last of them; the caller numbers its rows from seq - n + 1 in the same
-- transaction, so the numbers of a run are above every number committed before it. With n 0 it takes the row alone.
UPDATE bastion_catalogue_state SET seq = seq + sqlc.arg(n)::bigint
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid
RETURNING seq;

-- name: BastionCatalogueStateSet :exec
-- What a run leaves: the salt and the base URL it rendered with, why it stopped (empty when it did not), the public set, and its
-- times; at its start the public set without what it lost (Q-BAS-167280). built_at moves only with a run that changed a document other
-- than the versions' states a newer check for vulnerabilities moved (Q-BAS-44950).
UPDATE bastion_catalogue_state
   SET salt = sqlc.arg(salt)::bytea, base_url = sqlc.arg(base_url)::text, stopped = sqlc.arg(stopped)::text,
       public = sqlc.arg(public)::jsonb,
       built_at = CASE WHEN sqlc.arg(changed)::boolean THEN now() ELSE built_at END, checked_at = now()
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid;

-- name: BastionCatalogueStop :exec
-- Records that the builder stopped for a registration (bastion_base_url_unknown), creating the state when there is none.
INSERT INTO bastion_catalogue_state (bastion_id, floor, seq, stopped, checked_at)
VALUES (sqlc.arg(bastion_id)::text::uuid, sqlc.arg(floor)::bigint, sqlc.arg(floor)::bigint - 1, sqlc.arg(stopped)::text, now())
ON CONFLICT (bastion_id) DO UPDATE SET stopped = EXCLUDED.stopped, checked_at = now();

-- name: BastionCatalogueDrop :exec
-- Deletes a registration's catalogue whole: its rows, its units and its state (the web interface switched off, R-BAS-102). The
-- documents no other registration names go with the next sweep.
WITH r AS (DELETE FROM bastion_catalogue WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid),
     u AS (DELETE FROM bastion_catalogue_unit WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid)
DELETE FROM bastion_catalogue_state WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid;

-- name: BastionCatalogueHasState :many
-- The registrations that hold a catalogue or a state, so that the builder drops the catalogue of one whose web interface is off.
SELECT bastion_id::text AS bastion_id FROM bastion_catalogue_state;

-- name: BastionCatalogueUnits :many
-- The units of a registration with their fingerprints, the signature objects they name and how a failing one stands (Q-BAS-182335).
SELECT unit, fingerprint, refs, failure, failed_at, state_at, until_at, tried_at, attempts, reason, code, target, status, failed_print, subject
  FROM bastion_catalogue_unit WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid;

-- name: BastionCatalogueUnitSet :exec
-- A unit as a render leaves it, with its failure or none.
INSERT INTO bastion_catalogue_unit (bastion_id, unit, fingerprint, refs,
        failure, failed_at, state_at, until_at, tried_at, attempts, reason, code, target, status, failed_print, subject)
VALUES (sqlc.arg(bastion_id)::text::uuid, sqlc.arg(unit)::text, sqlc.arg(fingerprint)::bytea, sqlc.arg(refs)::text[],
        sqlc.arg(failure)::text, sqlc.narg(failed_at)::timestamptz, sqlc.narg(state_at)::timestamptz, sqlc.narg(until_at)::timestamptz,
        sqlc.narg(tried_at)::timestamptz, sqlc.arg(attempts)::integer, sqlc.arg(reason)::text, sqlc.arg(code)::text, sqlc.arg(target)::text,
        sqlc.arg(status)::integer, sqlc.arg(failed_print)::bytea, sqlc.arg(subject)::jsonb)
ON CONFLICT (bastion_id, unit) DO UPDATE SET fingerprint = EXCLUDED.fingerprint, refs = EXCLUDED.refs,
        failure = EXCLUDED.failure, failed_at = EXCLUDED.failed_at, state_at = EXCLUDED.state_at, until_at = EXCLUDED.until_at,
        tried_at = EXCLUDED.tried_at, attempts = EXCLUDED.attempts, reason = EXCLUDED.reason, code = EXCLUDED.code, target = EXCLUDED.target,
        status = EXCLUDED.status, failed_print = EXCLUDED.failed_print, subject = EXCLUDED.subject;

-- name: BastionCatalogueUnitFail :exec
-- The failure of a unit whose documents, fingerprint and signature objects stay as they are.
INSERT INTO bastion_catalogue_unit (bastion_id, unit, fingerprint, refs,
        failure, failed_at, state_at, until_at, tried_at, attempts, reason, code, target, status, failed_print, subject)
VALUES (sqlc.arg(bastion_id)::text::uuid, sqlc.arg(unit)::text, ''::bytea, '{}'::text[],
        sqlc.arg(failure)::text, sqlc.narg(failed_at)::timestamptz, sqlc.narg(state_at)::timestamptz, sqlc.narg(until_at)::timestamptz,
        sqlc.narg(tried_at)::timestamptz, sqlc.arg(attempts)::integer, sqlc.arg(reason)::text, sqlc.arg(code)::text, sqlc.arg(target)::text,
        sqlc.arg(status)::integer, sqlc.arg(failed_print)::bytea, sqlc.arg(subject)::jsonb)
ON CONFLICT (bastion_id, unit) DO UPDATE SET
        failure = EXCLUDED.failure, failed_at = EXCLUDED.failed_at, state_at = EXCLUDED.state_at, until_at = EXCLUDED.until_at,
        tried_at = EXCLUDED.tried_at, attempts = EXCLUDED.attempts, reason = EXCLUDED.reason, code = EXCLUDED.code, target = EXCLUDED.target,
        status = EXCLUDED.status, failed_print = EXCLUDED.failed_print, subject = EXCLUDED.subject;

-- name: BastionCatalogueUnitsFailing :many
-- The failing units of the registrations, each registration's first per_bastion by their first failure, with the number of all of them
-- and the first failure of all: what the registration's card says (api-and-ui.md R-UI-240).
SELECT f.bastion_id::text AS bastion_id, f.total, f.unit, f.failure, f.failed_at, f.state_at, f.until_at, f.tried_at, f.attempts, f.reason,
       f.code, f.target, f.status, f.subject
  FROM (SELECT u.*, count(*) OVER (PARTITION BY u.bastion_id) AS total,
               row_number() OVER (PARTITION BY u.bastion_id ORDER BY u.failed_at, u.unit) AS place
          FROM bastion_catalogue_unit u
         WHERE u.bastion_id = ANY(sqlc.arg(bastion_ids)::text[]::uuid[]) AND u.failed_at IS NOT NULL) f
 WHERE f.place <= sqlc.arg(per_bastion)::bigint
 ORDER BY f.bastion_id, f.failed_at, f.unit;

-- name: BastionCatalogueUnitOpen :exec
-- A unit some of whose documents were written has no fingerprint until the rest is: a render that ends in between is done again. It keeps
-- the signature objects it names.
UPDATE bastion_catalogue_unit SET fingerprint = ''::bytea
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND unit = sqlc.arg(unit)::text AND fingerprint <> ''::bytea;

-- name: BastionCatalogueUnitDelete :exec
DELETE FROM bastion_catalogue_unit WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND unit = sqlc.arg(unit)::text;

-- name: BastionCatalogueUnitRows :many
-- The rows of a unit, deleted ones included, with the SHA-256 of their documents.
SELECT path, sha256, seq FROM bastion_catalogue
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND unit = sqlc.arg(unit)::text;

-- name: BastionCatalogueUnitLast :one
-- The highest number of the change list a unit holds, 0 without a row: a writer that holds the state row sees whether another one wrote
-- the unit since it read it.
SELECT COALESCE(max(seq), 0)::bigint AS last FROM bastion_catalogue
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND unit = sqlc.arg(unit)::text;

-- name: BastionCatalogueLiveUnits :many
-- The units that hold a live row: a unit the build no longer has is deleted whole.
SELECT DISTINCT unit FROM bastion_catalogue
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND sha256 IS NOT NULL;

-- name: BastionCatalogueDocumentPut :exec
-- Keeps a document's compressed bytes once for every row that names them.
INSERT INTO bastion_catalogue_document (sha256, size, gzip)
VALUES (sqlc.arg(sha256)::bytea, sqlc.arg(size)::integer, sqlc.arg(gzip)::bytea)
ON CONFLICT (sha256) DO NOTHING;

-- name: BastionCatalogueUpsert :exec
-- A path's new document (or its deletion, with a NULL sha256, whose size is then NULL too) under the change's number.
INSERT INTO bastion_catalogue (bastion_id, path_sha256, path, unit, sha256, size, seq, changed_at)
VALUES (sqlc.arg(bastion_id)::text::uuid, sha256(convert_to(sqlc.arg(path)::text, 'UTF8')), sqlc.arg(path)::text, sqlc.arg(unit)::text,
        sqlc.narg(sha256)::bytea, CASE WHEN sqlc.narg(sha256)::bytea IS NULL THEN NULL ELSE sqlc.arg(size)::integer END,
        sqlc.arg(seq)::bigint, now())
ON CONFLICT (bastion_id, path_sha256) DO UPDATE
   SET unit = EXCLUDED.unit, sha256 = EXCLUDED.sha256, size = EXCLUDED.size, seq = EXCLUDED.seq, changed_at = EXCLUDED.changed_at;

-- name: BastionCatalogueSweep :execrows
-- Deletes the documents no row names, the end of a builder's run. The builder runs one at a time (the job's key), so no
-- transaction names a document this statement removes.
DELETE FROM bastion_catalogue_document d
 WHERE NOT EXISTS (SELECT 1 FROM bastion_catalogue c WHERE c.sha256 = d.sha256);

-- name: BastionCatalogueChanges :many
-- The change list after the cursor, in the order of the numbers, at most max_rows; live_only leaves the deleted paths out (a list
-- read from the start).
SELECT path, sha256, COALESCE(size, 0)::integer AS size, seq FROM bastion_catalogue
 WHERE bastion_id = sqlc.arg(bastion_id)::text::uuid AND seq > sqlc.arg(after)::bigint
   AND (NOT sqlc.arg(live_only)::boolean OR sha256 IS NOT NULL)
 ORDER BY seq
 LIMIT sqlc.arg(max_rows)::int;

-- name: BastionCatalogueDocuments :many
-- The live documents of the named paths with their compressed bytes, for the single read and for the builder's own.
SELECT c.path, c.sha256, d.size, d.gzip
  FROM bastion_catalogue c JOIN bastion_catalogue_document d ON d.sha256 = c.sha256
 WHERE c.bastion_id = sqlc.arg(bastion_id)::text::uuid
   AND c.path_sha256 = ANY(ARRAY(SELECT sha256(convert_to(p.path, 'UTF8')) FROM unnest(sqlc.arg(paths)::text[]) AS p(path)));

-- name: BastionCatalogueBatch :many
-- The live documents of a batch in the order of its paths, each by its place in it (from 1), with the compressed bytes of the leading
-- ones alone: up to max_bytes in sum, and always the first's. A later one's gzip is NULL, so that it differs from a path that is not
-- held, which has no row. The sum reads a stored value's size and not the value.
SELECT b.place::integer AS place, b.sha256, b.size,
       (CASE WHEN b.bytes_through <= sqlc.arg(max_bytes)::bigint OR b.bytes_through = octet_length(b.gzip) THEN b.gzip END)::bytea AS gzip
  FROM (SELECT p.place, c.sha256, d.size, d.gzip,
               sum(octet_length(d.gzip)) OVER (ORDER BY p.place) AS bytes_through
          FROM unnest(sqlc.arg(paths)::text[]) WITH ORDINALITY AS p(path, place)
          JOIN bastion_catalogue c ON c.bastion_id = sqlc.arg(bastion_id)::text::uuid
                                  AND c.path_sha256 = sha256(convert_to(p.path, 'UTF8'))
          JOIN bastion_catalogue_document d ON d.sha256 = c.sha256) b
 ORDER BY b.place;

-- name: BastionCataloguePackageFacts :many
-- The fingerprint of every package by its format and name, over every repository that holds it (R-BAS-105): what changes a document
-- of the package and is not a time. The versions and their trash, the package's revision (a change of its metadata), the findings
-- with their status and what the page shows of them, the files' verdicts and releases, the Debian contents' state,
-- whether a file's scripts are read, texts included, the descriptions of an RPM remote's cached files, the signatures with
-- their trust and whether their signer's end date has passed (a write brings none, Q-SIG-28240), the Ansible documentation built for the versions (its generator, its entries, its bytes and when it was built, which
-- moves only with a build and which its page shows), the generator that read the changelog and a remote's roles' argument specs from the
-- archive (R-ANS-052) and the state of a role's documentation, a Terraform provider version's documentation set, the
-- image scans' outcome, the runtimes the versions declare
-- with the lines of the end-of-life data that have ended (R-VULN-056), and those lines for an OCI package with a chart that declares a
-- kubeVersion (Q-VULN-340) and for every Debian package (Q-VULN-16610); for a Hugging Face model the stored metadata documents that name its commits and declare their sizes (the model
-- info, the refs, the model infos at a revision and the listings, Q-BAS-566), so that a branch or a tag that moves to a commit the remote
-- holds already renders the model's list of commits again.
-- No time of a check (scanned_at, checked_at, synced_at, computed_at) enters it: a rescan that finds the same renders no package whole.
-- checks is apart from it: the malware checks of the package's files (when, under which set and its date), which the lists of versions
-- and the versions' states carry (malware-scanning.md Q-MAL-133): a change of checks alone renders those again, nothing else.
-- scans is apart from both: when each image of the package was scanned and against which database, which only the versions' states carry
-- (Q-BAS-44950). A package matched by name has none: its check is as old as its ecosystem's advisory data (vuln_source_state).
-- What a remote's delivery rules say of the package is in the fingerprint too (Q-BAS-167100): the repository's mode and its rules of
-- sections, which may name any package of it, the rules of the package's own name, in either spelling of an image of Docker Hub
-- (formats/oci.md Q-OCI-279), and whether a request's examination keeps its undelivered versions (R-CUR-015), so a rule of one name
-- renders one package.
WITH delivery AS MATERIALIZED (
  SELECT d.id AS repo_id,
         md5(COALESCE(d.config -> 'remote' -> 'delivery' ->> 'mode', '') || ' '
             || COALESCE((SELECT string_agg(s.pattern || ' ' || s.effect, ',' ORDER BY s.pattern)
                            FROM remote_delivery_rules s WHERE s.repo_id = d.id AND s.kind = 'section'), '')) AS sections
    FROM repositories d WHERE d.class = 'remote')
SELECT r.format, p.name,
       md5(string_agg(
         p.id::text || '/' || p.rev_seq::text || '/' ||
         COALESCE((SELECT string_agg(pv.id::text || CASE WHEN pv.trashed_at IS NULL THEN '' ELSE 't' END, ',' ORDER BY pv.id)
                     FROM package_versions pv WHERE pv.package_id = p.id), '') || '/' ||
         COALESCE((SELECT string_agg(f.advisory_id || ' ' || f.version || ' ' || f.status || ' ' || f.severity || ' ' || f.known_exploited::text
                                     || ' ' || array_to_string(f.fixed_versions, ' ') || ' ' || COALESCE(f.cvss_score::text, ''), ',' ORDER BY f.id)
                     FROM vuln_finding f WHERE f.package_id = p.id), '') || '/' ||
         COALESCE(fl.files, '') || '/' ||
         COALESCE((SELECT string_agg(s.id::text || ' ' || s.state || ' ' || COALESCE(st.state, '')
                                     || CASE WHEN signature_expired(s.signer) THEN ' expired' ELSE '' END, ',' ORDER BY s.id, st.state)
                     FROM package_versions pv
                     JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file'
                     JOIN signatures s ON s.subject_sha256 = i.blob_sha256
                     LEFT JOIN signature_trust st ON st.signature_id = s.id
                    WHERE pv.package_id = p.id), '') || '/' ||
         COALESCE((SELECT string_agg(vd.version || ' ' || vd.generator::text || ' ' || vd.entry_count::text || ' ' || vd.total_bytes::text
                                     || ' ' || extract(epoch FROM vd.built_at)::text,
                                     ',' ORDER BY vd.version)
                     FROM ansible_version_docs vd WHERE vd.repo_id = p.repo_id AND vd.name = p.name), '') || '/' ||
         COALESCE((SELECT string_agg(af.version || ' ' || af.state, ',' ORDER BY af.version)
                     FROM ansible_doc_fetches af WHERE af.repo_id = p.repo_id AND af.name = p.name), '') || '/' ||
         COALESCE((SELECT string_agg(ac.version || ' ' || ac.generator::text, ',' ORDER BY ac.version)
                     FROM ansible_changelogs ac WHERE ac.repo_id = p.repo_id AND ac.name = p.name), '') || '/' ||
         -- What a Terraform provider version's document says of its documentation set (metadata.providerDocs: its source, its pages
         -- and those its index lists, bastion.md Q-BAS-584); the set itself is a unit of its own (BastionCatalogueTerraformDocFacts).
         COALESCE((SELECT string_agg(ds.version || ' ' || ds.source || ' ' || ds.pages::text || ' ' || ds.listed::text,
                                     ',' ORDER BY ds.version)
                     FROM tf_doc_sets ds WHERE r.format = 'terraform' AND ds.repo_id = p.repo_id AND ds.name = p.name), '') || '/' ||
         COALESCE((SELECT string_agg(encode(vs.digest, 'hex') || ' ' || vs.state || ' ' || vs.os_eosl::text || ' ' || vs.packages::text
                                     || ' ' || vs.java_archives::text || ' ' || vs.tool, ','
                                     ORDER BY vs.digest)
                     FROM vuln_image_scan vs WHERE vs.repo_id = p.repo_id AND vs.name = p.name), '') || '/' ||
         -- The runtimes the versions declare and the lines of the end-of-life data that have ended (R-VULN-056): a line's end renders
         -- the packages that declare a runtime again, the day it comes, with no other write.
         COALESCE((SELECT string_agg(pv.id::text || ' ' || n.product || ' ' || n.declared, ',' ORDER BY pv.id, n.product, n.declared)
                     FROM package_versions pv JOIN package_runtimes n ON n.version_id = pv.id WHERE pv.package_id = p.id)
                  || (SELECT encode(es.ended_digest, 'hex') FROM vuln_source_state es WHERE es.source = 'eol' AND es.ecosystem = ''), '')
         -- A Helm chart's kubeVersion, which its manifest's facts hold (Q-VULN-340): the same line's end renders an OCI package that
         -- holds a chart that declares one, and every Debian package, whose versions name the releases of their suites (Q-VULN-16610).
         || '/' ||
         COALESCE((SELECT encode(es.ended_digest, 'hex') FROM vuln_source_state es
                    WHERE es.source = 'eol' AND es.ecosystem = ''
                      AND (r.format = 'deb'
                           OR r.format = 'oci'
                              AND EXISTS (SELECT 1 FROM oci_manifests m
                                           WHERE m.repo_id = p.repo_id AND m.name = p.name
                                             AND m.config_facts -> 'chart' ->> 'kubeVersion' <> ''))), '')
         -- A model's stored documents by path, variant and blob (formats/huggingface.md R-HF-014): the paths of the format's layout,
         -- api/models/<id>, …/refs, …/revision/<rev> and …/tree/<commit>, each range read on the table's key ("0" follows "/").
         || '/' ||
         COALESCE((SELECT string_agg(e.path || ' ' || e.variant || ' ' || encode(e.blob_sha256, 'hex'), ',' ORDER BY e.path, e.variant)
                     FROM remote_cache_entries e
                    WHERE r.format = 'huggingface' AND e.repo_id = p.repo_id AND e.kind = 'metadata'
                      AND (e.path IN ('api/models/' || p.name, 'api/models/' || p.name || '/refs')
                           OR (e.path >= ('api/models/' || p.name || '/revision/') COLLATE "C" AND e.path < ('api/models/' || p.name || '/revision0') COLLATE "C")
                           OR (e.path >= ('api/models/' || p.name || '/tree/') COLLATE "C" AND e.path < ('api/models/' || p.name || '/tree0') COLLATE "C"))), '')
         || '/' || COALESCE(dl.sections, '') || '/' ||
         COALESCE((SELECT string_agg(dr.kind || ' ' || COALESCE(dr.version, '') || ' ' || dr.effect || ' ' || COALESCE(dr.from_version, '') || ' '
                                     || COALESCE(dr.to_version, '') || ' ' || dr.to_inclusive::text, ',' ORDER BY dr.name, dr.kind, dr.version)
                     FROM remote_delivery_rules dr
                    WHERE dl.repo_id IS NOT NULL AND dr.repo_id = p.repo_id
                      AND dr.name = ANY(CASE WHEN r.format = 'oci' THEN ARRAY[p.name, 'library/' || p.name, regexp_replace(p.name, '^library/', '')]
                                             ELSE ARRAY[p.name] END)), '')
         || CASE WHEN dl.repo_id IS NOT NULL
                  AND (EXISTS (SELECT 1 FROM remote_delivery_requests dq
                                WHERE dq.repo_id = p.repo_id AND dq.name = p.name AND dq.state = 'open' AND dq.askers > 0)
                       OR EXISTS (SELECT 1 FROM remote_examinations dx
                                   WHERE dx.repo_id = p.repo_id AND dx.name = p.name AND dx.request_id IS NOT NULL)) THEN ' asked' ELSE '' END,
         '|' ORDER BY p.id)) AS fingerprint,
       md5(string_agg(COALESCE(fl.checks, ''), '|' ORDER BY p.id)) AS checks,
       md5(string_agg(COALESCE((SELECT string_agg(encode(vs.digest, 'hex') || ' ' || COALESCE(extract(epoch FROM vs.scanned_at)::text, '')
                                                  || ' ' || COALESCE(vs.db_digest, ''), ',' ORDER BY vs.digest)
                                  FROM vuln_image_scan vs WHERE vs.repo_id = p.repo_id AND vs.name = p.name), ''),
                      '|' ORDER BY p.id)) AS scans
  FROM packages p JOIN repositories r ON r.id = p.repo_id
  LEFT JOIN delivery dl ON dl.repo_id = p.repo_id
  -- The files of the package's versions in one pass: their verdicts and releases for the fingerprint, their checks apart.
  LEFT JOIN LATERAL (
    SELECT string_agg(encode(i.blob_sha256, 'hex') || ' ' || COALESCE(ms.state, '') || ' ' || COALESCE(ms.model_by_name, '') || ' ' || COALESCE(ms.signature, '') || ' '
                      || (mr.sha256 IS NOT NULL)::text || ' ' || COALESCE(dc.state, '') || ' ' || COALESCE(dc.reader, 0)::text || ' '
                      || COALESCE(sr.state, '')
                      || CASE WHEN EXISTS (SELECT 1 FROM item_scripts w WHERE w.item_id = i.id AND w.kind = 'pending') THEN ' named' ELSE '' END
                      || CASE WHEN rd.primary_xml IS NULL THEN '' ELSE ' described ' || rd.reader::text END, ',' ORDER BY i.id) AS files,
           string_agg(COALESCE(extract(epoch FROM ms.scanned_at)::text, '') || ' ' || COALESCE(ms.db_version, '') || ' '
                      || COALESCE(extract(epoch FROM ms.db_built_at)::text, ''), ',' ORDER BY i.id) AS checks
      FROM package_versions pv
      JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.kind = 'file'
      LEFT JOIN malware_scan ms ON ms.sha256 = i.blob_sha256
      LEFT JOIN malware_release mr ON mr.sha256 = i.blob_sha256
      LEFT JOIN deb_contents dc ON dc.item_id = i.id
      LEFT JOIN item_script_reads sr ON sr.item_id = i.id AND sr.sha256 IS NOT DISTINCT FROM i.blob_sha256
      LEFT JOIN rpm_remote_descriptions rd ON rd.item_id = i.id AND rd.sha256 = i.blob_sha256
     WHERE pv.package_id = p.id) fl ON true
 GROUP BY r.format, p.name;

-- name: BastionCatalogueTerraformDocFacts :many
-- The fingerprint of every Terraform version's documentation by its package's name and its version (bastion.md R-BAS-105, Q-BAS-586),
-- over every repository that holds it: a unit of its own, so that a set of up to 5,000 pages is rendered when it changes and never
-- because its package renders. A provider version's set by its head (a remote fetches it after the version and adds pages over its
-- runs, formats/terraform.md R-TF-024, and a publish replaces it whole, so its build time moves with every change), a module version's
-- views by their paths and the stored size of their README and interface (a reindex fills the interface), and whether the version is
-- live, so that its trash takes its documentation. Only versions with a set or a view have a row.
SELECT v.name, v.version,
       md5(string_agg(
         v.repo_id::text || ' ' ||
         EXISTS (SELECT 1 FROM packages p JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
                  WHERE p.repo_id = v.repo_id AND p.name = v.name AND pv.version = v.version)::text || ' ' ||
         COALESCE((SELECT ds.source || ' ' || ds.pages::text || ' ' || ds.listed::text || ' ' || ds.ignored::text || ' '
                          || ds.license || ' ' || ds.license_url || ' ' || extract(epoch FROM ds.built_at)::text
                     FROM tf_doc_sets ds WHERE ds.repo_id = v.repo_id AND ds.name = v.name AND ds.version = v.version), '') || ' ' ||
         COALESCE((SELECT string_agg(mv.path || ' ' || COALESCE(pg_column_size(mv.readme), 0)::text || ' '
                                     || COALESCE(pg_column_size(mv.interface), 0)::text, ',' ORDER BY mv.path)
                     FROM tf_module_views mv WHERE mv.repo_id = v.repo_id AND mv.name = v.name AND mv.version = v.version), ''),
         '|' ORDER BY v.repo_id)) AS fingerprint
  FROM tf_versions v
 WHERE EXISTS (SELECT 1 FROM tf_doc_sets ds WHERE ds.repo_id = v.repo_id AND ds.name = v.name AND ds.version = v.version)
    OR EXISTS (SELECT 1 FROM tf_module_views mv WHERE mv.repo_id = v.repo_id AND mv.name = v.name AND mv.version = v.version)
 GROUP BY v.name, v.version;

-- name: BastionCatalogueRepositoryFacts :many
-- The fingerprint of every repository of a format whose items are paths (generic) by its qualified name: its live files with their
-- blobs, verdicts and releases, and the signatures of each with their trust, which a file's badge and its report of its signatures
-- show (R-BAS-103), as the package's fingerprint holds them; and apart from it their malware checks, which the folders' lists and the
-- files' descriptions carry (Q-MAL-133).
SELECT (pr.key || '/' || r.key)::text AS repository,
       md5(COALESCE(string_agg(i.path || ' ' || encode(i.blob_sha256, 'hex') || ' ' || COALESCE(ms.state, '') || ' ' || COALESCE(ms.model_by_name, '') || ' '
                               || (mr.sha256 IS NOT NULL)::text || ' '
                               || COALESCE((SELECT string_agg(s.id::text || ' ' || s.state || ' ' || COALESCE(st.state, '')
                                                              || CASE WHEN signature_expired(s.signer) THEN ' expired' ELSE '' END, ';'
                                                              ORDER BY s.id, st.state)
                                              FROM signatures s
                                              LEFT JOIN signature_trust st ON st.signature_id = s.id
                                             WHERE s.subject_sha256 = i.blob_sha256), ''), ',' ORDER BY i.path), '')) AS fingerprint,
       md5(COALESCE(string_agg(COALESCE(extract(epoch FROM ms.scanned_at)::text, '') || ' ' || COALESCE(ms.db_version, '') || ' '
                               || COALESCE(extract(epoch FROM ms.db_built_at)::text, ''), ',' ORDER BY i.path), '')) AS checks
  FROM repositories r
  JOIN project pr ON pr.id = r.project_id
  LEFT JOIN items i ON i.repo_id = r.id AND i.trashed_at IS NULL AND i.kind = 'file'
  LEFT JOIN malware_scan ms ON ms.sha256 = i.blob_sha256
  LEFT JOIN malware_release mr ON mr.sha256 = i.blob_sha256
 WHERE r.format = ANY(sqlc.arg(formats)::text[])
 GROUP BY pr.key, r.key;

-- name: BastionCatalogueDocSearchWords :many
-- The words of every entry of an Ansible collection version's documentation in a repository (formats/ansible.md R-ANS-036): the
-- lexemes of its search vector and the folded words of its search text, which the builder hands to the Bastion's catalogue as the
-- tree's searchWords, so that a version's documentation is searched in the browser by the main installation's rule (bastion.md
-- R-BAS-124). The two differ where the parser cuts a word (00e3f8 is 00e3 and f8): the main installation's question is cut alike
-- (ADR-619) and finds the word, its prefixes and its parts, so the browser gets both. A role's are those of its argument specs too,
-- where a remote read them from the archive (R-ANS-052). One statement per version over its rows (at most 5,000), by the primary key.
SELECT e.content_type, e.content_name,
       ARRAY(SELECT DISTINCT w FROM unnest(tsvector_to_array(e.search) || string_to_array(e.search_text, ' ')
                                           || tsvector_to_array(s.search) || string_to_array(s.search_text, ' ')) AS w WHERE w <> '')::text[] AS words
  FROM ansible_doc_entries e
  LEFT JOIN ansible_role_specs s ON e.content_type = 'role' AND s.repo_id = e.repo_id AND s.name = e.name AND s.version = e.version
                                AND s.role = e.content_name
  JOIN repositories r ON r.id = e.repo_id
  JOIN project pr ON pr.id = r.project_id
 WHERE pr.key = sqlc.arg(project)::text AND r.key = sqlc.arg(repository)::text
   AND e.name = sqlc.arg(name)::text AND e.version = sqlc.arg(version)::text;

-- name: BastionCatalogueAdvisorySyncs :many
-- When the advisory data of every ecosystem was synchronised last (vulnerability-scanning.md R-VULN-004), in microseconds since the
-- epoch: the time of the check of every version matched by name (R-VULN-039).
SELECT ecosystem, (extract(epoch FROM synced_at) * 1000000)::bigint AS synced_us
  FROM vuln_source_state
 WHERE source = 'osv' AND synced_at IS NOT NULL
 ORDER BY ecosystem;
