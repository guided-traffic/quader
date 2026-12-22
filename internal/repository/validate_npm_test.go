package repository

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_NPM_034_AnExternalDependenciesKeyThatNamesNoGenericRemoteIsRefused: a key of npm.externalDependencies that names no
// repository of the project, a repository being deleted, a local repository of the files protocol or a remote of another format
// answers unknown_reference at /npm/externalDependencies/<i>, the code a missing outbound proxy or client certificate answers
// (formats/npm.md Q-NPM-112); a generic remote is taken, and only a virtual npm document is read. In npmCatalog, pathfmt is a format
// of the files protocol, as generic is. Unit tier, microseconds, documents of a few bytes.
func TestR_NPM_034_AnExternalDependenciesKeyThatNamesNoGenericRemoteIsRefused(t *testing.T) {
	doc := func(class Class, format string) *Document {
		d := &Document{Format: format, Class: class}
		d.NPM = json.RawMessage(`{"externalDependencies":["ext-tarballs","typo","going","files-local","npm-remote"]}`)
		return d
	}
	keys := npmExternalKeys(doc(Virtual, npmFormat))
	if want := []string{"ext-tarballs", "typo", "going", "files-local", "npm-remote"}; !slices.Equal(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	for _, d := range []*Document{doc(Local, npmFormat), doc(Remote, npmFormat), doc(Virtual, "pathfmt"), {Format: npmFormat, Class: Virtual}} {
		if k := npmExternalKeys(d); k != nil {
			t.Errorf("%s %s: keys %v, want none read", d.Format, d.Class, k)
		}
	}

	rows := []q.RepositoriesOfProjectByKeysRow{
		{Key: "ext-tarballs", Class: string(Remote), Format: "pathfmt", Lifecycle: string(Active)},
		{Key: "going", Class: string(Remote), Format: "pathfmt", Lifecycle: string(Deleting)},
		{Key: "files-local", Class: string(Local), Format: "pathfmt", Lifecycle: string(Active)},
		{Key: "npm-remote", Class: string(Remote), Format: "npmlike", Lifecycle: string(Active)},
	}
	var v validation
	npmExternalVerdicts(&v, npmCatalog(), keys, rows)
	var got []string
	wantRule := map[string]string{
		"/npm/externalDependencies/1": errs.ReasonUnknown.String(), "/npm/externalDependencies/2": errs.ReasonUnknown.String(),
		"/npm/externalDependencies/3": errs.ReasonOtherFormat.String(), "/npm/externalDependencies/4": errs.ReasonOtherFormat.String(),
	}
	for _, f := range v.fields {
		if f.Rule() != wantRule[f.Pointer] {
			t.Errorf("%s: %s, want %s", f.Pointer, f.Rule(), wantRule[f.Pointer])
		}
		got = append(got, f.Pointer)
	}
	want := []string{"/npm/externalDependencies/1", "/npm/externalDependencies/2", "/npm/externalDependencies/3", "/npm/externalDependencies/4"}
	if !slices.Equal(got, want) {
		t.Errorf("refused %v, want %v (%v)", got, want, v.fields)
	}
	if err := v.err(); errs.KindOf(err) != errs.Invalid {
		t.Errorf("the write answers %v, want a 422", err)
	}
}
