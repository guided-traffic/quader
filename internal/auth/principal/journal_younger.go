package principal

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// An account created after the restore point is in no backup, and its person's next sign-in would make a new one. Where an administrator
// or SCIM disabled it, or an administrator marked it external, the journal entry names the account's origin and login identities, and the
// replay creates it again: always disabled with the reason admin, so an administrator alone enables it, without a membership and without the
// groups with auto-join (Q-AUTH-72710).

// maxSubjectBytes is the longest subject a sign-in and a link take (OpenID Connect Core 1.0 §2).
const maxSubjectBytes = 255

// entryIdentity is a login identity as a journal entry names it; a pending link has an empty subject.
type entryIdentity struct {
	ProviderID string `json:"providerId"`
	Issuer     string `json:"issuer"`
	Subject    string `json:"subject"`
}

// accountEntry is the part of an entry a replay creates the account of: its origin and its login identities. An entry without an origin
// names no account.
type accountEntry struct {
	Origin     string          `json:"origin,omitempty"`
	Identities []entryIdentity `json:"identities,omitempty"`
}

// userDisabledEntry is the journal entry of user.disabled; the account is named for the reasons admin and scim.
type userDisabledEntry struct {
	PrincipalID string `json:"principalId"`
	Username    string `json:"username"`
	Reason      string `json:"disabledReason"`
	accountEntry
}

// userExternalEntry is the journal entry of user.external_changed; the account is named when the flag was set.
type userExternalEntry struct {
	PrincipalID string `json:"principalId"`
	Name        string `json:"name"`
	Before      bool   `json:"before"`
	After       bool   `json:"after"`
	accountEntry
}

// entryAccountOf reads the account of the user for a journal entry.
func entryAccountOf(ctx context.Context, qs *q.Queries, id string) (accountEntry, error) {
	rows, err := qs.IdentityAccountOfUser(ctx, id)
	if err != nil {
		return accountEntry{}, err
	}
	var out accountEntry
	for _, r := range rows {
		out.Origin = r.Origin
		if r.ProviderID != "" {
			out.Identities = append(out.Identities, entryIdentity{ProviderID: r.ProviderID, Issuer: r.Issuer, Subject: r.Subject})
		}
	}
	return out, nil
}

// valid reports whether a replay may create the account under the name: what it writes is what a sign-in, an administrator or SCIM could
// have written, so no statement fails on it.
func (a accountEntry) valid(name string) bool {
	if !ValidUserName(name) || !slices.Contains([]string{"jit", "admin", "scim"}, a.Origin) || len(a.Identities) > maxEntryList {
		return false
	}
	seen := map[string]bool{}
	for _, i := range a.Identities {
		if seen[i.ProviderID] || !providerIDPattern.MatchString(i.ProviderID) || i.Issuer == "" || len(i.Issuer) > config.MaxLoginIssuerBytes ||
			len(i.Subject) > maxSubjectBytes || !storedtext.Text(i.Issuer) || !storedtext.Text(i.Subject) {
			return false
		}
		seen[i.ProviderID] = true
	}
	return true
}

// youngerUser is the account createDisabledUser creates.
type youngerUser struct {
	ID       string
	Name     string
	External bool
	Account  accountEntry
}

// createDisabledUser creates the account of an entry whose ID the restored database does not hold, in the entry's transaction, so nobody
// reads it active. It grants nothing. An entry that names no account leaves the subject unknown, and so does one whose name another
// account holds or the configuration gives to the local administrator: the name alone keeps a sign-in from creating a new one.
func createDisabledUser(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object, u youngerUser) (journal.Result, error) {
	if u.Account.Origin == "" {
		return o.Result(journal.SubjectUnknown, u.ID), nil
	}
	if !u.Account.valid(u.Name) {
		return o.Malformed("the account is not one Quader writes"), nil
	}
	if u.Name == env.LocalAdministrator {
		r := o.Result(journal.SubjectUnknown, u.Name)
		r.Note = u.Name + ": the configuration gives this name to the local administrator, so nothing was created."
		return r, nil
	}
	qs := Queries(tx)
	if other, err := qs.IdentityPrincipalByID(ctx, u.ID); err != nil || len(other) > 0 {
		return o.Result(journal.SubjectUnknown, u.ID), err // a principal of another kind
	}
	made, err := qs.IdentityInsertPrincipal(ctx, q.IdentityInsertPrincipalParams{ID: u.ID, Kind: string(KindUser), Name: u.Name})
	if err != nil {
		return journal.Result{}, err
	}
	if len(made) == 0 {
		r := o.Result(journal.SubjectUnknown, u.Name)
		r.Note = u.Name + ": another account of the restored installation holds this name, so nothing was created. Look whether it is the same person's."
		return r, nil
	}
	if err := qs.IdentityInsertUser(ctx, q.IdentityInsertUserParams{ID: u.ID, Origin: u.Account.Origin, External: u.External}); err != nil {
		return journal.Result{}, err
	}
	if _, err := qs.IdentitySetPrincipalStatus(ctx, q.IdentitySetPrincipalStatusParams{ID: u.ID, Status: string(StatusDisabled)}); err != nil {
		return journal.Result{}, err
	}
	if err := qs.IdentitySetUserDisabled(ctx, q.IdentitySetUserDisabledParams{ID: u.ID, Reason: "admin"}); err != nil {
		return journal.Result{}, err
	}
	linked := true
	for _, i := range u.Account.Identities {
		rows, err := qs.IdentityInsertIdentity(ctx, q.IdentityInsertIdentityParams{UserID: u.ID, ProviderID: i.ProviderID, Issuer: i.Issuer, Subject: i.Subject})
		if err != nil {
			return journal.Result{}, err
		}
		linked = linked && len(rows) > 0
	}
	r := o.Result(journal.Applied, u.Name)
	r.Note = u.note(linked)
	return r, NotifyPrincipals(env, tx, ChangePrincipal, u.ID)
}

// note is what the line of a created account says: that an administrator enables it, and that a sign-in was left out. It names no subject.
func (u youngerUser) note(linked bool) string { //nolint:revive // the flag is a fact of the account, not a switch
	s := u.Name + ": the account is younger than the backup. It exists again, disabled, without groups and grants. " +
		"Enable it if the person should sign in, and add them to their groups again."
	if !linked {
		s += " A sign-in of this account belongs to another account now and was not linked."
	}
	return s
}
