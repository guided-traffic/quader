package v1

import (
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/repository"
)

// CredentialChecks answers the answering replica's state of a remote repository's credential that is read from a file (R-REPO-033,
// Q-REPO-497); *upstream.SecretCheck implements it.
type CredentialChecks interface {
	State(repoID int64) (upstream.CredentialCheck, bool)
}

// The values of credentialCheck.state.
const (
	credentialResolved   = "resolved"
	credentialUnresolved = "unresolved"
)

// credentialCheckRep is the read-only member credentialCheck of a repository read: what the background check of the replica that
// answered found, never a value.
type credentialCheckRep struct {
	State string `json:"state"`
	// Detail names the file and why it cannot be used; absent while the credential resolves.
	Detail  string    `json:"detail,omitempty"`
	Since   time.Time `json:"since"`
	Replica string    `json:"replica"`
}

// mark is the part of the read's tag that changes with the member: the time of the state, odd while it is unresolved.
func (c *credentialCheckRep) mark() int64 {
	m := c.Since.UnixMicro() * 2
	if c.State == credentialUnresolved {
		m++
	}
	return m
}

// credentialCheck is the member of a read: the check's state of the configuration version read, nil when there is no check, the
// credential is not read from a file, or the check has not read this version yet.
func (s *Server) credentialCheck(st repository.Stored) *credentialCheckRep {
	if s.o.Repositories.Credentials == nil {
		return nil
	}
	c, ok := s.o.Repositories.Credentials.State(st.Repository.NumericID())
	if !ok || c.Version != st.Repository.Version {
		return nil
	}
	out := &credentialCheckRep{State: credentialResolved, Since: c.Since.UTC(), Replica: c.Replica}
	if !c.Resolved {
		out.State, out.Detail = credentialUnresolved, clipRunes(c.Detail, maxCredentialDetail)
	}
	return out
}

// maxCredentialDetail is the bound of credentialCheck.detail in the document (maxLength, in characters).
const maxCredentialDetail = 2048

// clipRunes shortens s to at most n characters.
func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
