# BuildKit's registry cache, both forms

The two forms `docker buildx build --cache-to type=registry,ref=…` pushes ([R-OCI-053](../../../../../../docs/spec/formats/oci.md#r-oci-053--buildkits-registry-cache)),
written once by hand from BuildKit's sources (`moby/buildkit` `master` at `686edfa5e`, read on 2026-12-12), not recorded from a client.
Every file is a few hundred bytes; the digests in the documents are the files' own.

| File | Shape | Where the shape comes from |
|---|---|---|
| `manifest.json` | OCI image manifest: config `application/vnd.buildkit.cacheconfig.v0`, the layers | `cache/remotecache/export.go`, `NewExportableCache` with `image-manifest=true` (BuildKit's default since v0.21; it requires `oci-mediatypes=true`): `SetConfig` makes the cache config `ExportedManifest.Config`, `AddCacheBlob` the blobs `Layers` |
| `index.json` | OCI image index whose entries are the layers and, last, the cache config | the same with `image-manifest=false`, `oci-mediatypes=true`: `AddCacheBlob` appends the blobs, then `SetConfig` the cache config, to `ExportedIndex.Manifests` |
| `list.json` | Docker manifest list of the same entries, Docker layer types | the same with `oci-mediatypes=false`: `images.MediaTypeDockerSchema2ManifestList`; `FinalizeCache` (`compression.ConvertAllLayerMediaTypes`) gives the layers Docker's type |
| `cache-config.json` | the cache config | `CacheConfig` of `cache/remotecache/v1/types/spec.go`: `layers` (`blob`, `parent`), `records` (`layers`, `digest`, `inputs`); the registry reads none of it |
| `layer-1.tar.gz`, `layer-2.tar.gz` | two gzip tar layers of one file each | any build's layers |

Left out: the annotations BuildKit may set on a layer descriptor and a layer's `annotations` in the cache config; the registry reads
none of them. To change a fixture, edit it and update the digests and sizes that name it.
