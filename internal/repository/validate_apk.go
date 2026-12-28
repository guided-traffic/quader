package repository

import (
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// The rules of the apk format's member of a document that the schema cannot say (formats/alpine.md R-APK-016, Q-APK-8): a remote's
// upstream keys are required and checked when they are saved, and each key's algorithm, size and key id are stored read-only beside
// them. A create from a preset's URL has the preset's keys by then (applyPresetSettings).

const (
	apkFormat      = "apk"
	apkKeysPointer = "/apk/upstreamKeys"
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

// apkKeyListOf is the read-only list of the keys of apk.upstreamKeys, in their order.
func apkKeyListOf(keys []adb.PublicKey) json.RawMessage {
	list := make([]apkListedKey, len(keys))
	for i, k := range keys {
		list[i] = apkListedKey{Algorithm: k.Algorithm, Bits: k.Bits, KeyID: hex.EncodeToString(k.ID[:])}
	}
	raw, _ := json.Marshal(list) //nolint:errchkjson // strings and ints always marshal
	return raw
}
