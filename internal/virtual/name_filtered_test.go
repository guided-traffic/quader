package virtual_test

import (
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// TestR_AUTHZ_009_AMemberIsDecidedAnywhereInItForADocumentTheFormatFiltersByName: a descriptor marked NameFiltered (a document of
// many names the format filters by name, formats.PathInfo.NameFiltered) has each member's read and fill of a path in no package
// decided anywhere in the member (R-AUTHZ-009 rules 2 and 3, R-AUTHZ-005, formats/conda.md Q-CONDA-74). dave reads npm-all and, of
// npm-local and npm-remote, the packages left-*; bob reads npm-all and npm-local whole. The resolution explanation of the same descriptor
// (R-REPO-019, Q-CONDA-75) names the members the plan uses as such. Real decision point, no I/O, microseconds.
func TestR_AUTHZ_009_AMemberIsDecidedAnywhereInItForADocumentTheFormatFiltersByName(t *testing.T) {
	dave := subjectFor("user-dave")
	w := newWorld(t, func(o *worldOpts) {
		o.grants = []vt.Grant{
			{Repos: []string{"npm-all"}, Principal: "user-dave", Actions: []string{"read"}},
			{Repos: []string{"npm-local", "npm-remote"}, Principal: "user-dave", Actions: []string{"read"}, Packages: []string{"left-*"}},
			{Repos: []string{"npm-all", "npm-local"}, Principal: vt.Bob, Actions: []string{"read"}},
		}
	})
	index := virtual.Descriptor{Format: vt.Format, Path: "index.json", Kind: catalog.KindMetadata}
	wide := index
	wide.NameFiltered = true
	other := metadataOf("right-pad")
	other.NameFiltered = true
	cases := []struct {
		name string
		sub  authz.Subject
		d    virtual.Descriptor
		want string
	}{
		{"a caller whose grants name packages uses no member at the document's path", dave, index, ""},
		{"the same caller uses every member anywhere in it, and fills the remote", dave, wide, "npm-local npm-remote:fill"},
		{"a path in a package stays decided on the package", dave, other, ""},
		{"a caller who reads nothing of the remote member uses the local member alone", bob, wide, "npm-local"},
	}
	for _, tc := range cases {
		t.Run("R-AUTHZ-009 "+tc.name, func(t *testing.T) {
			_, p := w.plan(tc.sub, tc.d)
			if got := usedMembers(p); got != tc.want {
				t.Fatalf("the plan uses %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("R-REPO-019 the explanation decides each member as the plan does", func(t *testing.T) {
		ex, got := explained(t, w, dave, wide)
		if ex.UnreadableMembers != 0 || got["npm-local"] == "" || got["npm-local"] == "no-read" || got["npm-remote"] == "" ||
			got["npm-remote"] == "no-read" || got["npm-remote"] == "no-cache-fill" {
			t.Fatalf("the explanation: %+v, want both members readable and the remote fillable", ex)
		}
		if ex, _ := explained(t, w, dave, index); ex.UnreadableMembers != 2 {
			t.Errorf("at the document's path the explanation counts %d unreadable members, want 2", ex.UnreadableMembers)
		}
	})
}

// usedMembers names the members a plan uses, in order, a remote that the caller may fill marked ":fill".
func usedMembers(p *virtual.Plan) string {
	out := ""
	for i, m := range p.Members {
		if i > 0 {
			out += " "
		}
		out += m.Repo.Name.Key
		if m.MayFill {
			out += ":fill"
		}
	}
	return out
}
