package registry

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// FreshnessHeader is the response header of a repository's freshness (registry-signing-keys.md, "Freshness header").
const FreshnessHeader = "x-hex-freshness"

// freshnessEntry is one entry of the header: the expiry, the key's ID and its signature.
type freshnessEntry struct {
	expires int64
	key     []byte
	sig     []byte
}

// freshnessMessage is what a freshness key signs: the prefix, the expiry as 8 bytes big-endian, the payload's SHA-256.
func freshnessMessage(expires int64, hash [32]byte) []byte {
	b := []byte(prefixFreshness)
	b = binary.BigEndian.AppendUint64(b, uint64(expires)) //nolint:gosec // an expiry is at most 2^63 - 1, so the bits are its value
	return append(b, hash[:]...)
}

// parseFreshness reads the header's entries as hex_registry.erl does: entries separated by commas, at most 16 of them, each with
// expires, key and sig once; spaces and tabs around a separator ignored; an entry it cannot read skipped.
func parseFreshness(header string) []freshnessEntry {
	parts := strings.Split(header, ",")
	if len(parts) > maxSignatures {
		return nil
	}
	var out []freshnessEntry
	for _, p := range parts {
		if e, ok := parseFreshnessEntry(p); ok {
			out = append(out, e)
		}
	}
	return out
}

func parseFreshnessEntry(entry string) (freshnessEntry, bool) {
	params := map[string][]string{}
	for _, part := range strings.Split(entry, ";") {
		name, value, _ := strings.Cut(part, "=")
		name, value = strings.Trim(name, " \t"), strings.Trim(value, " \t")
		params[name] = append(params[name], value)
	}
	one := func(name string) (string, bool) {
		v := params[name]
		return firstOf(v), len(v) == 1
	}
	exp, ok1 := one("expires")
	keyHex, ok2 := one("key")
	sig, ok3 := one("sig")
	if !ok1 || !ok2 || !ok3 || exp == "" || strings.Trim(exp, "0123456789") != "" {
		return freshnessEntry{}, false
	}
	expires, err := strconv.ParseInt(exp, 10, 64) // at most 2^63 - 1: the signature covers 8 bytes
	if err != nil {
		return freshnessEntry{}, false
	}
	sigBytes, err := base64.StdEncoding.Strict().DecodeString(sig)
	if err != nil || base64.StdEncoding.EncodeToString(sigBytes) != sig {
		return freshnessEntry{}, false
	}
	if strings.ToLower(keyHex) != keyHex { // hex_core reads lowercase digits only
		return freshnessEntry{}, false
	}
	id, err := hex.DecodeString(keyHex)
	if err != nil {
		return freshnessEntry{}, false
	}
	return freshnessEntry{expires: expires, key: id, sig: sigBytes}, true
}

func firstOf(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

// CheckFreshness checks a response's x-hex-freshness header against the freshness keys of the signing key list, for the payload
// hash of the file it answers (hex_registry:check_freshness/4). It returns the latest expiry among the valid entries: a caller that
// stores the file serves the stored copy after a failed fetch only until then. A signing key list without freshness keys turns the
// check off and returns the zero time. An entry counts when a usable freshness key signed it for the hash and it expires at most 60
// days from now; none is ErrUntrustedFreshness, and only expired ones an *ExpiryError of ErrFreshnessExpired.
func (k *KeyLists) CheckFreshness(header string, hash [32]byte, now time.Time) (time.Time, error) {
	if len(k.Signing.FreshnessKeys) == 0 {
		return time.Time{}, nil
	}
	keys := usable(k.Signing.FreshnessKeys)
	latest, found := int64(0), false
	for _, e := range parseFreshness(header) {
		if e.expires > now.Unix()+freshnessMaxValidity {
			continue
		}
		if !signedBy(freshnessMessage(e.expires, hash), []Signature{{KeyID: e.key, Signature: e.sig}}, keys) {
			continue
		}
		if !found || e.expires > latest {
			latest, found = e.expires, true
		}
	}
	if !found {
		return time.Time{}, ErrUntrustedFreshness
	}
	if latest <= now.Unix() {
		return time.Time{}, expiry(ErrFreshnessExpired, latest)
	}
	return time.Unix(latest, 0), nil
}
