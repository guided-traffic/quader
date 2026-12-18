# Test data of the OpenPGP check

`centos-stream-9-zlib-rsaheader.pgp` is the header signature (`RSAHEADER`, tag 268) of
`9-stream/BaseOS/x86_64/os/Packages/zlib-1.2.11-35.el9.x86_64.rpm` of `mirror.stream.centos.org`, read on 2026-12-18 from the first
64 KiB of the package: one version 3 signature packet, 536 bytes, RSA over SHA-256 by the key ID `05B555B38483C65D`, CentOS's official
signing key (`internal/formats/rpm/keys/centos-official.asc`), made on 2022-11-16. The package's header is bytes 5,608 to 11,381; the
SHA-256 of the header and the packet's trailer (`00 63 75 0b b6`) is the digest `TestR_SIG_006_AVersion3SignatureIsReadAsAVersion4One`
pins. The package itself is not kept: the packet and its digest are what the check of a stored digest reads (signatures.md Q-SIG-23).
