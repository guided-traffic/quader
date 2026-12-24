#!/bin/sh
# The part of make-fixtures.sh that runs inside the Fedora image: a spec with an epoch, every kind of dependency, a configuration file,
# a directory, a ghost, a link and twelve changelog entries, built by rpmbuild into a noarch package and its source package; the
# repository createrepo_c makes of the two; the metadata decompressed as goldens; the primary it writes with --baseurl; the package list as
# the SQLite database it writes with --database; rpm -qp's values of each.
set -eu
dnf install -y -q rpm-build createrepo_c zstd >/dev/null
top=/tmp/rpmbuild
mkdir -p $top/SOURCES $top/SPECS
printf '#!/bin/sh\necho "quader-hello"\n' > $top/SOURCES/quader-hello.sh
cat > $top/SPECS/quader-hello.spec <<'SPEC'
Name:           quader-hello
Epoch:          2
Version:        1.0
Release:        1
Summary:        Says hello & means it <really>
License:        Apache-2.0
URL:            https://quader.invalid/hello
Vendor:         Quader test archive
Packager:       Quader test archive <rpmstub@quader.invalid>
BuildArch:      noarch
Source0:        quader-hello.sh
Requires:       bash >= 4.0
Requires:       /usr/bin/quader-hello
Requires(pre):  /usr/sbin/useradd
Requires(post): /bin/sh
Provides:       quader-greeter = 1.0
Conflicts:      quader-hello-old < 1.0
Obsoletes:      quader-hello-legacy <= 0.9
Recommends:     quader-docs
Suggests:       bash-completion
Supplements:    quader-tools
Enhances:       quader-shell >= 2

%description
A package file of the reader test of Quader.
It says "hello" & keeps <angle brackets> and Grüße.

%prep
%build
%install
install -D -m 0755 %{SOURCE0} %{buildroot}%{_bindir}/quader-hello
ln -s quader-hello %{buildroot}%{_bindir}/qh
install -d -m 0755 %{buildroot}%{_sysconfdir}/quader-hello.d
printf 'greeting=hello\n' > %{buildroot}%{_sysconfdir}/quader-hello.conf
install -d %{buildroot}%{_docdir}/quader-hello
printf 'Hello.\n' > %{buildroot}%{_docdir}/quader-hello/README
install -d %{buildroot}%{_localstatedir}/log

%pre
getent passwd quader >/dev/null || useradd -r quader || :

%post
true

%files
%{_bindir}/quader-hello
%{_bindir}/qh
%config(noreplace) %{_sysconfdir}/quader-hello.conf
%dir %{_sysconfdir}/quader-hello.d
%doc %{_docdir}/quader-hello/README
%ghost %{_localstatedir}/log/quader-hello.log

%changelog
* Thu Jan 01 2026 Quader test archive <rpmstub@quader.invalid> - 2:1.0-1
- Release 1.0, entry 12.
* Wed Dec 31 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.11-1
- Entry 11 with <brackets> & an ampersand.
* Tue Dec 30 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.10-1
- Entry 10.
* Mon Dec 29 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.9-1
- Entry 9.
* Sun Dec 28 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.8-1
- Entry 8.
* Sat Dec 27 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.7-1
- Entry 7.
* Fri Dec 26 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.6-1
- Entry 6.
* Thu Dec 25 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.5-1
- Entry 5.
* Wed Dec 24 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.4-1
- Entry 4.
* Tue Dec 23 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.3-1
- Entry 3.
* Mon Dec 22 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.2-1
- Entry 2.
* Sun Dec 21 2025 Quader test archive <rpmstub@quader.invalid> - 2:0.1-1
- Entry 1.
SPEC
export SOURCE_DATE_EPOCH=1767225600
rpmbuild -ba --quiet --define "_topdir $top" --define '_buildhost build.quader.invalid' \
  --define 'use_source_date_epoch_as_buildtime 1' --define 'clamp_mtime_to_source_date_epoch 1' \
  --define '_source_payload w19.zstdio' $top/SPECS/quader-hello.spec
repo=/tmp/repo
mkdir -p $repo
cp $top/RPMS/noarch/quader-hello-1.0-1.noarch.rpm $top/SRPMS/quader-hello-1.0-1.src.rpm $repo/
touch -d @1767225600 $repo/*.rpm
createrepo_c --quiet --revision 1767225600 --set-timestamp-to-revision $repo
cp $repo/quader-hello-1.0-1.noarch.rpm $repo/quader-hello-1.0-1.src.rpm /out/
mkdir -p /out/createrepo
cp $repo/repodata/repomd.xml /out/createrepo/repomd.xml
for t in primary filelists other; do
  zstd -dcq $repo/repodata/*-$t.xml.zst > /out/createrepo/$t.xml
done
# The primary of a repository whose packages lie on another server (R-RPM-016): each location has an xml:base.
elsewhere=/tmp/elsewhere
mkdir -p $elsewhere
cp -p $repo/quader-hello-1.0-1.noarch.rpm $elsewhere/
createrepo_c --quiet --baseurl https://packages.quader.invalid/el10/ --revision 1767225600 --set-timestamp-to-revision $elsewhere
zstd -dcq $elsewhere/repodata/*-primary.xml.zst > /out/createrepo/primary-baseurl.xml
# The SQLite form of the package list (R-RPM-016), of the same repository; createrepo_c writes it on request alone, compressed with bzip2.
database=/tmp/database
mkdir -p $database
cp -p $repo/*.rpm $database/
createrepo_c --quiet --database --revision 1767225600 --set-timestamp-to-revision $database
cp $database/repodata/*-primary.sqlite.bz2 /out/createrepo/primary.sqlite.bz2
qf='name=%{NAME}\nepoch=%{EPOCHNUM}\nversion=%{VERSION}\nrelease=%{RELEASE}\narch=%{ARCH}\nsourcerpm=%{SOURCERPM}\nsummary=%{SUMMARY}\nlicense=%{LICENSE}\nvendor=%{VENDOR}\ngroup=%{GROUP}\npackager=%{PACKAGER}\nurl=%{URL}\nbuildhost=%{BUILDHOST}\nbuildtime=%{BUILDTIME}\nsize=%{LONGSIZE}\narchivesize=%{LONGARCHIVESIZE}\nsha256header=%{SHA256HEADER}\n[file=%{FILENAMES} %{FILEMODES:octal} %{FILEFLAGS}\n][require=%{REQUIRENAME} %{REQUIREFLAGS} %{REQUIREVERSION}\n][provide=%{PROVIDENAME} %{PROVIDEFLAGS} %{PROVIDEVERSION}\n][changelog=%{CHANGELOGTIME} %{CHANGELOGNAME}\n]'
for f in quader-hello-1.0-1.noarch.rpm quader-hello-1.0-1.src.rpm; do
  rpm -qp --nosignature --nodigest --queryformat "$qf" $repo/$f > /out/createrepo/$f.query
done
