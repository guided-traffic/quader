# An ORAS artifact

`manifest.json` is the manifest of a file pushed as an artifact ([R-VULN-059](../../../../../../docs/spec/vulnerability-scanning.md#r-vuln-059--a-model-and-an-artifact-of-the-empty-config-are-no-image)):
the empty config over one file under a layer type an image uses. Recorded on 2026-12-25 from `PackManifest` of `oras.land/oras-go` v2.6.3, the
library `oras push` packs with, not from the client; the file is `hello.txt`, six bytes.

`older-layout.json` is the same file as an artifact of the older layout: no `artifactType`, the blob `{}` under a config type of its own.
Recorded on 2027-01-01 from the same library.
