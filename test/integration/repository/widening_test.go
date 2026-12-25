//go:build integration

package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_AUTHZ_033_AWriteThatWidensAsksForARecentSignInBeforeItStores: a session's write that moves a remote repository to another
// upstream or adds a Bastion asks the caller's gate behind every other rule and stores nothing when the gate refuses; a write that
// widens nothing never asks (rule 4).
func TestR_AUTHZ_033_AWriteThatWidensAsksForARecentSignInBeforeItStores(t *testing.T) {
	e := newStackEnv(t)
	rep := e.newReplica("widening", stackOpts{})
	ctx := context.Background()
	stale := errors.New("sign in again")
	asked := 0
	session := caller
	session.RaiseGate = func(context.Context) error { asked++; return stale }
	if _, err := rep.svc.Create(ctx, session, "it", []byte(`{"key":"moved","class":"remote","format":"generic","remote":{"url":"https://files.example.com/"}}`)); err != nil {
		t.Fatalf("a new remote asks nothing: %v", err)
	}
	e.exec(`INSERT INTO principal (id, kind, name) VALUES ('0198a000-0000-7000-8000-00000000ba01', 'bastion', 'partners')`)
	e.exec(`INSERT INTO bastion (principal_id) VALUES ('0198a000-0000-7000-8000-00000000ba01')`)

	version := e.scalar(`SELECT config_version FROM repositories WHERE key = 'moved'`)
	if _, err := rep.svc.Patch(ctx, session, qr("moved"), repository.MatchAny(), mergePatch(`{"remote":{"url":"https://other.example.net/"}}`)); !errors.Is(err, stale) || asked != 1 {
		t.Errorf("another upstream: %v, asked %d times", err, asked)
	}
	if v := e.scalar(`SELECT config_version FROM repositories WHERE key = 'moved'`); v != version {
		t.Errorf("the refused write stored version %d after %d", v, version)
	}

	asked = 0
	if _, err := rep.svc.Patch(ctx, session, qr("moved"), repository.MatchAny(), mergePatch(`{"description":"Files of a partner"}`)); err != nil || asked != 0 {
		t.Errorf("a description: %v, asked %d times", err, asked)
	}

	body := []byte(`{"key":"distributed","class":"local","format":"generic","bastions":["partners"]}`)
	var refused *errs.Error
	if _, err := rep.svc.Create(ctx, session, "it", body); !errors.As(err, &refused) || len(refused.Fields) != 1 || refused.Fields[0].Rule() != errs.ReasonBastionNotAllowed.String() || asked != 0 {
		t.Errorf("a Bastion that does not allow the project: %v, asked %d times", err, asked)
	}
	e.exec(`INSERT INTO bastion_project (bastion_id, project_id, allowed_by) SELECT '0198a000-0000-7000-8000-00000000ba01', id, 'test' FROM project WHERE key = 'it'`)
	if _, err := rep.svc.Create(ctx, session, "it", body); !errors.Is(err, stale) || asked != 1 {
		t.Errorf("a create that names a Bastion: %v, asked %d times", err, asked)
	}
	if n := e.scalar(`SELECT count(*) FROM repositories WHERE key = 'distributed'`); n != 0 {
		t.Errorf("the refused create left %d repositories", n)
	}
}
