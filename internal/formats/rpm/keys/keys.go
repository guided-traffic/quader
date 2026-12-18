// Package keys holds the release keys the RPM distributions of the presets sign their repomd.xml with (formats/rpm.md R-RPM-017,
// R-RPM-018, Q-RPM-61, Q-RPM-89): armored, each file as its distribution publishes it, except almalinux-8.asc, which holds the one key
// of AlmaLinux's file that has not expired. The format gives them to its presets as rpm.upstreamKeys, and the signatures ship them as the
// anchors rocky-keys, almalinux-keys, centos-stream-keys and opensuse-keys, since the same keys sign the distributions' packages
// (signatures.md R-SIG-017, Q-SIG-516, Q-SIG-517). It embeds the files and imports nothing, a leaf, so that its test reads the keys
// without the format.
//
//   - rocky-8.asc, rocky-9.asc, rocky-10.asc: dl.rockylinux.org/pub/rocky/RPM-GPG-KEY-Rocky-{8,9,10}.
//   - almalinux-8.asc, almalinux-9.asc, almalinux-10.asc: repo.almalinux.org/almalinux/RPM-GPG-KEY-AlmaLinux-{8,9,10}.
//   - centos-official.asc: www.centos.org/keys/RPM-GPG-KEY-CentOS-Official-SHA256, which signs CentOS Stream 9 and 10.
//   - opensuse.asc: download.opensuse.org/tumbleweed/repo/oss/repodata/repomd.xml.key, the openSUSE Project Signing Key, which signs
//     Tumbleweed and Leap with version 3 signatures.
//
// How each was obtained and where its fingerprint was checked is in docs/developer/rpm.md (The presets' keys); TestR_RPM_017_TheKeysOfThePresets
// pins every fingerprint and fails 90 days before a key expires. A key change of a distribution is a release of Quader.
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
)

// Rocky returns the release keys of Rocky Linux 8, 9 and 10, one armored block after the other, a copy.
func Rocky() []byte { return []byte(rocky8 + rocky9 + rocky10) }

// AlmaLinux returns the release keys of AlmaLinux 8, 9 and 10, one armored block after the other, a copy.
func AlmaLinux() []byte { return []byte(alma8 + alma9 + alma10) }

// CentOS returns CentOS's official signing key, which signs CentOS Stream, a copy.
func CentOS() []byte { return []byte(centos) }

// OpenSUSE returns the openSUSE Project Signing Key, which signs Tumbleweed and Leap, a copy.
func OpenSUSE() []byte { return []byte(opensuse) }
