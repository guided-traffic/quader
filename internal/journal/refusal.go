package journal

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Refusal is why an object below the journal's prefix is not replayed although it could be read (ha-and-helm.md Q-HA-589).
type Refusal string

// The refusals. The first four say that somebody with write access to the bucket put the object there. The last two say that the key
// ring cannot tell, and stop a replay before its first entry ([KeysError]).
const (
	// RefusedUnsigned: the object carries no signature.
	RefusedUnsigned Refusal = "unsigned"
	// RefusedMismatch: the key it names did not sign it.
	RefusedMismatch Refusal = "signature_mismatch"
	// RefusedInstallation: another installation with the same key ring wrote it.
	RefusedInstallation Refusal = "other_installation"
	// RefusedMisplaced: a signed entry under the key of another.
	RefusedMisplaced Refusal = "misplaced"
	// RefusedUnknownKey: the key ring lacks the key it names.
	RefusedUnknownKey Refusal = "unknown_key"
	// RefusedWrongKey: the key ring's key of this ID signed none of the entries that name it: it holds other material than the key they
	// were signed with, or every one of them is forged.
	RefusedWrongKey Refusal = "wrong_key"
)

// ofKey reports whether another key ring could still authenticate the object.
func (r Refusal) ofKey() bool { return r == RefusedUnknownKey || r == RefusedWrongKey }

// RefusedError is an object that is not an entry of this installation as far as the key ring can tell.
type RefusedError struct {
	Refusal Refusal
	// KeyID is the key the object names, empty when it names none.
	KeyID string
}

func (e *RefusedError) Error() string {
	switch e.Refusal {
	case RefusedMismatch:
		return "signature_mismatch: the key " + e.KeyID + " did not sign it"
	case RefusedInstallation:
		return "other_installation: another installation wrote it"
	case RefusedMisplaced:
		return "misplaced: it is a copy of an entry that belongs under another key"
	case RefusedUnknownKey:
		return "unknown_key: the key ring lacks the key " + e.KeyID + " it names"
	case RefusedWrongKey:
		return "wrong_key: the key ring's key " + e.KeyID + " signed none of the entries that name it"
	}
	return "unsigned: it carries no signature"
}

// Unreadable is an object below the journal's prefix that is not replayed: it could not be read or decoded, or it was refused.
type Unreadable struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
	// Refusal is empty for an object that could not be read or decoded.
	Refusal Refusal `json:"refusal,omitempty"`
	KeyID   string  `json:"keyId,omitempty"`
	// EntryFound says that the entry that belongs under the same key was found as well, in another version of the object or on another
	// connection, and is replayed.
	EntryFound bool `json:"entryFound,omitempty"`
}

// Line formats the object as the line a replay prints. The key is quoted: anybody with the runtime credential chooses it.
func (u Unreadable) Line() string {
	switch {
	case u.Refusal == "":
		return fmt.Sprintf("unreadable %q skipped: %s", u.Key, u.Reason)
	case u.EntryFound:
		return fmt.Sprintf("refused %q: %s; the signed entry of this key was found as well and is replayed", u.Key, u.Reason)
	}
	return fmt.Sprintf("refused %q: %s", u.Key, u.Reason)
}

// Refusals counts the refused objects per refusal; nil when there is none.
func Refusals(list []Unreadable) map[Refusal]int {
	var out map[Refusal]int
	for _, u := range list {
		if u.Refusal == "" {
			continue
		}
		if out == nil {
			out = map[Refusal]int{}
		}
		out[u.Refusal]++
	}
	return out
}

// ClosingWarning is the warning about the objects a replay left out, one line, empty when there is none. A replay prints it last, so
// that it is not lost between the lines of the entries.
func ClosingWarning(list []Unreadable) string {
	var forged, lost, noKey, unread int
	kinds := map[Refusal]int{}
	ids := map[string]bool{}
	for _, u := range list {
		switch {
		case u.Refusal == "" && !u.EntryFound:
			unread++
		case u.Refusal == "":
		case u.Refusal.ofKey():
			noKey++
			ids[u.KeyID] = true
		default:
			forged++
			kinds[u.Refusal]++
			if !u.EntryFound {
				lost++
			}
		}
	}
	var out []string
	if forged > 0 {
		s := fmt.Sprintf("%s of the revocation journal not written by this installation (%s), not applied: somebody with write access to the bucket put them there.",
			count(forged, "object"), countsOf(kinds))
		if lost > 0 {
			s += fmt.Sprintf(" For %d no signed entry was found under the same key: if it replaced one, that revocation is not repeated. "+
				"Read the journal with its object versions (--credentials-file, --journal-credentials-file) and compare with the audit trail.", lost)
		}
		out = append(out, s)
	}
	if noKey > 0 {
		out = append(out, fmt.Sprintf("%s left out, because the key ring cannot authenticate them with the key %s (--without-journal-key): the revocations they hold are not repeated.",
			count(noKey, "entry", "entries"), strings.Join(sorted(ids), ", ")))
	}
	if unread > 0 {
		out = append(out, fmt.Sprintf("%s of the revocation journal not readable: a revocation they hold is not repeated.", count(unread, "object")))
	}
	if len(out) == 0 {
		return ""
	}
	return "WARNING: " + strings.Join(out, " ")
}

func count(n int, one string, many ...string) string {
	switch {
	case n == 1:
		return "1 " + one
	case len(many) > 0:
		return strconv.Itoa(n) + " " + many[0]
	}
	return strconv.Itoa(n) + " " + one + "s"
}

// KeyProblem is one key ID the key ring cannot authenticate entries with.
type KeyProblem struct {
	ID string
	// Unknown is a key the ring lacks; else the ring's key of that ID signed none of the entries that name it.
	Unknown bool
	Entries int
	// First is the object key of the first entry that names it.
	First string
}

// KeysError stops a replay before its first entry: objects of the replay window name keys the key ring cannot authenticate them with.
// Without the stop their revocations would be missing from the restored installation although the entries are there (Q-HA-589).
type KeysError struct{ Keys []KeyProblem }

func (e *KeysError) Error() string {
	var what, flags []string
	for _, k := range e.Keys {
		s := fmt.Sprintf("it lacks the key %s, which %s (the first is %q)", k.ID, count(k.Entries, "entry names", "entries name"), k.First)
		if !k.Unknown {
			s = fmt.Sprintf("its key %s did not sign the %s it (the first is %q): the key file holds another key under this ID, or somebody forged them",
				k.ID, count(k.Entries, "entry that names", "entries that name"), k.First)
		}
		what = append(what, s)
		flags = append(flags, "--without-journal-key "+k.ID)
	}
	return "the key ring cannot authenticate every entry of the revocation journal: " + strings.Join(what, "; ") +
		". No entry was replayed. Put the key back into the key ring and run again. Only if it is lost for good: " +
		strings.Join(flags, " ") + " leaves these entries out, and the revocations they hold are not repeated"
}

// NeedKeys returns a [*KeysError] when objects of the list were refused for a key of the key ring that is not in without, else nil.
func NeedKeys(list []Unreadable, without []string) error {
	byID := map[string]*KeyProblem{}
	ids := map[string]bool{}
	for _, u := range list {
		if !u.Refusal.ofKey() || slices.Contains(without, u.KeyID) {
			continue
		}
		p := byID[u.KeyID]
		if p == nil {
			p = &KeyProblem{ID: u.KeyID, Unknown: u.Refusal == RefusedUnknownKey, First: u.Key}
			byID[u.KeyID], ids[u.KeyID] = p, true
		}
		p.Entries++
	}
	if len(byID) == 0 {
		return nil
	}
	e := &KeysError{}
	for _, id := range sorted(ids) {
		e.Keys = append(e.Keys, *byID[id])
	}
	return e
}

func countsOf(kinds map[Refusal]int) string {
	set := map[string]bool{}
	for k := range kinds {
		set[string(k)] = true
	}
	out := sorted(set)
	for i, k := range out {
		out[i] = fmt.Sprintf("%d %s", kinds[Refusal(k)], k)
	}
	return strings.Join(out, ", ")
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// idTolerance is how much older than the replay window the ID of a refused object may be and still count: an ID carries the clock of
// the replica that recorded the change, At the clock of the database.
const idTolerance = time.Hour

// Older reports whether the object under a journal key, relative to the blob prefix, was recorded before the replay window that starts at
// since: it lies under the window's first day, which is listed whole, and its ID carries an earlier time. Such an object concerns no
// replay, and the key that signed it may have left the key ring. Under a later day no entry is that old, so whatever its ID says the
// object is reported. A refused object has no other time to go by. An ID that carries no time is never older.
func Older(key, id string, since time.Time) bool {
	if !strings.HasPrefix(key, DayPrefixes("", since, since)[0]) {
		return false
	}
	t, ok := idTime(id)
	return ok && t.Before(since.Add(-idTolerance))
}

// idTime is the time a UUIDv7 carries, false for another ID.
func idTime(id string) (time.Time, bool) {
	if !IsUUID(id) || id[14] != '7' {
		return time.Time{}, false
	}
	ms, err := strconv.ParseInt(id[:8]+id[9:13], 16, 64)
	return time.UnixMilli(ms).UTC(), err == nil
}
