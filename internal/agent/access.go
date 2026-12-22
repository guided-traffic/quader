package agent

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Who may use the chat (R-AGENT-001, R-AGENT-002, Q-AGENT-54, Q-AGENT-55): a switch for every signed-in user, a list that lets users
// and groups in while it is off, a list that keeps them out either way, and a switch of their own for callers without a credential.

const (
	listAllow = "allow"
	listDeny  = "deny"
)

// Access is who may use the chat as the setting stores it.
type Access struct {
	// SignedIn lets every signed-in user in; Deny takes users out of it.
	SignedIn bool
	// Anonymous lets callers without a credential in, while the default endpoint admits them.
	Anonymous bool
	// Allow lets its users and the members of its groups in while SignedIn is off; Deny keeps its users and the members of its
	// groups out either way, so a user on both is denied.
	Allow, Deny []Listed
}

// Listed is a user or a group of a list: its ID, by which the list keeps it, and what the API shows of it.
type Listed struct {
	ID, Kind, Name, DisplayName string
}

// Ref is the reference of the listed principal, `user:<name>` or `group:<name>`.
func (l Listed) Ref() string { return l.Kind + ":" + l.Name }

// AnonymousLimits are the limits of the callers without a credential (R-AGENT-002, Q-AGENT-55).
type AnonymousLimits struct {
	// TurnsPerHour is the token bucket of one client address: its size, refilled over an hour.
	TurnsPerHour int
	// TokensPerDay is the one budget all anonymous callers share in a UTC day.
	TokensPerDay int64
	// TurnsAtOnce bounds the anonymous turns that run at once, on every replica together.
	TurnsAtOnce int
}

// Caller is who asks for a turn: a signed-in user with the groups the authentication stage resolved, or an anonymous caller with the
// client address the edge resolved (R-ARCH-006).
type Caller struct {
	// ID is the user's principal ID; for an anonymous caller the built-in principal anonymous, whose row the counters share.
	ID        string
	Groups    []string
	Anonymous bool
	// Address is the client address of an anonymous caller, the key of its token bucket.
	Address string
}

// Decide is the rule of R-AGENT-001 and R-AGENT-002: an anonymous caller is let in by the anonymous switch while the endpoint admits
// anonymous requests (anonymousOK); a user on the deny list, or a member of a group on it, is out; else every signed-in user while
// SignedIn is on, and a user on the allow list, or a member of a group on it, while it is off. allowed and denied say whether the
// lists name the user or one of its groups.
func Decide(c Connection, caller Caller, anonymousOK, allowed, denied bool) bool {
	switch {
	case caller.Anonymous:
		return c.Anonymous && anonymousOK
	case denied:
		return false
	case c.SignedIn:
		return true
	}
	return allowed
}

// NotAllowed is the 403 agent_not_allowed of a caller the setting does not let use the assistant (R-AGENT-001, R-AGENT-002).
func NotAllowed(anonymous bool) error {
	if anonymous {
		return errs.E(errs.Forbidden, errs.CodeAgentNotAllowed,
			"The assistant is not open to visitors who are not signed in; sign in to use it.")
	}
	return errs.E(errs.Forbidden, errs.CodeAgentNotAllowed,
		"The assistant is not open to you; an instance administrator decides who may use it under Settings, Assistant.")
}

// Listed reports whether the allow and the deny list name one of ids (a user's ID and its groups' IDs).
func (s *Store) Listed(ctx context.Context, ids []string) (allowed, denied bool, err error) {
	var lists []string
	err = s.o.DB.Read(ctx, func(db q.DBTX) (err error) {
		lists, err = q.New(db).AgentAccessListed(ctx, ids)
		return err
	})
	return slices.Contains(lists, listAllow), slices.Contains(lists, listDeny), err
}

// AnonymousAvailable reports whether the default endpoint admits requests without a credential, the condition of the anonymous switch.
func (s *Store) AnonymousAvailable() bool { return s.publicAvailable() }

// patchedList is a list a write replaces: the IDs its references name.
type patchedList struct {
	list string
	ids  []string
}

// resolveLists reads the references of the lists a patch replaces: `user:<name>` or `group:<name>`, at most MaxListed, each naming a
// row; a fault is a field error at its index.
func resolveLists(ctx context.Context, qs *q.Queries, f *fields, p Patch) ([]patchedList, error) {
	var out []patchedList
	for _, l := range []struct {
		name string
		refs *[]string
	}{{listAllow, p.Allow}, {listDeny, p.Deny}} {
		if l.refs == nil {
			continue
		}
		ids, err := resolveList(ctx, qs, f, l.name, *l.refs)
		if err != nil {
			return nil, err
		}
		out = append(out, patchedList{list: l.name, ids: ids})
	}
	return out, nil
}

func resolveList(ctx context.Context, qs *q.Queries, f *fields, list string, refs []string) ([]string, error) {
	base := "/access/" + list
	if len(refs) > MaxListed {
		f.put(errs.AtMost(base, MaxListed, errs.UnitEntries).Saying("holds at most " + strconv.Itoa(MaxListed) + " users and groups"))
		return nil, nil
	}
	var users, groups []string
	for i, ref := range refs {
		kind, name, ok := strings.Cut(ref, ":")
		switch {
		case ok && kind == "user" && name != "":
			users = append(users, name)
		case ok && kind == "group" && name != "":
			groups = append(groups, name)
		default:
			f.add(base+"/"+strconv.Itoa(i), errs.ReasonPrincipal, "is user:<name> or group:<name>")
		}
	}
	rows, err := qs.AgentAccessResolve(ctx, q.AgentAccessResolveParams{Users: users, Groups: groups})
	if err != nil {
		return nil, err
	}
	byRef := make(map[string]string, len(rows))
	for _, r := range rows {
		byRef[r.Kind+":"+r.Name] = r.ID
	}
	ids := make([]string, 0, len(refs))
	for i, ref := range refs {
		kind, _, _ := strings.Cut(ref, ":")
		if kind != "user" && kind != "group" {
			continue
		}
		id, ok := byRef[ref]
		if !ok {
			f.add(base+"/"+strconv.Itoa(i), errs.ReasonUnknown, ref+" does not exist")
			continue
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// writeLists replaces the lists a write names and returns the members it changed ("access.allow", "access.deny").
func writeLists(ctx context.Context, qs *q.Queries, lists []patchedList) ([]string, error) {
	if len(lists) == 0 {
		return nil, nil
	}
	rows, err := qs.AgentAccessEntries(ctx)
	if err != nil {
		return nil, err
	}
	var changes []string
	for _, l := range lists {
		var before []string
		for _, r := range rows {
			if r.List == l.list {
				before = append(before, r.PrincipalID)
			}
		}
		after := slices.Clone(l.ids)
		slices.Sort(before)
		slices.Sort(after)
		if slices.Equal(before, after) {
			continue
		}
		if err := qs.AgentAccessClear(ctx, l.list); err != nil {
			return nil, err
		}
		if err := qs.AgentAccessAdd(ctx, q.AgentAccessAddParams{List: l.list, Ids: l.ids}); err != nil {
			return nil, err
		}
		changes = append(changes, "access."+l.list)
	}
	return changes, nil
}
