package formathost

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// imageRepo is a repository of the topologies below: its class, its document and, for a virtual one, its members. A repository that is
// being deleted is not in the authorization index and is one the repository model drops.
type imageRepo struct {
	key      string
	class    repository.Class
	doc      string
	members  []string
	deleting bool
}

const (
	hubDoc    = `{"remote":{"url":"https://registry-1.docker.io"}}`
	prefixDoc = `{"remote":{"url":"https://registry-1.docker.io/bitnami"}}`
)

func imageCatalog() *catalog.Registry {
	reg := catalog.NewRegistry()
	reg.Register(formats.CatalogEntry(oci.New()))
	return reg
}

// builtTwice builds the repositories, members before the virtual repository that names them, in the repository model and in the
// authorization index; the last one is the virtual repository under test, on which the index has the exposure rules given, by endpoint.
func builtTwice(t *testing.T, reg *catalog.Registry, doc string, rules map[string]authz.PatternLists, repos ...imageRepo) (map[string]repository.Repository, *authz.Index) {
	t.Helper()
	model := map[string]repository.Repository{}
	snap := &authz.Snapshot{}
	for i, ir := range repos {
		id := int64(i + 1)
		if i == len(repos)-1 {
			ir.doc = doc
		}
		r, err := repository.Build(id, 1, qr(ir.key), ir.class, "oci", []byte(ir.doc), reg)
		if err != nil {
			t.Fatal(err)
		}
		r.Lifecycle = repository.Active
		if ir.deleting {
			r.Lifecycle = repository.Deleting
		} else {
			snap.Repositories = append(snap.Repositories, q.AuthzBuildRepositoriesRow{
				ID: id, Key: ir.key, Class: string(ir.class), Format: "oci", Config: json.RawMessage(ir.doc), ProjectKey: "it",
				VisibilityArtifacts: "private", VisibilityWiki: "private",
			})
		}
		if ir.class == repository.Virtual {
			var members []repository.Repository
			for _, m := range ir.members {
				members = append(members, model[m])
				snap.VirtualMembers = append(snap.VirtualMembers, q.AuthzBuildVirtualMembersRow{VirtualID: id, MemberProject: "it", MemberKey: m})
			}
			r = repository.Assemble(r, members, nil, 60)
		}
		model[ir.key] = r
	}
	for ep, list := range rules {
		packages, err := json.Marshal(list)
		if err != nil {
			t.Fatal(err)
		}
		snap.Exposure = append(snap.Exposure, q.EndpointsExposureBuildRow{
			ID: ep, Endpoint: ep, Name: ep, RepoID: int64(len(repos)), Enabled: true, Packages: string(packages), Paths: `{}`, Versions: `{}`,
			Prereleases: true, DistTags: `{}`, Revision: 1,
		})
	}
	return model, authz.BuildIndex(snap, reg, nil)
}

// TestR_OCI_027_BothModelsAgreeOnAVirtualRepositorysMembersWithTwoSpellings (Q-OCI-29060): the repository's own patterns and an
// endpoint's rule of the same patterns admit the same names of a virtual repository before a member is chosen, so the repository model
// and the authorization index count the same members as taking part and give them the same names. Each row says which of the two names is
// admitted by an include and by an exclude of busybox. In memory, no data, milliseconds.
func TestR_OCI_027_BothModelsAgreeOnAVirtualRepositorysMembersWithTwoSpellings(t *testing.T) {
	own := imageRepo{key: "own", class: repository.Local, doc: `{}`}
	hub := imageRepo{key: "hub", class: repository.Remote, doc: hubDoc}
	off := imageRepo{key: "off", class: repository.Remote, doc: strings.Replace(hubDoc, "{", `{"disabled":true,`, 1)}
	virtual := func(key, doc string, members ...string) imageRepo {
		return imageRepo{key: key, class: repository.Virtual, doc: doc, members: members}
	}
	names := []string{"busybox", "library/busybox"}
	const both, plain, spelled = "11 01", "10 01", "11 00"
	for _, c := range []struct {
		name  string
		repos []imageRepo
		want  string
	}{
		{"a local and a Docker Hub member", []imageRepo{own, hub, virtual("v", "", "own", "hub")}, both},
		{"the Docker Hub member alone", []imageRepo{hub, virtual("v", "", "hub")}, spelled},
		{"a Docker Hub member below a nested repository", []imageRepo{own, hub, virtual("in", `{}`, "hub"), virtual("v", "", "own", "in")}, both},
		{"a disabled Docker Hub member", []imageRepo{own, off, virtual("v", "", "own", "off")}, plain},
		{"a Docker Hub member that is being deleted", []imageRepo{own, {key: "gone", class: repository.Remote, doc: hubDoc, deleting: true}, virtual("v", "", "own", "gone")}, plain},
		{"a Docker Hub member below a disabled nested repository", []imageRepo{own, hub, virtual("in", `{"disabled":true}`, "hub"), virtual("v", "", "own", "in")}, plain},
		{"a member of Docker Hub with a namespace prefix", []imageRepo{own, {key: "bitnami", class: repository.Remote, doc: prefixDoc}, virtual("v", "", "own", "bitnami")}, plain},
		{"a disabled local member beside the Docker Hub member", []imageRepo{{key: "own", class: repository.Local, doc: `{"disabled":true}`}, hub, virtual("v", "", "own", "hub")}, spelled},
	} {
		reg := imageCatalog()
		ceiling := authz.NewExposureCeiling(map[string]string{"include": authz.ExposureModeRules, "exclude": authz.ExposureModeRules}, reg)
		rules := map[string]authz.PatternLists{"include": {Include: []string{"busybox"}}, "exclude": {Exclude: []string{"busybox"}}}
		var model, index []string
		for _, ep := range []string{"include", "exclude"} {
			repos, idx := builtTwice(t, reg, `{"`+ep+`Patterns":["busybox"]}`, rules, c.repos...)
			inModel, inIndex := "", ""
			for _, name := range names {
				inModel += digit(repos["v"].Admits(name, false))
				v := ceiling.Admits(idx, ep, authz.Coordinate{Repository: qr("v"), Class: repository.Virtual, Format: "oci", Package: name}, authz.Read)
				inIndex += digit(v == authz.CeilingAdmits)
			}
			model, index = append(model, inModel), append(index, inIndex)
		}
		if got := strings.Join(model, " "); got != c.want {
			t.Errorf("%s: the repository's patterns admit %v as %s, want %s", c.name, names, got, c.want)
		}
		if got := strings.Join(index, " "); got != c.want {
			t.Errorf("%s: the endpoint's rule admits %v as %s, want %s", c.name, names, got, c.want)
		}
	}
}

func digit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// ruledDecider decides a read by the exposure rules of the endpoint alone, on the index the rules are built in: the caller may read every
// repository and write to the target.
type ruledDecider struct {
	*fakeDecider
	idx     *authz.Index
	ceiling *authz.ExposureCeiling
}

func (d *ruledDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return d.idx, nil
}

func (d *ruledDecider) admits(s authz.Subject, c authz.Coordinate) bool {
	return d.ceiling.Admits(d.idx, s.Endpoint, c, authz.Read) == authz.CeilingAdmits
}

func (d *ruledDecider) DecideOn(_ context.Context, _ *authz.Index, s authz.Subject, c authz.Coordinate) authz.Decision {
	if !slices.Equal(c.Actions, []authz.Action{authz.Read}) || d.admits(s, c) {
		return authz.Decision{Outcome: authz.Allow}
	}
	return authz.Decision{Outcome: authz.DenyHidden}
}

func (d *ruledDecider) PathsAllowedOn(_ context.Context, _ *authz.Index, s authz.Subject, base authz.Coordinate, _ authz.Action, paths []string, classify authz.Classifier) ([]bool, error) {
	out := make([]bool, len(paths))
	for i, p := range paths {
		c := base
		c.Path = p
		c.Package, c.Version = classify(p)
		out[i] = d.admits(s, c)
	}
	return out, nil
}

func (d *ruledDecider) MemberUsableOn(_ context.Context, _ *authz.Index, s authz.Subject, m qname.Repo, c authz.Coordinate) (bool, bool) {
	c.Addressed, c.Repository = c.Repository, m
	return d.admits(s, c), false
}

// imageFormat is the OCI format without its data port: every stored blob may be served.
type imageFormat struct{ *oci.Format }

func (imageFormat) ServeCheck(context.Context, formats.Host, formats.RepoRef, formats.ItemRef, formats.ServeMode) error {
	return nil
}

// TestR_STOR_008_AMountFromAVirtualRepositoryTakesWhatItsRuleAdmitsInTheMembersNames (R-OCI-012, Q-OCI-29060): a mount whose source is a
// virtual repository finds the layer its Docker Hub member keeps as library/busybox under either name when the rule of the virtual
// repository names one of them, and finds the local member's layer only under the name the rule admits as written. In memory, no data,
// milliseconds.
func TestR_STOR_008_AMountFromAVirtualRepositoryTakesWhatItsRuleAdmitsInTheMembersNames(t *testing.T) {
	reg := imageCatalog()
	rules := map[string]authz.PatternLists{
		"include-short": {Include: []string{"busybox"}}, "include-full": {Include: []string{"library/busybox"}},
		"exclude-short": {Exclude: []string{"busybox"}}, "exclude-full": {Exclude: []string{"library/busybox"}},
	}
	modes := map[string]string{}
	for ep := range rules {
		modes[ep] = authz.ExposureModeRules
	}
	repos, idx := builtTwice(t, reg, `{}`, rules,
		imageRepo{key: "own", class: repository.Local, doc: `{}`}, imageRepo{key: "hub", class: repository.Remote, doc: hubDoc},
		imageRepo{key: "v", class: repository.Virtual, members: []string{"own", "hub"}})
	byName := linkRepos{by: map[qname.Repo]repository.Repository{}}
	for key, r := range repos {
		byName.by[qr(key)] = r
	}
	digest := "sha256:" + strings.Repeat("a", 64)
	short, full := oci.BlobPath("busybox", digest), oci.BlobPath("library/busybox", digest)
	// Each row says whether the layer is taken for the source busybox and for the source library/busybox.
	for _, c := range []struct{ endpoint, holder, stored, want string }{
		{"include-short", "hub", full, "11"},
		{"include-full", "hub", full, "11"},
		{"exclude-short", "hub", full, "00"},
		{"exclude-full", "hub", full, "00"},
		{"include-short", "own", short, "10"},
		{"include-full", "own", short, "00"},
		{"exclude-short", "own", short, "00"},
		{"exclude-full", "own", short, "10"},
		{"include-short", "own", full, "00"},
		{"include-full", "own", full, "01"},
		{"exclude-short", "own", full, "01"},
		{"exclude-full", "own", full, "00"},
	} {
		got := ""
		for _, path := range []string{short, full} {
			li := &linkItems{live: map[string]items.Item{"it/" + c.holder + "/" + c.stored: {ID: 5, Path: c.stored, Kind: items.KindFile, Size: 4, ContentStatus: "ok"}}}
			h, err := New(Options{
				Runner: nopRunner{}, Decider: &ruledDecider{fakeDecider: &fakeDecider{}, idx: idx, ceiling: authz.NewExposureCeiling(modes, reg)},
				Items: li, Packages: mustPackages(t), Repos: byName,
				Deps: Deps{
					Formats: func(string) (formats.Format, bool) { return imageFormat{oci.New()}, true },
					Refusal: linkRouter{members: repos["v"].Members(), admitted: true},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			rq := testRequest(formats.Upload)
			target := repos["own"]
			rq.Repo, rq.Subject.Endpoint, rq.Endpoint.Name = &target, c.endpoint, c.endpoint
			done := h.Begin(rq)
			to := oci.BlobPath("team/app", digest)
			mayDeploy(rq, to)
			_, err = h.Ingest().Link(t.Context(), rq, formats.SourceRef{Repo: qr("v"), Path: path}, formats.Commit{Path: formats.Path{Path: to}, CreateOnly: true})
			done()
			if err != nil && errs.KindOf(err) != errs.NotFound {
				t.Fatal(err)
			}
			got += digit(li.commits == 1)
		}
		if got != c.want {
			t.Errorf("%s, the layer of %s in %s: taken from the two names as %s, want %s", c.endpoint, c.stored, c.holder, got, c.want)
		}
	}
}

// TestR_REPO_005_AWriteToAVirtualRepositoryIsReadInTheDeployTargetsNames (R-REPO-021, Q-OCI-29060): the patterns of a virtual repository
// decide a write in the names of the local repository that takes it, and a read before a member is chosen as one of the members could
// admit it. In memory, no data, microseconds.
func TestR_REPO_005_AWriteToAVirtualRepositoryIsReadInTheDeployTargetsNames(t *testing.T) {
	reg := imageCatalog()
	repos, _ := builtTwice(t, reg, `{"includePatterns":["busybox"]}`, nil,
		imageRepo{key: "own", class: repository.Local, doc: `{}`}, imageRepo{key: "hub", class: repository.Remote, doc: hubDoc},
		imageRepo{key: "v", class: repository.Virtual, members: []string{"own", "hub"}})
	own := repos["own"]
	v := repository.Assemble(repos["v"], []repository.Repository{own, repos["hub"]}, &own, 60)
	h, err := New(Options{
		Runner: nopRunner{}, Decider: &fakeDecider{decision: authz.Decision{Outcome: authz.Allow}}, Items: (*items.Store)(nil), Packages: mustPackages(t),
		Deps: Deps{Formats: func(string) (formats.Format, bool) { return oci.New(), true }},
	})
	if err != nil {
		t.Fatal(err)
	}
	rq := testRequest(formats.Upload)
	rq.Repo = &v
	defer h.Begin(rq)()
	for _, c := range []struct {
		action formats.Action
		name   string
		want   bool
	}{
		{formats.ActionDeploy, "busybox", true},
		{formats.ActionDeploy, "library/busybox", false},
		{formats.ActionRead, "busybox", true},
		{formats.ActionRead, "library/busybox", true},
		{formats.ActionRead, "library/alpine", false},
	} {
		err := h.Authorize(t.Context(), rq, formats.Target{Package: c.name, Path: oci.TagPath(c.name, "1"), Actions: []formats.Action{c.action}})
		if (err == nil) != c.want {
			t.Errorf("%s of %s: %v, want admitted %v", c.action, c.name, err, c.want)
		}
	}
}
