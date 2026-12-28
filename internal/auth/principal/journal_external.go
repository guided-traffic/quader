package principal

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A person who becomes external by joining a group, or because a group they are in marks its members (R-AUTH-044), reads less from then
// on. A restore to a point before brings back an internal person: the membership is not replayed, because a membership grants what the
// group grants. The journal entry therefore names these people, and the replay sets the person's own external flag, which grants nothing
// (Q-AUTH-27980).

const (
	// maxMarkedMembers is the most memberships the entry of a switch turned on names, who joined last first: 39 bytes each keep the
	// entry below audit.MaxDocument.
	maxMarkedMembers = 20000
	// maxEntryMembers bounds the lists of memberships a reader accepts: more than an entry of audit.MaxDocument bytes holds.
	maxEntryMembers = 30000
	// maxNamedPeople is the most people the line of a replayed entry names.
	maxNamedPeople = 20
)

// membershipSource is what group_membership.source holds. Another string would fail the statement that carries it, and a failing
// statement stops the replay.
var membershipSource = regexp.MustCompile(`^(manual|auto|scim|oidc:[a-z0-9][a-z0-9-]{0,31})$`)

// groupExternalEntry is the journal entry of group.external_changed: the group by ID, its name for display, the switch before and
// after, and, when it was turned on, the group's users by the source of their membership.
type groupExternalEntry struct {
	PrincipalID string              `json:"principalId"`
	Name        string              `json:"name"`
	Before      bool                `json:"before"`
	After       bool                `json:"after"`
	Members     map[string][]string `json:"members,omitempty"`
}

// membership is one membership a journal entry names.
type membership struct {
	GroupID  string `json:"group_id"`
	MemberID string `json:"member_id"`
	Source   string `json:"source"`
}

// valid reports whether the IDs are IDs and the source is one a membership has.
func (m membership) valid() bool {
	return journal.IsUUID(m.GroupID) && journal.IsUUID(m.MemberID) && membershipSource.MatchString(m.Source)
}

// membershipsBySource reads a group's member IDs by source; ok is false for one that is no membership and for too many.
func membershipsBySource(groupID string, bySource map[string][]string) (out []membership, ok bool) {
	for source, members := range bySource {
		if len(out)+len(members) > maxEntryMembers {
			return nil, false
		}
		for _, id := range members {
			m := membership{GroupID: groupID, MemberID: id, Source: source}
			if !m.valid() {
				return nil, false
			}
			out = append(out, m)
		}
	}
	return out, true
}

// markJoined sets the external flag of the user of each membership, unless the restored database holds that membership in a group that
// marks its members: that user is external through the group. It returns who it marked and whether the database knows any of them.
func markJoined(ctx context.Context, tx meta.Tx, env journal.Env, joined []membership) (marked []string, known bool, err error) {
	if len(joined) == 0 {
		return nil, false, nil
	}
	qs := Queries(tx)
	rows, err := qs.IdentityMarkJoinedExternal(ctx, string(details(joined)))
	if err != nil {
		return nil, false, err
	}
	if len(rows) == 0 {
		ids := make([]string, len(joined))
		for i, j := range joined {
			ids[i] = j.MemberID
		}
		n, err := qs.IdentityCountUsersOf(ctx, ids)
		return nil, n > 0, err
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
		marked = append(marked, r.Name)
	}
	return marked, true, NotifyPrincipals(env, tx, ChangePrincipal, ids...)
}

// joinedResult is the outcome of an entry whose first part came to r and whose joins markJoined replayed: a marked user makes it applied
// and is named behind lead, or in its place when lead is empty; a known one makes an unknown subject an entry in effect.
func joinedResult(r journal.Result, lead string, marked []string, known bool) journal.Result {
	switch {
	case len(marked) > 0 && lead == "":
		r.Outcome, r.Subject = journal.Applied, marked[0]+" (external by their own flag)"
	case len(marked) > 0:
		r.Outcome, r.Subject = journal.Applied, fmt.Sprintf("%s (%s)", lead, ownFlagNote(marked))
	case known && r.Outcome == journal.SubjectUnknown:
		r.Outcome = journal.AlreadyInEffect
	}
	return r
}

// ownFlagNote names who the replay marked external themselves, at most maxNamedPeople of them.
func ownFlagNote(names []string) string {
	more := ""
	if n := len(names) - maxNamedPeople; n > 0 {
		names, more = names[:maxNamedPeople], fmt.Sprintf(" and %d more", n)
	}
	return "external by their own flag: " + strings.Join(names, ", ") + more
}

// groupLabel is the name the restored database gives a group, or its ID.
func groupLabel(ctx context.Context, qs *q.Queries, id string) (string, error) {
	g, found, err := principalOf(ctx, qs, id, KindGroup)
	if err != nil || !found {
		return id, err
	}
	return g.Name, nil
}

// replayGroupExternal replays group.external_changed (R-AUTH-044, R-AUTH-041). Turning the switch on narrows what every member
// reads, so an entry whose after-value is true turns it on again and marks the users it names whose membership the restored database
// does not hold; turning it off widens and is never replayed. The members' status lives in the principal cache, so the group change
// flushes it on every replica.
func replayGroupExternal(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e struct {
		PrincipalID string              `json:"principalId"`
		After       *bool               `json:"after"`
		Members     map[string][]string `json:"members"`
	}
	if !o.Into(&e) || !journal.IsUUID(e.PrincipalID) || e.After == nil {
		return o.Malformed("principalId or after is missing"), nil
	}
	joined, ok := membershipsBySource(e.PrincipalID, e.Members)
	if !ok {
		return o.Malformed("a member is not an ID with a source"), nil
	}
	r, err := replayGroupSwitch(ctx, tx, env, o, e.PrincipalID, *e.After)
	if err != nil || !*e.After {
		return r, err
	}
	marked, known, err := markJoined(ctx, tx, env, joined)
	if err != nil {
		return journal.Result{}, err
	}
	return joinedResult(r, r.Subject, marked, known), nil
}

// replayGroupSwitch is the group's part of group.external_changed.
func replayGroupSwitch(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object, id string, after bool) (journal.Result, error) { //nolint:revive // the flag is the entry's
	qs := Queries(tx)
	g, found, err := principalOf(ctx, qs, id, KindGroup)
	if err != nil {
		return journal.Result{}, err
	}
	if !found {
		return o.Result(journal.SubjectUnknown, id), nil
	}
	if !after {
		return o.Result(journal.Skipped, g.Name), nil // turning the switch off widens
	}
	locked, err := qs.IdentityLockGroup(ctx, g.ID)
	switch {
	case err != nil:
		return journal.Result{}, err
	case len(locked) == 0:
		return o.Result(journal.SubjectUnknown, g.Name), nil
	case locked[0].MembersExternal:
		return o.Result(journal.AlreadyInEffect, g.Name), nil
	}
	if err := qs.IdentityUpdateGroup(ctx, q.IdentityUpdateGroupParams{ID: g.ID, SetMembersExternal: true, MembersExternal: true}); err != nil {
		return journal.Result{}, err
	}
	return o.Result(journal.Applied, g.Name), NotifyPrincipals(env, tx, ChangeGroup, g.ID)
}

// replayGroupMembers replays group.members.changed: the removed memberships, then the users the group made external.
func replayGroupMembers(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	var e struct {
		GroupID string `json:"groupId"`
		Removed []struct {
			MemberID string `json:"memberId"`
			Source   string `json:"source"`
		} `json:"removed"`
		ExternalAdded map[string][]string `json:"externalAdded"`
	}
	if !o.Into(&e) || !journal.IsUUID(e.GroupID) || len(e.Removed) > maxEntryMembers {
		return o.Malformed("groupId is not an ID"), nil
	}
	removed := make([]membership, 0, len(e.Removed))
	for _, r := range e.Removed {
		m := membership{GroupID: e.GroupID, MemberID: r.MemberID, Source: r.Source}
		if !m.valid() {
			return o.Malformed("a removed member is not an ID with a source"), nil
		}
		removed = append(removed, m)
	}
	joined, ok := membershipsBySource(e.GroupID, e.ExternalAdded)
	if !ok {
		return o.Malformed("an added member is not an ID with a source"), nil
	}
	return replayMemberships(ctx, tx, env, o, e.GroupID, removed, joined)
}

// replayUserGroups replays user.groups.synced: the removed memberships, then the user's own flag for the joined groups that mark their
// members external.
func replayUserGroups(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	type ref struct {
		GroupID string `json:"groupId"`
		Source  string `json:"source"`
	}
	var e struct {
		UserID        string `json:"userId"`
		Removed       []ref  `json:"removed"`
		ExternalAdded []ref  `json:"externalAdded"`
	}
	if !o.Into(&e) || !journal.IsUUID(e.UserID) || len(e.Removed) > maxEntryMembers || len(e.ExternalAdded) > maxEntryMembers {
		return o.Malformed("userId is not an ID"), nil
	}
	of := func(refs []ref) ([]membership, bool) {
		out := make([]membership, 0, len(refs))
		for _, r := range refs {
			m := membership{GroupID: r.GroupID, MemberID: e.UserID, Source: r.Source}
			if !m.valid() {
				return nil, false
			}
			out = append(out, m)
		}
		return out, true
	}
	removed, ok := of(e.Removed)
	if !ok {
		return o.Malformed("a removed group is not an ID with a source"), nil
	}
	joined, ok := of(e.ExternalAdded)
	if !ok {
		return o.Malformed("an added group is not an ID with a source"), nil
	}
	return replayMemberships(ctx, tx, env, o, "", removed, joined)
}

// replayMemberships removes the removed memberships and marks the users of the joined ones. groupID is the group of an entry about one
// group, empty for the entry of one user.
func replayMemberships(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object, groupID string, removed, joined []membership) (journal.Result, error) {
	r, err := removeMemberships(ctx, tx, env, o, removed)
	if err != nil || len(joined) == 0 {
		return r, err
	}
	marked, known, err := markJoined(ctx, tx, env, joined)
	if err != nil {
		return journal.Result{}, err
	}
	if len(removed) == 0 && !known {
		return o.Result(journal.SubjectUnknown, ""), nil
	}
	lead := ""
	if len(marked) > 0 && groupID != "" {
		if lead, err = groupLabel(ctx, Queries(tx), groupID); err != nil {
			return journal.Result{}, err
		}
	}
	return joinedResult(r, lead, marked, known), nil
}

// detachNote is what the line of a detached group says of it: the roles it holds, whose members the detach removed (Q-AUTH-206), and who
// of them was external through the group and is marked now. Empty when there is neither.
func detachNote(roles, marked []string) string {
	if len(roles) == 0 && len(marked) == 0 {
		return ""
	}
	parts := []string{"detached from group synchronization"}
	if len(roles) > 0 {
		parts = append(parts, "holds the role binding "+strings.Join(roles, ", "))
	}
	if len(marked) > 0 {
		parts = append(parts, ownFlagNote(marked))
	}
	return " (" + strings.Join(parts, "; ") + ")"
}
