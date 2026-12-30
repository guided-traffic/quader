// Package keys holds the release keys the RPM distributions of the presets sign their repomd.xml with (formats/rpm.md R-RPM-017,
// R-RPM-018, Q-RPM-61, Q-RPM-89, Q-RPM-97): armored, each file as its distribution publishes it, except almalinux-8.asc, which holds the
// one key of AlmaLinux's file that has not expired. The format gives them to its presets as rpm.upstreamKeys, and the signatures ship them
// as the anchors rocky-keys, almalinux-keys, centos-stream-keys, opensuse-keys and suse-keys, since the same keys sign the distributions'
// packages (signatures.md R-SIG-017, Q-SIG-516, Q-SIG-517, Q-SIG-519, Q-SIG-520). It embeds the files and imports nothing, a leaf, so that
// its test reads the keys without the format.
//
//   - rocky-8.asc, rocky-9.asc, rocky-10.asc: dl.rockylinux.org/pub/rocky/RPM-GPG-KEY-Rocky-{8,9,10}.
//   - almalinux-8.asc, almalinux-9.asc, almalinux-10.asc: repo.almalinux.org/almalinux/RPM-GPG-KEY-AlmaLinux-{8,9,10}.
//   - centos-official.asc: www.centos.org/keys/RPM-GPG-KEY-CentOS-Official-SHA256, which signs CentOS Stream 9 and 10.
//   - opensuse.asc: download.opensuse.org/tumbleweed/repo/oss/repodata/repomd.xml.key, the openSUSE Project Signing Key, which signs
//     Tumbleweed and Leap with version 3 signatures.
//   - opensuse-backports-sle15.asc, opensuse-backports-sle16.asc: build.opensuse.org's signing keys of openSUSE:Backports:SLE-15-SP6
//     and openSUSE:Backports:SLE-16.0, which sign Leap 15.6's and Leap 16.0's community packages (release bp156, bp160).
//   - suse-sle12-sle15.asc: /usr/lib/rpm/gnupg/keys/gpg-pubkey-39db7c82-66c5d91a.asc of Leap 16.0's suse-build-key package, the key of
//     SUSE's keys page for SUSE Linux Enterprise 12 and 15, which signs Leap 15.6's packages of service packs 0 to 5.
//   - suse-sle15.asc, suse-sle16.asc: updates.suse.com/SUSE/Products/SLE-BCI/{15-SP6,16.0}/x86_64/product/repodata/repomd.xml.key,
//     which sign Leap 15.6's packages of SUSE Linux Enterprise 15 SP6 and Leap 16.0's of SUSE Linux Enterprise 16.
//
// How each was obtained and where its fingerprint was checked is in docs/developer/rpm.md (The presets' keys); TestR_RPM_017_TheKeysOfThePresets
// pins every fingerprint and fails 90 days before a key expires that its distribution has not ended. A key change of a distribution is a release of Quader.
package keys

import _ "embed" // the key files

var (
	//go:embed rocky-8.asc
	rocky8 string
	//go:embed rocky-9.asc
	rocky9 string
	//go:embed rocky-10.asc
	rocky10 string
	//go:embed almalinux-8.asc
	alma8 string
	//go:embed almalinux-9.asc
	alma9 string
	//go:embed almalinux-10.asc
	alma10 string
	//go:embed centos-official.asc
	centos string
	//go:embed opensuse.asc
	opensuse string
	//go:embed opensuse-backports-sle15.asc
	backports15 string
	//go:embed opensuse-backports-sle16.asc
	backports16 string
	//go:embed suse-sle12-sle15.asc
	suse12 string
	//go:embed suse-sle15.asc
	suse15 string
	//go:embed suse-sle16.asc
	suse16 string
)

// Rocky returns the release keys of Rocky Linux 8, 9 and 10, one armored block after the other, a copy.
func Rocky() []byte { return []byte(rocky8 + rocky9 + rocky10) }

// AlmaLinux returns the release keys of AlmaLinux 8, 9 and 10, one armored block after the other, a copy.
func AlmaLinux() []byte { return []byte(alma8 + alma9 + alma10) }

// CentOS returns CentOS's official signing key, which signs CentOS Stream, a copy.
func CentOS() []byte { return []byte(centos) }

// OpenSUSE returns the openSUSE Project Signing Key, which signs Tumbleweed and Leap, and the keys of openSUSE's Backports for SUSE
// Linux Enterprise 15 SP6 and 16, which sign Leap's community packages, a copy.
func OpenSUSE() []byte { return []byte(opensuse + backports15 + backports16) }

// SUSE returns SUSE's package signing keys of SUSE Linux Enterprise 12 and 15, 15 since 2023, and 16, which sign the packages Leap takes
// from SUSE Linux Enterprise, a copy.
func SUSE() []byte { return []byte(suse12 + suse15 + suse16) }
