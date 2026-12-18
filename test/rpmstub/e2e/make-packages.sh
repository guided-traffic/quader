#!/bin/sh
# Builds the two packages of the RPM e2e set (formats/rpm.md R-RPM-032, Q-RPM-35) with rpmbuild in the Fedora 45 image that
# internal/formats/rpm/testdata/make-fixtures.sh pins: quader-e2e-local, which the set publishes to a local repository, and
# quader-e2e-remote, which the test upstream serves to a remote. Each is noarch, depends on nothing (AutoReqProv off) and installs
# /usr/bin/<name>, a script that prints "hello from <name> 1.0-1", so that one package file installs on AlmaLinux 10 (rpm 4.19), Fedora
# and openSUSE Leap 16 (rpm 4.20). Run it from anywhere; it writes the two files next to itself.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
image=fedora@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c
docker run --rm -v "$here:/out" "$image" sh -eu -c '
dnf install -y -q rpm-build >/dev/null 2>&1
export SOURCE_DATE_EPOCH=1767225600
for name in quader-e2e-local quader-e2e-remote; do
  top=/tmp/rpmbuild-$name
  mkdir -p $top/SOURCES $top/SPECS
  printf "#!/bin/sh\necho \"hello from %s 1.0-1\"\n" $name > $top/SOURCES/$name.sh
  cat > $top/SPECS/$name.spec <<SPEC
Name:           $name
Version:        1.0
Release:        1
Summary:        A package of the RPM e2e set of Quader
License:        Apache-2.0
BuildArch:      noarch
AutoReqProv:    no
Source0:        $name.sh

%description
Installs /usr/bin/$name, which prints one line.

%prep
%build
%install
install -D -m 0755 %{SOURCE0} %{buildroot}/usr/bin/$name

%files
/usr/bin/$name
SPEC
  rpmbuild -bb --quiet --define "_topdir $top" --define "_buildhost build.quader.invalid" \
    --define "use_source_date_epoch_as_buildtime 1" --define "clamp_mtime_to_source_date_epoch 1" $top/SPECS/$name.spec
  cp $top/RPMS/noarch/$name-1.0-1.noarch.rpm /out/
done
'
