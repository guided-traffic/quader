package shipped

import (
	"bytes"
	"encoding/json"
	"slices"
)

// What a refresh of the TUF targets takes away (R-SIG-066, Q-SIG-431). The gate subtracts a narrowing without cryptography, so a refresh
// that only adds a log, an authority or a key must not narrow (it would refuse every publicly signed artifact until the trust job ran),
// and one that removes or changes anything the previous document held must (it may no longer know a signer the old rows count).

// TrustedRootNarrows reports whether the trusted root after a refresh knows less than the one before: an entry of a log, a certificate
// authority, a CT log or a timestamp authority of before is not in after exactly as it was (removed, its key or URL replaced, its
// validity given an end or moved), or another member differs. A document that does not read narrows (fail closed). The lists are the
// members of trusted_root.json whose entries a refresh may add to.
func TrustedRootNarrows(before, after []byte) bool {
	return narrows(before, after, []string{"tlogs", "certificateAuthorities", "ctlogs", "timestampAuthorities"})
}

// NPMKeysNarrow reports the same of npm's keys: a key of before is not in after exactly as it was (removed, replaced, its validity
// shortened or given an end), or another member differs.
func NPMKeysNarrow(before, after []byte) bool { return narrows(before, after, []string{"keys"}) }

// narrows compares two documents member by member: a member named in lists is a list whose every entry of before must be in after, in
// any order; every other member must be equal. Entries and members are compared in a canonical form (keys sorted, no white space), so
// that a document written again with other spacing or another order of its keys is the same document.
func narrows(before, after []byte, lists []string) bool {
	var b, a map[string]json.RawMessage
	if json.Unmarshal(before, &b) != nil || json.Unmarshal(after, &a) != nil || b == nil || a == nil {
		return true
	}
	for name, bv := range b {
		av, ok := a[name]
		if !ok {
			return true
		}
		if slices.Contains(lists, name) {
			if !contained(bv, av) {
				return true
			}
			continue
		}
		if !equalJSON(bv, av) {
			return true
		}
	}
	for name := range a {
		if _, ok := b[name]; !ok && !slices.Contains(lists, name) {
			return true // a member the previous document lacked may restrict what the others say
		}
	}
	return false
}

// contained reports whether every entry of the list before is an entry of the list after.
func contained(before, after json.RawMessage) bool {
	var b, a []json.RawMessage
	if json.Unmarshal(before, &b) != nil || json.Unmarshal(after, &a) != nil {
		return false
	}
	have := make(map[string]bool, len(a))
	for _, e := range a {
		c, ok := canonical(e)
		if !ok {
			return false
		}
		have[c] = true
	}
	for _, e := range b {
		if c, ok := canonical(e); !ok || !have[c] {
			return false
		}
	}
	return true
}

func equalJSON(a, b json.RawMessage) bool {
	ca, okA := canonical(a)
	cb, okB := canonical(b)
	return okA && okB && ca == cb
}

// canonical is a JSON value with its object keys sorted and no white space; numbers keep their spelling.
func canonical(v json.RawMessage) (string, bool) {
	d := json.NewDecoder(bytes.NewReader(v))
	d.UseNumber()
	var x any
	if d.Decode(&x) != nil {
		return "", false
	}
	out, err := json.Marshal(x)
	return string(out), err == nil
}
