# Test data of the OpenPGP check

`centos-stream-9-zlib-rsaheader.pgp` is the header signature (`RSAHEADER`, tag 268) of
`9-stream/BaseOS/x86_64/os/Packages/zlib-1.2.11-35.el9.x86_64.rpm` of `mirror.stream.centos.org`, read on 2026-12-18 from the first
64 KiB of the package: one version 3 signature packet, 536 bytes, RSA over SHA-256 by the key ID `05B555B38483C65D`, CentOS's official
signing key (`internal/formats/rpm/keys/centos-official.asc`), made on 2022-11-16. The package's header is bytes 5,608 to 11,381; the
SHA-256 of the header and the packet's trailer (`00 63 75 0b b6`) is the digest `TestR_SIG_006_AVersion3SignatureIsReadAsAVersion4One`
pins. The package itself is not kept: the packet and its digest are what the check of a stored digest reads (signatures.md Q-SIG-23).

The five `leap-*-rsaheader.pgp` are the header signatures (`RSAHEADER`) of packages of
`downloadcontentcdn.opensuse.org/distribution/leap/<release>/repo/oss/x86_64/`, read on 2026-12-18 by range requests of the lead, the
signature header and the header; each is one version 3 packet of RSA, and the header's digest (the header and the packet's five-octet
trailer) is what `TestR_SIG_017_LeapsPackagesVerifyWithTheOpenSUSEAndSUSEKeys` pins. gpg verified each over the header too.

| File | Package | Key ID, hash | Header bytes | Made |
|---|---|---|---|---|
| `leap-15.6-libverto-libev1-32bit-rsaheader.pgp` | `libverto-libev1-32bit-0.2.6-150000.5.2.1` | `70AF9E8139DB7C82`, SHA-256 | 5,096 to 8,452 | 2024-01-03 |
| `leap-15.6-389-ds-rsaheader.pgp` | `389-ds-2.2.8~git51.3688d68-150600.6.6` | `F74F09BC3FA1D6CE`, SHA-256 | 5,608 to 220,228 | 2024-05-09 |
| `leap-16.0-389-ds-rsaheader.pgp` | `389-ds-3.0.6~git249.6688af9b2-160000.1.1` | `FEC28EAF09D9EA69`, SHA-512 | 4,504 to 272,269 | 2026-03-24 |
| `leap-15.6-libomalloc-devel-rsaheader.pgp` | `libomalloc-devel-4.3.1.p3-bp156.1.6` | `8A49EB0325DB7AE0`, SHA-512 | 5,608 to 12,388 | 2024-05-13 |
| `leap-16.0-radcli-compat-devel-rsaheader.pgp` | `radcli-compat-devel-1.4.0-bp160.1.11` | `488C583D287A0027`, SHA-512 | 4,504 to 8,813 | 2025-09-10 |

The keys are those of `internal/formats/rpm/keys`: SUSE's `suse-sle12-sle15.asc`, `suse-sle15.asc`, `suse-sle16.asc` and openSUSE's
`opensuse-backports-sle15.asc`, `opensuse-backports-sle16.asc`.
