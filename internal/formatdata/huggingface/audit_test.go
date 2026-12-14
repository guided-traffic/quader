package huggingface

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/meta"
)

// recorder keeps the events of RecordTx.
type recorder struct{ events []audit.Event }

func (r *recorder) RecordTx(_ context.Context, _ meta.Tx, ev audit.Event) error {
	r.events = append(r.events, ev)
	return nil
}

func (r *recorder) Record(context.Context, audit.Event) {}

// TestR_HF_022_R_REPO_048_ACreateIsRecordedWithItsGuards: a model's create writes package.published of its first commit with the guards
// of a first version, the auto claim's outcome and shadowCheck undetermined when the check could not decide, so that a manage holder's
// create on an undetermined check is recorded (H-3641); a create that shadows a remote member's model adds
// repository.remote_package_shadowed with the pairs. package.published is an audit.Published, which TestR_OPS_014_PackagePublishedDataIsItsSchema holds to the schema. Unit tier, milliseconds, no data.
func TestR_HF_022_R_REPO_048_ACreateIsRecordedWithItsGuards(t *testing.T) {
	r := &recorder{}
	s := (&Store{}).Audited(Audit{Recorder: r})
	commit := "0123456789abcdef0123456789abcdef01234567"
	if err := s.RecordCreated(context.Background(), nil, rows.Created{
		RepoKey: "ml/hf-local", Model: "acme/fresh", Commit: commit, Actor: "u1", Claim: "claimed", ShadowUndetermined: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordCreated(context.Background(), nil, rows.Created{
		RepoKey: "ml/hf-local", Model: "acme/other", Commit: commit, Actor: "u1", Shadowed: []rows.ShadowPair{{Virtual: "ml/hf", Remote: "ml/hub"}},
	}); err != nil {
		t.Fatal(err)
	}
	if len(r.events) != 3 {
		t.Fatalf("%d events, want package.published twice and one repository.remote_package_shadowed", len(r.events))
	}
	var first audit.Published
	if err := json.Unmarshal(r.events[0].Details, &first); err != nil {
		t.Fatal(err)
	}
	if r.events[0].Type != audit.EventPackagePublished || first.Package != "acme/fresh" || first.Version != commit || first.Claim != "claimed" ||
		first.ShadowCheck != audit.ShadowUndetermined || first.Format != "huggingface" || first.Files == nil || r.events[0].Repository != "ml/hf-local" {
		t.Errorf("the undetermined create's event: %s %s", r.events[0].Type, r.events[0].Details)
	}
	if r.events[1].Type != audit.EventPackagePublished || string(r.events[1].Details) == string(r.events[0].Details) ||
		r.events[2].Type != audit.EventRepositoryRemotePackageShadowed ||
		string(r.events[2].Details) != `{"exposure":[{"remote":"ml/hub","virtual":"ml/hf"}],"package":"acme/other"}` {
		t.Errorf("the shadowing create's events: %s %s, %s %s", r.events[1].Type, r.events[1].Details, r.events[2].Type, r.events[2].Details)
	}
}
