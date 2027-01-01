-- quader:phase expand
--
-- Under an image's config the first bytes of its layers decide whether a manifest whose every layer has a media type of R-SIG-023 is an
-- attachment (signatures.md R-SIG-063). layers_unread says that they were not read yet: a remote stores the manifest before its layers.
-- Until they are, the row is an artifact the signature gate judges and an image the scanning holds. The flag only ever goes from true to
-- false: the digests name bytes that cannot change.
ALTER TABLE oci_manifests
    ADD COLUMN layers_unread boolean NOT NULL DEFAULT false;

-- The stored attachments under an image's config wait for their layers, which the task describe has read where the repository holds them. One
-- of no layer or of more than are read (manifest.MaxAttachmentLayers), or whose layers its row does not keep whole, is an image.
UPDATE oci_manifests m
   SET attachment = false, image = true,
       layers_unread = jsonb_array_length(COALESCE(m.blobs -> 'layers', '[]'::jsonb)) BETWEEN 1 AND 128
                       AND COALESCE((m.blobs ->> 'more')::bigint, 0) = 0
 WHERE m.attachment
   AND m.media_type IN ('application/vnd.oci.image.manifest.v1+json', 'application/vnd.docker.distribution.manifest.v2+json')
   AND translate(btrim(split_part(COALESCE(m.blobs -> 'config' ->> 'mediaType', ''), ';', 1)),
         'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz') IN (
         'application/vnd.oci.image.config.v1+json', 'application/vnd.docker.container.image.v1+json');

ALTER TABLE oci_manifests
    ADD CONSTRAINT oci_manifests_layers_unread_check CHECK (NOT layers_unread OR (image AND NOT attachment));

-- The manifests that wait: the commit of a blob asks whether one names it, and the task describe walks them. Once its layers are read, a
-- row leaves the index.
CREATE INDEX oci_manifests_layers_unread ON oci_manifests (repo_id, name, digest)
    WHERE layers_unread;
