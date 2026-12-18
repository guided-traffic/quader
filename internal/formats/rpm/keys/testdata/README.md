# Test data of the presets' keys

`leap-15.6-repomd.xml` and `leap-15.6-repomd.xml.asc` are `distribution/leap/15.6/repo/oss/repodata/repomd.xml` and its detached
signature as `downloadcontentcdn.opensuse.org` served them on 2026-12-18, unchanged: 11,381 and 827 bytes. The signature is one
version 3 packet, RSA over SHA-512 by the key ID `35A2F86E29B700A4`, the openSUSE Project Signing Key of `../opensuse.asc`, made on
2024-06-20. `TestR_RPM_017_OpenSUSEsKeyVerifiesItsVersion3Signature` verifies the pair with that key (formats/rpm.md Q-RPM-89).

`leap-15.6-repomd.xml.key` is `distribution/leap/15.6/repo/oss/repodata/repomd.xml.key` of `download.opensuse.org` as served on
2026-12-18, unchanged: 1,687 bytes. It holds the same openSUSE Project Signing Key with its older self-signature, which expired on
2026-06-19; `../opensuse.asc` carries the renewed one. `TestR_RPM_018_AKeyQuaderShipsIsOfferedBeforeTheUpstreamsKeyFile` offers the
shipped key where this file offers none (formats/rpm.md Q-RPM-100).
