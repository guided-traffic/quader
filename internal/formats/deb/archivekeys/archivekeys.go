// Package archivekeys holds the archive keyrings of the well-known Debian and Ubuntu repositories (repositories-and-proxy.md Q-REPO-379):
// the keyring files apt verifies the archives with, armored, unchanged in their keys. The Debian format gives them to its presets as
// deb.upstreamKeys, and the signatures ship the first two as the anchors debian-archive and ubuntu-archive (signatures.md R-SIG-017). It embeds the
// three files and nothing else, so that both a format (the edge) and the signatures (the domain) can import it.
//
//   - debian-archive-keyring.asc is /usr/share/keyrings/debian-archive-keyring.gpg of the package debian-archive-keyring 2025.1 (Debian 13
//     trixie): the archive, security and stable release keys of Debian 11, 12 and 13. It signs deb.debian.org/debian and
//     deb.debian.org/debian-security.
//   - ubuntu-archive-keyring.asc is /usr/share/keyrings/ubuntu-archive-keyring.gpg of the package ubuntu-keyring 2023.11.28.1 (Ubuntu
//     24.04 noble): the archive keys of 2012 and 2018 and the CD image key of 2012. The 2018 key signs the archive, its security updates
//     and its ports.
//   - debian-archive-removed-keyring.asc holds the 4,096-bit keys of 6.0/squeeze to 10/buster of
//     /usr/share/keyrings/debian-archive-removed-keys.pgp of the package debian-archive-keyring 2025.1, taken on 2026-12-31: the keys a
//     release leaves behind when its time is over. SHA-256 of that file
//     0ff45da93c7fd62cc3f10b4c5019985caf49e5959bb3bf992f558d11963870fa, of the package
//     9ea7778e443144ca490668737a8ab22dd3e748bb99e805e22ec055abeb3c7fac. They sign archive.debian.org/debian and are the keys of that
//     preset alone (formats/debian.md Q-DEB-105280): no live preset's and no anchor.
//
// How they were obtained and checked is in docs/developer/deb.md (The archive keys of the presets); TestR_REPO_062_TheArchiveKeys of
// internal/formats/deb pins every fingerprint of the first two and fails 90 days before a key expires, and
// TestR_REPO_062_TheKeysOfDebiansOldReleases pins those of the third. A key change of a keyring is a release of Quader.
package archivekeys

import _ "embed" // the three keyrings

var (
	//go:embed debian-archive-keyring.asc
	debian string
	//go:embed ubuntu-archive-keyring.asc
	ubuntu string
	//go:embed debian-archive-removed-keyring.asc
	debianRemoved string
)

// Debian returns the armored archive keyring of Debian, a copy.
func Debian() []byte { return []byte(debian) }

// Ubuntu returns the armored archive keyring of Ubuntu, a copy.
func Ubuntu() []byte { return []byte(ubuntu) }

// DebianRemoved returns the armored keys of Debian's old releases (6.0/squeeze to 10/buster), a copy: those of the archive that holds
// these releases, most of them expired.
func DebianRemoved() []byte { return []byte(debianRemoved) }
