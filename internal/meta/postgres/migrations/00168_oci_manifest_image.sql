-- quader:phase expand
--
-- What passes the signature gate or the image scanning untouched is recognised by what it holds (signatures.md R-SIG-063, Q-SIG-82;
-- vulnerability-scanning.md R-VULN-033, Q-VULN-269). oci_manifests.attachment is set at the commit only when every layer of the manifest
-- has a media type of R-SIG-023, and oci_manifests.image says the manifest is a container image a runtime may run: an image manifest
-- that is no attachment, whose config is an image's or one of whose layers a runtime unpacks. The scanning selects by image alone.
--
-- The rows stored before are recomputed once from what they kept (blobs: the config's and the layers' media types; artifact_type: the
-- manifest's own type, else the config's). A row whose blobs do not prove an attachment (none kept, layers left out) is no attachment,
-- and one whose blobs are not kept is an image to scan: what is not known is judged and scanned (fail closed). An index's entries keep
-- no artifact type, so an index stays an attachment only while none of its entries names a platform.

ALTER TABLE oci_manifests ADD COLUMN image boolean NOT NULL DEFAULT false;

UPDATE oci_manifests m
   SET attachment = false
 WHERE m.attachment
   AND CASE
         WHEN m.media_type IN ('application/vnd.oci.image.index.v1+json', 'application/vnd.docker.distribution.manifest.list.v2+json')
           THEN EXISTS (SELECT 1 FROM oci_references r
                         WHERE r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.platform IS NOT NULL)
         ELSE m.blobs IS NULL
           OR COALESCE((m.blobs->>'more')::bigint, 0) > 0
           OR lower(btrim(split_part(COALESCE(m.artifact_type, ''), ';', 1))) NOT IN (
                '', 'application/vnd.oci.empty.v1+json', 'application/vnd.oci.image.config.v1+json',
                'application/vnd.docker.container.image.v1+json',
                'application/vnd.cncf.notary.signature', 'application/jose+json', 'application/cose',
                'application/vnd.dev.cosign.artifact.sig.v1+json', 'application/vnd.dev.cosign.simplesigning.v1+json',
                'application/vnd.dsse.envelope.v1+json', 'application/vnd.in-toto+json', 'application/spdx+json', 'text/spdx',
                'application/vnd.cyclonedx+json', 'application/vnd.cyclonedx+xml', 'application/vnd.syft+json')
              AND lower(btrim(split_part(COALESCE(m.artifact_type, ''), ';', 1)))
                  !~ '^application/vnd\.dev\.sigstore\.bundle(\+json|\.v0\.[0-9]+\+json)$'
           OR EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(m.blobs->'layers', '[]'::jsonb)) l
                       WHERE lower(btrim(split_part(COALESCE(l->>'mediaType', ''), ';', 1))) NOT IN (
                               'application/vnd.cncf.notary.signature', 'application/jose+json', 'application/cose',
                               'application/vnd.dev.cosign.artifact.sig.v1+json', 'application/vnd.dev.cosign.simplesigning.v1+json',
                               'application/vnd.dsse.envelope.v1+json', 'application/vnd.in-toto+json', 'application/spdx+json',
                               'text/spdx', 'application/vnd.cyclonedx+json', 'application/vnd.cyclonedx+xml',
                               'application/vnd.syft+json')
                         AND lower(btrim(split_part(COALESCE(l->>'mediaType', ''), ';', 1)))
                             !~ '^application/vnd\.dev\.sigstore\.bundle(\+json|\.v0\.[0-9]+\+json)$')
       END;

UPDATE oci_manifests m
   SET image = true
 WHERE m.media_type IN ('application/vnd.oci.image.manifest.v1+json', 'application/vnd.docker.distribution.manifest.v2+json')
   AND NOT m.attachment
   AND (m.blobs IS NULL
        OR COALESCE((m.blobs->>'more')::bigint, 0) > 0
        OR lower(btrim(split_part(COALESCE(m.blobs->'config'->>'mediaType', ''), ';', 1))) IN (
             'application/vnd.oci.image.config.v1+json', 'application/vnd.docker.container.image.v1+json', '',
             'application/octet-stream', 'application/json', 'text/html')
        OR EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(m.blobs->'layers', '[]'::jsonb)) l,
                          LATERAL (SELECT lower(btrim(split_part(COALESCE(l->>'mediaType', ''), ';', 1))) AS t) b
                    WHERE b.t LIKE 'application/vnd.oci.image.%' OR b.t LIKE 'application/vnd.docker.%'
                       OR b.t IN ('', 'application/octet-stream', 'application/json', 'text/html')));
