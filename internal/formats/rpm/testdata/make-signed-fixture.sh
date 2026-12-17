#!/bin/sh
# Builds the signature fixtures of R-RPM-030 in the Fedora image make-fixtures.sh pins (rpm 6.1.0), with two test keys made once by gpg
# (RSA 3072, no passphrase): the binary package of make-fixtures.sh, a package of rpm's format 4, signed by `rpmsign --addsign` with the
# first key, which rpm writes into RSAHEADER; and an empty package of rpm's format 6 built here, signed with both keys, which rpm writes
# into OPENPGP, its payload named by SHA-256, SHA-512 and SHA3-256. It writes signed/ next to itself: the two packages, each key's public
# half and what `rpm -Kv` says of each package once the keys are imported. The private halves are not kept: no test signs with them. A
# run makes new keys.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
image=fedora@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c
mkdir -p "$here/signed"
docker run --rm -v "$here:/out" "$image" sh -eu -c '
dnf install -y -q rpm-build rpm-sign gnupg2 >/dev/null 2>&1
export GNUPGHOME=/tmp/gnupg SOURCE_DATE_EPOCH=1767225600
mkdir -m 700 $GNUPGHOME
for who in publisher second; do
  gpg --batch --quiet --pinentry-mode loopback --passphrase "" \
    --quick-gen-key "Quader test $who <$who@quader.invalid>" rsa3072 sign never 2>/dev/null
  fp=$(gpg --list-keys --with-colons "$who@quader.invalid" | awk -F: "/^fpr/ { print \$10; exit }")
  gpg --armor --export "$fp" > /out/signed/$who.asc
  rpm --import /out/signed/$who.asc
  eval "fp_$who=$fp"
done
cp /out/quader-hello-1.0-1.noarch.rpm /out/signed/
rpmsign --addsign --define "_gpg_name $fp_publisher" /out/signed/quader-hello-1.0-1.noarch.rpm >/dev/null 2>&1
mkdir -p /tmp/rpmbuild/SPECS
cat > /tmp/rpmbuild/SPECS/quader-six.spec <<SPEC
Name:           quader-six
Version:        1.0
Release:        1
Summary:        A package of rpm format 6
License:        Apache-2.0
BuildArch:      noarch

%description
A signature fixture of Quader.

%files

%changelog
* Thu Jan 01 2026 Quader test archive <rpmstub@quader.invalid> - 1.0-1
- Release 1.0.
SPEC
rpmbuild -bb --quiet --define "_topdir /tmp/rpmbuild" --define "_rpmformat 6" --define "_buildhost build.quader.invalid" \
  --define "use_source_date_epoch_as_buildtime 1" /tmp/rpmbuild/SPECS/quader-six.spec
cp /tmp/rpmbuild/RPMS/noarch/quader-six-1.0-1.noarch.rpm /out/signed/
for fp in $fp_publisher $fp_second; do
  rpmsign --addsign --define "_gpg_name $fp" /out/signed/quader-six-1.0-1.noarch.rpm >/dev/null 2>&1
done
cd /out/signed
for f in quader-hello-1.0-1.noarch.rpm quader-six-1.0-1.noarch.rpm; do rpm -Kv $f > $f.checksig; done
'
