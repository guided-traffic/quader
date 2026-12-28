package repository

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/qname"
)

// The rules of the Debian format's member of a document that the document alone decides (R-DEB-020): the upstream keys of a remote are
// checked when they are saved, each key's fingerprint, user ID and creation time are stored read-only beside them, a mirror needs them, and a remote without them
// carries a warning. What needs the other repositories (a remote that is a member of a virtual repository needs keys) is decided with
// the members (members.go, debMemberUnverified).

const (
	// debFormat is the ID of the Debian format.
	debFormat = "deb"
	// warningDebUpstreamUnverified is raised for a remote without upstream keys: it stores what its upstream sends, and its clients
	// verify with their own keyrings (R-DEB-020).
	warningDebUpstreamUnverified = "deb_upstream_unverified"
	// debKeyList is the read-only member of the deb member that lists the keys of upstreamKeys: each key's fingerprint, user ID and
	// creation time, in the order they are saved (R-DEB-020, Q-UI-2064).
	debKeyList     = "upstreamKeyList"
	debKeysPointer = "/deb/upstreamKeys"
	// acceptPassedMember is the member of deb that lets a remote take releases whose Valid-Until has passed (R-DEB-019, Q-DEB-23060), and
	// warningDebExpiredReleasesAccepted the warning of a remote with it on.
	acceptPassedMember                = "acceptExpiredReleases"
	warningDebExpiredReleasesAccepted = "deb_expired_releases_accepted"
)

// stripDebReadOnly takes the read-only member out of the deb member before the member is validated against its schema: a client that
// writes back what it read sends it, and it is derived again from the keys in validateDeb.
func stripDebReadOnly(info catalog.Entry, d *Document) {
	if string(info.ID) != debFormat || len(d.Deb) == 0 {
		return
	}
	m := debMemberMap(d.Deb)
	if m == nil {
		return
	}
	if _, ok := m[debKeyList]; ok {
		delete(m, debKeyList)
		d.Deb = remarshalMember(m, d.Deb)
	}
}

// validateDeb checks deb.upstreamKeys of a remote repository (archiveCertificates) and derives deb.upstreamKeyList (R-DEB-020); the keys
// of a mirror are required (required at the same pointer).
func validateDeb(v *validation, info catalog.Entry, d *Document) {
	if string(info.ID) != debFormat || d.Class != Remote {
		return
	}
	m := debMemberMap(d.Deb)
	if m == nil {
		m = map[string]json.RawMessage{}
	}
	keys := debKeysOf(m)
	if keys != "" {
		certs, ok := archiveCertificates(v, d, debKeysPointer, keys, acceptsExpiredKeys(m))
		if !ok {
			return
		}
		m[debKeyList] = debKeyListOf(certs)
		d.Deb = remarshalMember(m, d.Deb)
	} else {
		v.warnings = append(v.warnings, Warning{
			Code: warningDebUpstreamUnverified, Pointer: debKeysPointer,
			Detail: "the remote has no upstream keys: it stores what its upstream sends and its clients verify with their own keyrings",
		})
	}
	checkExpiredKeysAccepted(v, debFormat, warningDebExpiredKeysAccepted, m, keys)
	checkExpiredReleasesAccepted(v, m, keys)
	validateDebMirror(v, d)
	if keys == "" && remoteMode(d) == ModeMirror {
		v.put(errs.Required(debKeysPointer, "a mirror hands the upstream's content on to its clients and needs deb.upstreamKeys to verify it"))
	}
}

// checkExpiredReleasesAccepted refuses deb.acceptExpiredReleases on a remote without keys, as deb.acceptExpiredKeys, and warns of a remote
// that has it on: a release held back or replayed on the way is not noticed there (Q-DEB-23060, H-5126).
func checkExpiredReleasesAccepted(v *validation, m map[string]json.RawMessage, keys string) {
	var on bool
	if json.Unmarshal(m[acceptPassedMember], &on) != nil || !on {
		return
	}
	const pointer = "/" + debFormat + "/" + acceptPassedMember
	if keys == "" {
		v.put(errs.InvalidValue(pointer, errs.ReasonNeedsOther, "needs deb.upstreamKeys"))
		return
	}
	v.warnings = append(v.warnings, Warning{
		Code: warningDebExpiredReleasesAccepted, Pointer: pointer,
		Detail: "the remote accepts releases past their Valid-Until: right for an archive that no longer changes, " +
			"wrong for a repository that is still updated",
	})
}

// debListedKey is one key of deb.upstreamKeyList: what a person recognises a key by (its user ID and its creation date), and its
// fingerprint, the detail that compares it with what the archive publishes (Q-UI-2064).
type debListedKey struct {
	Fingerprint string    `json:"fingerprint"`
	UserID      string    `json:"userId"`
	Created     time.Time `json:"created"`
}

// listedUserIDMax is the most characters of a key's user ID that a list of keys shows: OpenPGP bounds a user ID by its packet alone,
// and the schema's `maxLength` of `UpstreamArchiveKey.userId` is this number.
const listedUserIDMax = 1024

// listedUserID is a key's user ID as a list of keys shows it, cut to listedUserIDMax characters.
func listedUserID(id string) string {
	if r := []rune(id); len(r) > listedUserIDMax {
		return string(r[:listedUserIDMax])
	}
	return id
}

// debKeyListOf is the read-only list of the certificates of deb.upstreamKeys, in their order.
func debKeyListOf(certs []openpgp.Certificate) json.RawMessage {
	list := make([]debListedKey, 0, len(certs))
	for _, c := range certs {
		list = append(list, debListedKey{Fingerprint: c.Fingerprint, UserID: listedUserID(c.UserID), Created: c.Created.UTC()})
	}
	raw, _ := json.Marshal(list) // strings and times always marshal
	return raw
}

// remoteMode reads remote.mode of a document without resolving the whole section.
func remoteMode(d *Document) string {
	var s struct {
		Mode string `json:"mode"`
	}
	_ = json.Unmarshal(d.Remote, &s) //nolint:errcheck // the section was resolved before; a section that does not read is pull-through
	return s.Mode
}

// debMemberMap reads a deb member as an object, nil when it is none.
func debMemberMap(raw json.RawMessage) map[string]json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// remarshalMember writes the member in the canonical form; it keeps the old text when the new one does not marshal.
func remarshalMember(m map[string]json.RawMessage, old json.RawMessage) json.RawMessage {
	out, err := json.Marshal(m)
	if err != nil {
		return old
	}
	return canonicalObject(out)
}

// debKeysOf is deb.upstreamKeys of a member: the armored text, "" for none or null.
func debKeysOf(m map[string]json.RawMessage) string {
	var s *string
	if raw, ok := m["upstreamKeys"]; ok && json.Unmarshal(raw, &s) == nil && s != nil {
		return trimKeys(*s)
	}
	return ""
}

func trimKeys(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\r' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

// debMemberUnverified reports whether a repository row is a remote Debian repository without upstream keys: such a repository cannot
// be a member of a virtual repository, because a virtual repository signs what it merges with its own key and would hand on content
// nobody checked (R-DEB-020, R-DEB-025).
func debMemberUnverified(format, class string, config []byte) bool {
	if format != debFormat || Class(class) != Remote {
		return false
	}
	var doc struct {
		Deb map[string]json.RawMessage `json:"deb"`
	}
	_ = json.Unmarshal(config, &doc) //nolint:errcheck // a document that does not read has no keys
	return debKeysOf(doc.Deb) == ""
}

// debFingerprintsOf lists the fingerprints of the certificates in a deb member's upstreamKeys, in the order they are saved. The keys
// were checked when they were saved; a certificate that has expired since still has its fingerprint. A block that does not read has
// none.
func debFingerprintsOf(member json.RawMessage) []string {
	certs := debCertificatesOf(member)
	out := make([]string, 0, len(certs))
	for _, c := range certs {
		out = append(out, c.Fingerprint)
	}
	return out
}

// debCertificatesOf reads the certificates of a deb member's upstreamKeys as they are stored, none for a block that does not read.
func debCertificatesOf(member json.RawMessage) []openpgp.Certificate {
	keys := debKeysOf(debMemberMap(member))
	if keys == "" {
		return nil
	}
	certs, err := openpgp.ParseStoredArchiveKeys([]byte(keys), openpgp.Limits{}, openpgp.KeyPolicy{})
	if err != nil {
		return nil
	}
	return certs
}

// debKeysDistrusted lists the fingerprints whose releases an update leaves without a key that verifies them for sure: those it takes out
// (debKeysRemoved), and where it switches deb.acceptExpiredKeys off, the keys that have expired. The remote verifies the releases
// they verified again from the stored bytes (Q-DEB-7390).
func debKeysDistrusted(cur, nd *Document, removed []string) []string {
	if cur.Format != debFormat || cur.Class != Remote || !acceptsExpiredKeys(debMemberMap(cur.Deb)) || acceptsExpiredKeys(debMemberMap(nd.Deb)) {
		return removed
	}
	out := slices.Clone(removed)
	for _, c := range debCertificatesOf(cur.Deb) {
		if c.HasExpiredSigner(time.Now()) && !slices.Contains(out, c.Fingerprint) {
			out = append(out, c.Fingerprint)
		}
	}
	return out
}

// debKeysRemoved lists the fingerprints the update takes out of deb.upstreamKeys of a remote repository (R-DEB-020, Q-DEB-42): the
// fingerprints of the stored member that the new member lacks. A repository that is no remote Debian repository removes none.
func debKeysRemoved(cur, nd *Document) []string {
	if cur.Format != debFormat || cur.Class != Remote {
		return nil
	}
	after := debFingerprintsOf(nd.Deb)
	var out []string
	for _, fp := range debFingerprintsOf(cur.Deb) {
		if !slices.Contains(after, fp) && !slices.Contains(out, fp) {
			out = append(out, fp)
		}
	}
	return out
}

// checkDebKeysKept refuses an update that takes the last upstream key from a remote Debian repository that is a member of a virtual
// repository (R-DEB-020): the virtual repository would sign content nobody verified. The document rules refuse the same for a mirror
// (validateDeb).
func (s *Service) checkDebKeysKept(ctx context.Context, qs *q.Queries, v *validation, id int64, name qname.Repo, cur, nd *Document) error {
	if nd.Format != debFormat || nd.Class != Remote || debKeysOf(debMemberMap(nd.Deb)) != "" || debKeysOf(debMemberMap(cur.Deb)) == "" {
		return nil
	}
	refs, err := lockReferencing(ctx, qs, id, name)
	if err != nil {
		return err
	}
	if refs = debSigners(refs); len(refs) > 0 {
		v.add(debKeysPointer, errs.ReasonInUse,
			"the remote is a member of the virtual repository "+refs[0].Key+", which signs what it merges with its own key; it keeps deb.upstreamKeys while it is a member")
	}
	return nil
}

// debSigners keeps the Debian virtual repositories of the virtual repositories that list a remote Debian repository: only they sign
// what they merge (R-DEB-020). A virtual repository of a format whose protocol is /files/ lists it as a member of any format and
// serves its stored files as they are (Q-REPO-543).
func debSigners(refs []q.ListReferencingVirtualsRow) []q.ListReferencingVirtualsRow {
	return slices.DeleteFunc(refs, func(r q.ListReferencingVirtualsRow) bool { return r.Format != debFormat })
}
