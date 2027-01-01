package bastionmain

import (
	"context"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Disabling a Bastion (R-BAS-133): a member of the registration's configuration, soft or hard, that every replica learns at its next
// handshake and confirms with its status. The registration's principal and its tokens are not touched, so the Bastion keeps its line
// to the main installation; the main installation refuses its forwards, checks and catalogue reads meanwhile (recognize.go), and a hard
// disable cuts its forwards in flight (inflight.go). The state of a registration is computed here, once, for the API and the command
// line.

// Disable is how and since when a registration is disabled.
type Disable struct {
	Mode iface.DisableMode
	At   time.Time
}

// disableOf reads the columns disabled and disabled_at; nil while the registration works.
func disableOf(mode string, at time.Time) *Disable {
	if mode == "" {
		return nil
	}
	return &Disable{Mode: iface.DisableMode(mode), At: at}
}

// DisabledMode is the way the registration is disabled, empty while it works.
func (r Registration) DisabledMode() iface.DisableMode {
	if r.Disabled == nil {
		return ""
	}
	return r.Disabled.Mode
}

// State is a Bastion's state as the main installation knows it (R-BAS-133, Q-BAS-511).
type State string

// The states.
const (
	// StateConnected: not disabled, and a replica was heard within [FreshContact].
	StateConnected State = "connected"
	// StateNoContact: not disabled, and nothing was ever heard with its token.
	StateNoContact State = "noContact"
	// StateContactLost: not disabled, and no replica was heard within [FreshContact].
	StateContactLost State = "contactLost"
	// StateDisabling: disabled, and a replica that is not an earlier one has not confirmed it yet within [ConfirmWithin], or the
	// confirming replicas still run requests (a soft disable's downloads).
	StateDisabling State = "disabling"
	// StateDisabled: disabled, and every replica that is not an earlier one confirms it and runs nothing.
	StateDisabled State = "disabled"
	// StateDisableUnconfirmed: disabled, and [ConfirmWithin] after the disable a replica that is not an earlier one has not confirmed it;
	// at once when no replica was heard within [FreshContact] before the disable, or ever.
	StateDisableUnconfirmed State = "disableUnconfirmed"
)

// FreshContact is how recently a replica must have been heard for its Bastion to count as connected: five minutes, the freshness of
// a contact on the card (R-UI-240).
const FreshContact = 5 * time.Minute

// ConfirmWithin is how long after a disable the main installation waits for the replicas' confirmation: three polls of the feed and a
// flush of the status beyond the expected 4 seconds.
const ConfirmWithin = 15 * time.Second

// Presence says what a stored replica is now (R-BAS-133, Q-BAS-78240): the main installation decides it, once, from what it heard, and
// the card only shows the word.
type Presence string

// The presences.
const (
	// PresenceRunning: heard within [FreshContact], and it has not said goodbye.
	PresenceRunning Presence = "running"
	// PresenceSilent: not heard within [FreshContact], and nothing says that it stopped or that another replica took its place.
	PresenceSilent Presence = "silent"
	// PresenceEarlier: it said goodbye, or another replica took its place.
	PresenceEarlier Presence = "earlier"
	// PresenceUnlisted: its last contact came from an address outside the networks the registration lists, so it counts as no replica
	// (Q-BAS-152060).
	PresenceUnlisted Presence = "unlisted"
)

// replicaFacts are what the main installation holds of one replica: its contact's times and its last status, nil without one.
type replicaFacts struct {
	replica, baseURL string
	// heard is its last contact (a handshake) or its last status (every second while it reports), whichever is later.
	heard                    time.Time
	first, left, confirmedAt *time.Time
	status                   *ReplicaState
}

// unlisted are the names whose last contact came from an address outside the networks the registration lists, none while it lists none
// (Q-BAS-152060): each is shown with [PresenceUnlisted], and none of them, its status included, is a replica of the registration
// ([factsOf]).
func unlisted(r Registration) map[string]bool {
	out := map[string]bool{}
	if len(r.Egress) == 0 {
		return out
	}
	for _, c := range r.Contacts {
		if a, err := netip.ParseAddr(c.ClientAddress); err != nil || !InEgress(a, r.Egress) {
			out[c.Replica] = true
		}
	}
	return out
}

// factsOf are the replicas of a registration, known by their contact or their status, by name: every judgement of it reads them here,
// so none counts a contact from outside the networks it lists ([unlisted]).
func factsOf(r Registration) []replicaFacts {
	outside := unlisted(r)
	by := map[string]*replicaFacts{}
	of := func(replica string) *replicaFacts {
		f := by[replica]
		if f == nil {
			f = &replicaFacts{replica: replica}
			by[replica] = f
		}
		return f
	}
	for _, c := range r.Contacts {
		if outside[c.Replica] {
			continue
		}
		f := of(c.Replica)
		f.baseURL, f.heard, f.first, f.left, f.confirmedAt = c.BaseURL, c.ContactAt, c.FirstContactAt, c.LeftAt, c.DisableConfirmedAt
	}
	for i := range r.Status {
		st := &r.Status[i]
		if outside[st.Replica] {
			continue
		}
		f := of(st.Replica)
		if f.status = st; st.ReportedAt.After(f.heard) {
			f.heard = st.ReportedAt
		}
	}
	out := make([]replicaFacts, 0, len(by))
	for _, f := range by {
		out = append(out, *f)
	}
	slices.SortFunc(out, func(a, b replicaFacts) int { return strings.Compare(a.replica, b.replica) })
	return out
}

// Presences says of every stored replica of a registration what it is at now, by its name (Q-BAS-78240). One whose contact came from
// outside the networks the registration lists is unlisted, whatever else holds of it (Q-BAS-152060). A deployment is the replicas
// of one base URL. The first rule that fits decides: a replica that said goodbye is an earlier one; one heard within [FreshContact]
// runs; one of a deployment that runs its full number is an earlier one; so is one that has a successor by the balance ([successors]);
// any other is silent, whatever its age. While the registration is disabled the balance releases no replica that owes the confirmation of
// the disable in force (Q-BAS-78241): an arrival alone does not show that it stopped. The word is never stored, so it corrects itself when
// the counts change.
func Presences(r Registration, now time.Time) map[string]Presence {
	out := presencesOf(factsOf(r), r.Disabled, now)
	for replica := range unlisted(r) {
		out[replica] = PresenceUnlisted
	}
	return out
}

func presencesOf(replicas []replicaFacts, disable *Disable, now time.Time) map[string]Presence {
	out := make(map[string]Presence, len(replicas))
	deployments := map[string][]replicaFacts{}
	for _, f := range replicas {
		deployments[f.baseURL] = append(deployments[f.baseURL], f)
	}
	for _, all := range deployments {
		running, wanted := 0, 0
		var open []replicaFacts
		for _, f := range all {
			switch {
			case f.left != nil:
				out[f.replica] = PresenceEarlier
			case now.Sub(f.heard) <= FreshContact:
				out[f.replica] = PresenceRunning
				running++
				if f.status != nil {
					wanted = max(wanted, f.status.Status.SharedState.Replicas)
				}
			default:
				open = append(open, f)
			}
		}
		full := running > 0 && wanted > 0 && running >= wanted
		replaced := successors(all, open, disable)
		for _, f := range open {
			out[f.replica] = PresenceSilent
			if full || replaced[f.replica] {
				out[f.replica] = PresenceEarlier
			}
		}
	}
	return out
}

// successors are the replicas among open, those of a deployment neither running nor gone with a goodbye, that another replica of it
// replaced: more replicas made their first contact after it was last heard than said goodbye after it was last heard. The candidates
// are taken from the latest heard to the earliest, and each one that has a successor takes one arrival off the balance for the ones
// after it. A first contact that is not known is no arrival. Under a disable a replica that does not confirm it is passed over: it has no
// successor and takes no arrival.
func successors(all, open []replicaFacts, disable *Disable) map[string]bool {
	out := map[string]bool{}
	candidates := slices.Clone(open)
	slices.SortStableFunc(candidates, func(a, b replicaFacts) int { return b.heard.Compare(a.heard) })
	for _, c := range candidates {
		if disable != nil && !c.confirms(*disable) {
			continue
		}
		balance := -len(out)
		for _, f := range all {
			if f.first != nil && f.first.After(c.heard) {
				balance++
			}
			if f.left != nil && f.left.After(c.heard) {
				balance--
			}
		}
		if balance > 0 {
			out[c.replica] = true
		}
	}
	return out
}

// ConfigurationGrace is how long after a change of a registration its replicas may still apply the configuration before it: a lost
// announcement is read again after [SnapshotReload], a replica asks again within the longest handshake interval, and a minute is
// left for one that failed.
const ConfigurationGrace = SnapshotReload + config.BastionMaxHandshakeInterval + time.Minute

// Behind are the running replicas that apply an older configuration than the registration's (R-BAS-133, Q-BAS-78260): their last status
// names a lower revision and came [ConfigurationGrace] or more after the revision was raised. The time the status came decides, so a
// slow report is not taken for an old configuration. Of a silent or an earlier replica its silence is what is said.
func Behind(r Registration, presences map[string]Presence) map[string]bool {
	out := map[string]bool{}
	for _, st := range r.Status {
		if presences[st.Replica] != PresenceRunning || st.Status.Configuration.Revision >= r.Revision {
			continue
		}
		if r.RevisionAt == nil || !st.ReportedAt.Before(r.RevisionAt.Add(ConfigurationGrace)) {
			out[st.Replica] = true
		}
	}
	return out
}

// SettledAfter is how long after the last first contact or goodbye of a deployment too few replicas are said of it: within it a
// rollout, a restart or a start may still be under way.
const SettledAfter = 10 * time.Minute

// Shortfall is a deployment of a registration that runs fewer replicas than it should: Minimum is the most a running replica of it
// reports as bastion.min_replicas, and Fixed says that the deployment is not scaled, so Minimum is the number it should run.
type Shortfall struct {
	BaseURL          string
	Running, Minimum int
	Fixed            bool
}

// BelowMinimum are the deployments that run fewer replicas than their minimum (R-BAS-133, Q-BAS-78270), by base URL. A silent replica
// counts as one that is there, because it has its own warning, and within [SettledAfter] of a replica's first contact or goodbye
// nothing is said. A deployment without a running replica reports no minimum, so nothing is said of it either.
func BelowMinimum(r Registration, now time.Time) []Shortfall {
	replicas := factsOf(r)
	presences := presencesOf(replicas, r.Disabled, now)
	type deployment struct {
		Shortfall
		silent int
		moved  bool
	}
	by := map[string]*deployment{}
	for _, f := range replicas {
		d := by[f.baseURL]
		if d == nil {
			d = &deployment{Shortfall: Shortfall{BaseURL: f.baseURL}}
			by[f.baseURL] = d
		}
		for _, t := range []*time.Time{f.first, f.left} {
			d.moved = d.moved || t != nil && now.Sub(*t) < SettledAfter
		}
		switch presences[f.replica] {
		case PresenceSilent:
			d.silent++
		case PresenceRunning:
			d.Running++
			if f.status == nil || f.status.Status.SharedState.MinReplicas == nil {
				continue
			}
			if s := f.status.Status.SharedState; *s.MinReplicas > d.Minimum {
				d.Minimum, d.Fixed = *s.MinReplicas, *s.MinReplicas == s.Replicas
			}
		}
	}
	out := []Shortfall{}
	for _, url := range slices.Sorted(maps.Keys(by)) {
		if d := by[url]; !d.moved && d.Running > 0 && d.Running+d.silent < d.Minimum {
			out = append(out, d.Shortfall)
		}
	}
	return out
}

// Excess is a deployment of a registration whose replicas count their limits alone and are more than the number they divide them by, so
// that together they admit more than set (R-BAS-137, Q-BAS-115930).
type Excess struct {
	BaseURL            string
	Running, DividedBy int
}

// OverNumber is the deployment that runs more replicas than its limits are divided by, by the largest number a running one of them
// reports; of several the one that exceeds most, nil for none. Nothing is said of a deployment with a running replica that shares its
// state or reports none, nor within [SettledAfter] of a running replica's first contact, as while a rollout adds one. A first contact
// that is not known is long ago, and a silent or an earlier replica is not counted.
func OverNumber(r Registration, now time.Time) *Excess {
	replicas := factsOf(r)
	presences := presencesOf(replicas, r.Disabled, now)
	by, unsaid := map[string]*Excess{}, map[string]bool{}
	for _, f := range replicas {
		if presences[f.replica] != PresenceRunning {
			continue
		}
		if f.status == nil || f.status.Status.SharedState.State == iface.SharingShared || f.first != nil && now.Sub(*f.first) < SettledAfter {
			unsaid[f.baseURL] = true
			continue
		}
		e := by[f.baseURL]
		if e == nil {
			e = &Excess{BaseURL: f.baseURL}
			by[f.baseURL] = e
		}
		e.Running++
		e.DividedBy = max(e.DividedBy, f.status.Status.SharedState.Replicas)
	}
	var most *Excess
	for _, url := range slices.Sorted(maps.Keys(by)) {
		e := by[url]
		if unsaid[url] || e.DividedBy < 1 || e.Running <= e.DividedBy {
			continue
		}
		if most == nil || e.Running*most.DividedBy > most.Running*e.DividedBy {
			most = e
		}
	}
	return most
}

// Earlier are the earlier replicas of a registration ([PresenceEarlier]): how many, and when the first and the last of them was heard.
type Earlier struct {
	Count    int
	From, To time.Time
}

// EarlierOf sums up the earlier replicas; nil for none.
func EarlierOf(r Registration, presences map[string]Presence) *Earlier {
	var out *Earlier
	for _, f := range factsOf(r) {
		if presences[f.replica] != PresenceEarlier {
			continue
		}
		if out == nil {
			out = &Earlier{From: f.heard, To: f.heard}
		}
		out.Count++
		if f.heard.Before(out.From) {
			out.From = f.heard
		}
		if f.heard.After(out.To) {
			out.To = f.heard
		}
	}
	return out
}

// ShownEarlier is how many earlier replicas a registration's document lists: the newest, beside every running and silent one.
const ShownEarlier = 20

// ShownContacts are the contacts a registration's document lists, in their order: every running and silent replica's, those from
// outside the networks it lists, and those of the [ShownEarlier] earlier replicas heard last.
func ShownContacts(r Registration, presences map[string]Presence) []Contact {
	var earlier []replicaFacts
	for _, f := range factsOf(r) {
		if presences[f.replica] == PresenceEarlier {
			earlier = append(earlier, f)
		}
	}
	slices.SortStableFunc(earlier, func(a, b replicaFacts) int { return b.heard.Compare(a.heard) })
	hidden := map[string]bool{}
	for _, f := range earlier[min(len(earlier), ShownEarlier):] {
		hidden[f.replica] = true
	}
	return slices.DeleteFunc(slices.Clone(r.Contacts), func(c Contact) bool { return hidden[c.Replica] })
}

// confirms reports whether a replica confirms the disable d: its status since the disable names d's way or, once no status since then
// is stored any more, it confirmed after the disable (Contact.DisableConfirmedAt). A status since the disable that names no way or
// another one confirms nothing.
func (f replicaFacts) confirms(d Disable) bool {
	if f.status != nil && f.status.ReportedAt.After(d.At) {
		op := f.status.Status.Operation
		return op.Disabled != nil && *op.Disabled == d.Mode
	}
	return f.confirmedAt != nil && f.confirmedAt.After(d.At)
}

// StateOf is the state of a registration at now and the requests the replicas that confirm its disable still run (R-BAS-133). While it
// is disabled every replica that is not an earlier one ([Presences]) must confirm the disable, whether it was last heard before or after
// it: only a confirmation, a goodbye or the deployment's full number ends "not confirmed", never age and never a replica that arrives
// (Q-BAS-78241). A contact from outside the networks the registration lists is no replica: with such contacts alone the contact is lost
// (Q-BAS-152060).
func StateOf(r Registration, now time.Time) (State, int64) {
	replicas := factsOf(r)
	latest := time.Time{}
	for _, f := range replicas {
		if f.heard.After(latest) {
			latest = f.heard
		}
	}
	if r.Disabled == nil {
		switch {
		case len(r.Contacts) == 0 && len(r.Status) == 0:
			return StateNoContact, 0
		case now.Sub(latest) <= FreshContact:
			return StateConnected, 0
		}
		return StateContactLost, 0
	}
	d := *r.Disabled
	if len(replicas) == 0 {
		return StateDisableUnconfirmed, 0
	}
	presences := presencesOf(replicas, r.Disabled, now)
	unconfirmed := false
	var running int64
	for _, f := range replicas {
		switch {
		case presences[f.replica] == PresenceEarlier:
		case !f.confirms(d):
			unconfirmed = true
		case f.status != nil && f.status.ReportedAt.After(d.At):
			running += f.status.Status.Operation.Running
		}
	}
	switch {
	case unconfirmed && (now.Sub(d.At) >= ConfirmWithin || d.At.Sub(latest) > FreshContact):
		// At once where no replica was heard within FreshContact before the disable: nothing will confirm it.
		return StateDisableUnconfirmed, running
	case unconfirmed || running > 0:
		return StateDisabling, running
	}
	return StateDisabled, 0
}

// setDisable disables the registration subject soft or hard, or enables it with the empty way, inside the update's transaction
// (R-BAS-133): the member and its time, the change area of the configuration, so every replica's snapshot refuses or admits the
// Bastion's work within its bound, and bastion.disabled with the way and the journal entry, or bastion.enabled. Both map to the feed's
// settings, so every Bastion handshakes again within one poll and applies it. A way already set writes nothing.
func (r *Registrations) setDisable(ctx context.Context, tx meta.Tx, c principal.Caller, subject audit.Subject, mode iface.DisableMode) error {
	changed, err := principal.Queries(tx).BastionSetDisabled(ctx, q.BastionSetDisabledParams{ID: subject.ID, Disabled: string(mode)})
	if err != nil || len(changed) == 0 {
		return err
	}
	if err := r.notifyArea(tx, cluster.AreaBastionConfiguration, subject.ID); err != nil {
		return err
	}
	ev := audit.Event{
		Type: audit.EventBastionEnabled, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: subject, Details: mustJSON(map[string]any{}),
	}
	if mode != "" {
		ev.Type, ev.Journal = audit.EventBastionDisabled, registrationEntry(subject.ID, subject.Name, mode)
		ev.Details = mustJSON(map[string]any{"mode": string(mode)})
	}
	return r.o.Recorder.RecordTx(ctx, tx, ev)
}

// The replay of a disable or a deletion (R-BAS-133, R-HA-054, Q-BAS-145): a restore to t brings a registration back as it was at t, and
// the replay disables it again in the entry's way when it was disabled or deleted after t, never more lightly than it is, so a restore
// never hands a Bastion more than the administrator last allowed. An entry without a way (written before the way existed) is hard. Its
// tokens are not touched here: a deletion's token.revoked entries revoke them. It writes no audit event (Q-AUTHZ-232); every replica's
// snapshot follows the change area.
func init() {
	journal.Register(journal.Handler{Domain: "bastion", Events: []string{audit.EventBastionDisabled, audit.EventBastionDeleted}, Apply: replayDisable})
}

func replayDisable(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e struct {
		PrincipalID string `json:"principalId"`
		Mode        string `json:"mode"`
	}
	if !o.Into(&e) || !journal.IsUUID(e.PrincipalID) {
		return o.Malformed("principalId is not an ID"), nil
	}
	mode := iface.DisableMode(e.Mode)
	switch {
	case o.Event == audit.EventBastionDeleted || e.Mode == "":
		mode = iface.DisableHard
	case !mode.Valid():
		return o.Malformed("mode is neither soft nor hard"), nil
	}
	qs := principal.Queries(tx)
	rows, err := qs.IdentityPrincipalByID(ctx, e.PrincipalID)
	if err != nil {
		return journal.Result{}, err
	}
	if len(rows) == 0 || rows[0].Kind != string(principal.KindBastion) {
		return o.Result(journal.SubjectUnknown, e.PrincipalID), nil
	}
	name := rows[0].Name
	changed, err := qs.BastionReplayDisable(ctx, q.BastionReplayDisableParams{ID: e.PrincipalID, Disabled: string(mode)})
	if err != nil {
		return journal.Result{}, err
	}
	if len(changed) == 0 {
		return o.Result(journal.AlreadyInEffect, name), nil
	}
	if err := env.Notify(tx, cluster.AreaBastionConfiguration, 1, map[string]string{"bastion": e.PrincipalID}); err != nil {
		return journal.Result{}, err
	}
	return o.Result(journal.Applied, name), nil
}
