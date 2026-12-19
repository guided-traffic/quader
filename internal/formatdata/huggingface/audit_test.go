package huggingface

import (
	"context"
	"encoding/json"
	"strings"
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

// TestR_HF_022_R_REPO_048_EachCommitIsRecordedAsAPublishTheCreateWithItsGuards: a model's create writes package.published of its first commit with the guards
// of a first version, the auto claim's outcome and shadowCheck undetermined when the check could not decide, so that a manage holder's
// create on an undetermined check is recorded (R-HF-022); a create that shadows a remote member's model adds
// repository.remote_package_shadowed with the pairs; a later commit writes package.published with its files and no guards (Q-HF-117).
// package.published is an audit.Published, which TestR_OPS_014_PackagePublishedDataIsItsSchema holds to the schema. Unit tier,
// milliseconds, no data.
func TestR_HF_022_R_REPO_048_EachCommitIsRecordedAsAPublishTheCreateWithItsGuards(t *testing.T) {
	r := &recorder{}
	s := (&Store{}).Audited(Audit{Recorder: r})
	commit := "0123456789abcdef0123456789abcdef01234567"
	if err := s.RecordPublished(context.Background(), nil, rows.Published{
		RepoKey: "ml/hf-local", Package: "acme/fresh", Commit: commit, Actor: "u1", Claim: "claimed", ShadowUndetermined: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPublished(context.Background(), nil, rows.Published{
		RepoKey: "ml/hf-local", Package: "acme/other", Commit: commit, Actor: "u1", Shadowed: []rows.ShadowPair{{Virtual: "ml/hf", Remote: "ml/hub"}},
	}); err != nil {
		t.Fatal(err)
	}
	later := "fedcba9876543210fedcba9876543210fedcba98"
	if err := s.RecordPublished(context.Background(), nil, rows.Published{
		RepoKey: "ml/hf-local", Package: "acme/fresh", Commit: later, Actor: "u1",
		Files: []rows.LocalFile{{Path: "model.gguf", Size: 4, SHA256: [32]byte{0xab}}},
	}); err != nil {
		t.Fatal(err)
	}
	if len(r.events) != 4 {
		t.Fatalf("%d events, want package.published three times and one repository.remote_package_shadowed", len(r.events))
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
	var commit2 audit.Published
	if err := json.Unmarshal(r.events[3].Details, &commit2); err != nil || r.events[3].Type != audit.EventPackagePublished || commit2.Version != later ||
		commit2.Claim != "" || commit2.ShadowCheck != "" || len(commit2.Files) != 1 || commit2.Files[0].Path != "model.gguf" ||
		commit2.Files[0].SHA256 != "ab"+strings.Repeat("0", 62) || commit2.Files[0].Size != 4 {
		t.Errorf("a later commit's event: %s %s", r.events[3].Type, r.events[3].Details)
	}
}
