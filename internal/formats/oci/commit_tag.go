package oci

// What the upstream catalogue makes of a tag that is a hash (formats/oci.md Q-OCI-356): a pipeline that tags each build with its git
// commit (ghcr.io's sigstore/cosign/cosign carries 315 such tags among its first 1,000) gives a tag no person reads as a version (R-UI-283).
// The catalogue keeps it as a version a client may pull, flags it, lists it after every named tag and counts it, so that the screen shows
// it as a detail of the list. The web applies the same rule to the stored tags (web/src/app/shared/commit-tag.ts), and the statements
// OCINamedLatest and PackageViewList state it again to keep a commit tag from an image's latest while another tag is (Q-OCI-357).

// flagCommit is the flag of a version whose tag is a hash (R-CUR-007).
const flagCommit = "commit"

// commitTag reports whether a tag is a hash: wholly 7 to 64 lowercase hexadecimal digits with at least one digit and one letter, a git
// commit short or whole or a SHA-256. A hash inside a name a person chose (`v1.2-abc1234`, `sha-4f2a9c1`) is no such tag, and neither is
// a number (`20261219`) or a word (`deadbeef`). A tag named by a digest (`sha256-<hex>.sig`) is an attachment (Q-OCI-353), not this.
func commitTag(tag string) bool {
	if len(tag) < 7 || len(tag) > 64 {
		return false
	}
	digit, letter := false, false
	for i := range len(tag) {
		switch c := tag[i]; {
		case c >= '0' && c <= '9':
			digit = true
		case c >= 'a' && c <= 'f':
			letter = true
		default:
			return false
		}
	}
	return digit && letter
}
