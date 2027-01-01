package repository

import (
	"encoding/json"
	"slices"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// The replay of the parts settingsTightened and upstreamKeysRemoved of repository.narrowed (R-REPO-061, Q-REPO-61150, Q-REPO-61180).

// maxEntryCredentials is more than the credentials of one remote: its password, its header secrets and the keys of its sources.
const maxEntryCredentials = 200

// checkSettingsParts reads the two parts as an update writes them; it returns why an entry is malformed.
func checkSettingsParts(e narrowedEntry) string {
	if len(e.UpstreamKeysRemoved) > maxEntryKeys {
		return "a list of keys is longer than a remote can hold"
	}
	if !allOf(e.UpstreamKeysRemoved, validKeyID) {
		return "an upstream key is not named by its fingerprint"
	}
	if e.SettingsTightened == nil {
		return ""
	}
	rules := settingRules()
	for pointer, value := range e.SettingsTightened.Values {
		i := slices.IndexFunc(rules, func(r settingRule) bool { return r.pointer == pointer })
		if i < 0 {
			return "a tightened setting is not one an update journals"
		}
		if _, ok := rules[i].read(value); !ok {
			return "the value of a tightened setting does not read"
		}
	}
	if len(e.SettingsTightened.Credentials) > maxEntryCredentials {
		return "more credentials than a remote can hold"
	}
	return ""
}

func allOf[T any](list []T, ok func(T) bool) bool {
	return !slices.ContainsFunc(list, func(v T) bool { return !ok(v) })
}

// lastSettings holds, for a setting of a repository, the last entry of the replay that names it and the value it carries, more than one
// where signed copies of that entry differ (Q-REPO-61150).
type (
	lastSettings map[settingOf]lastSetting
	settingOf    struct {
		repository int64
		pointer    string
	}
	lastSetting struct {
		entry  journal.Object // its time and ID alone
		values []json.RawMessage
	}
)

// surveySettings is the handler's look over the replay's entries before the first is applied (journal.Handler.Survey). An entry the
// replay may refuse for what it reads in it decides for no other.
func surveySettings(entries []journal.Object) any {
	all := lastSettings{}
	for _, o := range entries {
		if o.Event != EventNarrowed {
			continue
		}
		e, id, why := readNarrowed(o)
		if why != "" || e.SettingsTightened == nil || !patternsRead(e) {
			continue
		}
		for pointer, value := range e.SettingsTightened.Values {
			last := all[settingOf{id, pointer}]
			if last.entry.ID != o.ID {
				last.values = nil
			}
			last.entry = journal.Object{ID: o.ID, At: o.At}
			last.values = append(last.values, value)
			all[settingOf{id, pointer}] = last
		}
	}
	return all
}

// patternsRead reports whether every format takes the entry's patterns (replayer.checkPatterns asks the repository's, which the survey does
// not know). A pin-rule pattern has the name rule of its format to pass, so an entry with one is in doubt; an update of a remote writes none.
func patternsRead(e narrowedEntry) bool {
	for _, subject := range []PatternSubject{SubjectName, SubjectPath} {
		for _, p := range slices.Concat(e.Include, e.ExcludeAdded) {
			if _, err := CompilePattern(subject, p); err != nil {
				return false
			}
		}
	}
	return len(e.PinsAdded) == 0 && len(e.PinMembersRemoved) == 0
}

// lastOf returns the values a restored setting is compared with and the ID of the entry that set them: those of the last entry that names
// it. An entry after that one, which the survey left out and the replay applies all the same, is the last itself, and without a survey
// every entry is.
func (r *replayer) lastOf(pointer string, own json.RawMessage) (values []json.RawMessage, id string) {
	all, _ := r.env.Survey.(lastSettings)
	last, ok := all[settingOf{r.id, pointer}]
	if !ok || last.entry.Less(r.o) {
		return []json.RawMessage{own}, r.o.ID
	}
	return last.values, last.entry.ID
}

// settingTightened compares one restored setting. The last entry reports what closing would not take back, so there is one note for it.
func (r *replayer) settingTightened(rule settingRule, own json.RawMessage) {
	values, last := r.lastOf(rule.pointer, own)
	closes := func(v json.RawMessage) bool { return rule.tightened(r.doc, v) && rule.closesAt(r.doc, v) }
	switch {
	case slices.ContainsFunc(values, closes):
		r.suspend(partSettingsTightened)
		if last != r.o.ID {
			if r.setBy == nil {
				r.setBy = map[string]string{}
			}
			r.setBy[rule.pointer] = last
		}
	case last == r.o.ID && rule.tightened(r.doc, own):
		r.notes = append(r.notes, rule.note(r.subject, own))
	}
}

// settingsTightened replays the part settingsTightened: where a restored setting is looser than the one the update wrote, or a restored
// credential is older than the write that replaced or removed it, the repository is disabled. Every entry that names a setting compares it
// with the value of the last one: after that the setting was only loosened, or not changed (Q-REPO-61150). So the comparison is made also
// where the replay refuses or rolls back the last entry. A setting that closing would not take back is reported in the entry's note
// instead, and the repository stays open (Q-REPO-8300). The entry names the settings and their values, and the result the later entry that
// set one, so an administrator sets them again and enables it. Nothing is written into the settings themselves: a URL, a credential or a
// host list of another day may not fit the rest of the restored section.
func (r *replayer) settingsTightened(t *tightenedSettings) error {
	if t.empty() {
		return nil
	}
	for _, rule := range settingRules() {
		if own, ok := t.Values[rule.pointer]; ok {
			r.settingTightened(rule, own)
		}
	}
	if len(t.Credentials) == 0 {
		return nil
	}
	rows, err := r.qs.RepositorySecretTimes(r.ctx, r.id)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if written, ok := t.Credentials[row.Field]; ok && row.UpdatedUs < written.UnixMicro() {
			r.suspend(partSettingsTightened)
			return nil
		}
	}
	return nil
}

// upstreamKeysRemoved is step 8: the keys an update took out of a remote's upstream keys are taken out of the restored document again, and
// the format's hook drops what they had verified (R-DEB-020, R-DEB-032). Keys the entry does not name stay. A remote whose restored keys
// verify less without them (keysWeakened) is disabled, and so is one whose keys do not read.
func (r *replayer) upstreamKeysRemoved(remove []string) error {
	settings := upstreamKeySettings(r.format)
	if len(remove) == 0 || len(settings) == 0 || r.class != Remote {
		return nil
	}
	member := objectMembers(r.doc[r.format])
	if member == nil {
		member = map[string]json.RawMessage{}
	}
	before, left := make([]int, len(settings)), make([]int, len(settings))
	changed, packageKeys := false, keyTextOf(member, upstreamKeysMember)
	for i, k := range settings {
		text := keyTextOf(member, k.member)
		if text == "" {
			continue
		}
		set, err := k.read(text)
		if err != nil {
			// Keys that do not read verify nothing.
			r.suspend(partUpstreamKeysRemoved)
			continue
		}
		places := make([]int, 0, len(set.ids))
		for p, id := range set.ids {
			if !slices.Contains(remove, id) {
				places = append(places, p)
			}
		}
		before[i], left[i] = len(set.ids), len(places)
		if len(places) < len(set.ids) {
			k.write(member, set, places)
			changed = true
		}
	}
	if changed {
		r.setMember(r.format, member)
		r.applied(partUpstreamKeysRemoved)
		if err := r.recheckSignatures(packageKeys, keyTextOf(member, upstreamKeysMember)); err != nil {
			return err
		}
	}
	// Debian's releases stay marked by the key that verified them, also where the restored document no longer names it; what the other
	// formats keep follows the document.
	if changed || r.format == debFormat {
		if err := runKeysRemovedHooks(r.ctx, r.tx, CreatedRepo{ID: r.id, Name: r.name, Format: r.format}, remove); err != nil {
			return err
		}
	}
	return r.closeWeakened(keysWeakened(r.format, before, left))
}

// recheckSignatures has the signatures the remote attaches checked again where the replay changed the keys their check reads, as an update
// of them does (signatures.md R-SIG-006). The next run of the task signature-verify takes them.
func (r *replayer) recheckSignatures(before, after string) error {
	if before == after {
		return nil
	}
	_, err := r.qs.SignatureRecheckUpstreamKeys(r.ctx, q.SignatureRecheckUpstreamKeysParams{RepoID: r.id, Emptied: after == ""})
	return err
}

// write puts the keys at the given places of the set into the member, or takes the setting out with what needs it when none stays.
func (k upstreamKeySetting) write(member map[string]json.RawMessage, set upstreamKeySet, places []int) {
	if len(places) == 0 {
		delete(member, k.member)
		if k.format != hexFormat { // Hex has two key settings and none that needs one
			delete(member, debKeyList)
			delete(member, acceptExpiredMember)
			delete(member, acceptPassedMember)
		}
		return
	}
	text, list := set.keep(places)
	member[k.member], _ = json.Marshal(text) // a string always marshals
	if list != nil {
		member[debKeyList] = list
	}
}

// keysWeakened reports whether a remote verifies its upstream less strictly with the keys left than with those before, counted per key
// setting of the format: without a key a remote takes what its upstream sends, and a Hex remote asks for two of several root keys but for
// one of one, and for the public key once no root key is left.
func keysWeakened(format string, before, left []int) bool {
	if format == hexFormat && before[0] > 0 {
		return left[0] < min(2, before[0])
	}
	total := 0
	for _, n := range left {
		total += n
	}
	return total == 0
}

// closeWeakened disables a remote whose keys were weakened. A repository of the project upstream has its keys from the catalog, which
// `quader migrate` writes before a replica serves: it is disabled only where a mirror or a Debian virtual repository needs its keys.
func (r *replayer) closeWeakened(weakened bool) error {
	if !weakened {
		return nil
	}
	if wellknown.IsProject(r.name.Project) && remoteMode(&Document{Settings: Settings{Remote: r.doc["remote"]}}) != ModeMirror {
		refs, err := r.qs.ListReferencingVirtuals(r.ctx, r.id)
		if err != nil {
			return err
		}
		if r.format != debFormat || len(debSigners(refs)) == 0 {
			return nil
		}
	}
	r.suspend(partUpstreamKeysRemoved)
	return nil
}
