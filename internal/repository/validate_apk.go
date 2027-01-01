package repository

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The rules of the apk format's member of a document that the schema cannot say (formats/alpine.md R-APK-016, R-APK-017, Q-APK-8): a
// remote's upstream keys are required and checked when they are saved, and each key's algorithm, size and key id are stored read-only beside
// them; the directories a mirror keeps whole are directories of the remote's tree. A create from a preset's URL has the preset's keys by
// then (applyPresetSettings).

const (
	apkFormat      = "apk"
	apkKeysPointer = "/apk/upstreamKeys"
	// apkDirectories is the member that names the directories of the upstream's tree, apk.directories, and its namesake in apk.mirror.
	apkDirectories = "directories"
)

// stripAPKReadOnly takes the read-only member out of the apk member before the member is validated against its schema: a client that
// writes back what it read sends it, and it is derived again from the keys in validateAPK.
func stripAPKReadOnly(info catalog.Entry, d *Document) {
	if string(info.ID) != apkFormat || len(d.APK) == 0 {
		return
	}
	m := debMemberMap(d.APK)
	if _, ok := m[debKeyList]; ok {
		delete(m, debKeyList)
		d.APK = remarshalMember(m, d.APK)
	}
}

// apkListedKey is one key of apk.upstreamKeyList.
type apkListedKey struct {
	Algorithm string `json:"algorithm"`
	Bits      int    `json:"bits"`
	KeyID     string `json:"keyId"`
}

// validateAPK checks apk.upstreamKeys of a remote repository and derives apk.upstreamKeyList (R-APK-016): keys that are missing, do not
// parse, hold a private key or a key of another kind answer invalid_value at /apk/upstreamKeys with the reason, a key too weak to trust
// weak_key.
func validateAPK(v *validation, info catalog.Entry, d *Document) {
	if string(info.ID) != apkFormat || d.Class != Remote {
		return
	}
	m := debMemberMap(d.APK)
	if m == nil {
		m = map[string]json.RawMessage{}
	}
	validateAPKMirror(v, info, d, m)
	keys := debKeysOf(m)
	switch {
	case keys == "" && d.probeOnly:
		// The test's stage Signature says that no key verifies the index (Q-API-601).
		return
	case keys == "":
		v.put(errs.Required(apkKeysPointer, "is required: an apk remote stores only indexes a key of the upstream verifies; paste the upstream's public keys as PEM"))
		return
	}
	parsed, err := adb.ParsePublicKeys([]byte(keys))
	if err != nil {
		reason := errs.ReasonPublicKey
		if errors.Is(err, adb.ErrWeakKey) {
			reason = errs.ReasonWeakKey
		}
		v.put(errs.InvalidValue(apkKeysPointer, reason, err.Error()))
		return
	}
	m[debKeyList] = apkKeyListOf(parsed)
	d.APK = remarshalMember(m, d.APK)
}

// validateAPKMirror refuses a directory of apk.mirror.directories that is not one of the remote's directories in effect (Q-APK-108070):
// apk.directories, else those of the preset at the document's address, else the schema's default. A test of a form that is not saved
// stores nothing and is not held to it.
func validateAPKMirror(v *validation, info catalog.Entry, d *Document, m map[string]json.RawMessage) {
	var kept, tree []string
	if d.probeOnly || json.Unmarshal(objectMembers(m["mirror"])[apkDirectories], &kept) != nil || len(kept) == 0 {
		return // a value of another shape is the schema's finding
	}
	if raw := m[apkDirectories]; len(raw) > 0 && json.Unmarshal(raw, &tree) != nil {
		return
	}
	if len(tree) == 0 {
		var base *url.URL
		if rs, err := parseStoredRemote(d.Remote); err == nil {
			base, _ = url.Parse(rs.URL) //nolint:errcheck // an address that does not read is no preset's, and the remote section's finding
		}
		tree = info.DefaultList(apkDirectories, func(preset string) bool { return discover.SameUpstream(base, preset) })
	}
	for i, dir := range kept {
		if !slices.Contains(tree, dir) {
			v.put(errs.InvalidValue("/apk/mirror/"+apkDirectories+"/"+strconv.Itoa(i), errs.ReasonNeedsOther,
				strconv.Quote(dir)+" is not one of this remote's directories. Add it to Directories first."))
		}
	}
}

// apkKeyListOf is the read-only list of the keys of apk.upstreamKeys, in their order.
func apkKeyListOf(keys []adb.PublicKey) json.RawMessage {
	list := make([]apkListedKey, len(keys))
	for i, k := range keys {
		list[i] = apkListedKey{Algorithm: k.Algorithm, Bits: k.Bits, KeyID: hex.EncodeToString(k.ID[:])}
	}
	raw, _ := json.Marshal(list) //nolint:errchkjson // strings and ints always marshal
	return raw
}
