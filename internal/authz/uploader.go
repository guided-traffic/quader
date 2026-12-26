package authz

import "github.com/google/uuid"

// UploaderKey is the key the bounds on a caller's uploads count it by (storage.md R-STOR-011, H-14, H-590): its principal ID, or for a
// CI subject the ID of its token, since a CI identity mapping is one principal for every job it matches and each exchange issues a token
// of its own (Q-STOR-176), so two jobs under one mapping share neither a cap nor a session. Empty for an anonymous caller: the
// anonymous callers share one share of the spool, and their upload sessions are told apart by address (Q-STOR-8790).
func (s Subject) UploaderKey() string {
	if s.CI != nil {
		if _, err := uuid.Parse(s.TokenID); err == nil {
			return s.TokenID
		}
	}
	return s.ID
}
