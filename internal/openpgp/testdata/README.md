# Test data of internal/openpgp

`debian-archive-keyring.pgp` is `/usr/share/keyrings/debian-archive-keyring.pgp` of the package `debian-archive-keyring` 2025.1,
copied from the image `debian:13` (SHA-256 `506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017`): nine public
certificates, 55,918 bytes binary. The package's copyright file says "The keys in the keyrings don't fall under any copyright".
The test armors it (75,803 bytes) to the form an operator pastes into `deb.upstreamKeys`, so that the 256 KiB and 32 certificate
bounds of R-DEB-034 are tested with a real keyring of that size.

`dsa1024.asc` and `dsa2048.asc` are the public certificates of two test keys made with GnuPG 2.5.21 and thrown away
(`gpg --cert-digest-algo SHA256 --quick-gen-key "dsa1024 test key" dsa1024 sign never`, the clock at 2026-11-01), with subgroups of 160
and 256 bits; each `.sig.asc` is the detached SHA-256 signature by that key, a day later, over the line `Quader test document`. They
show the floor of a DSA key (Q-DEB-380).
