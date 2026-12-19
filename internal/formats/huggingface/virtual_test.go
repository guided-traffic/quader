package huggingface

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// proceedResolver lets every first create through the shadowing check, as an installation where no virtual repository holds the local
// one answers it.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// The members of the test's virtual repository it/hf: the local repository it/hf-local, its deployment target, and the remote
// repository it/hf-hub over the fixture's Hub.
func vLocal() repository.Repository {
	return repository.Repository{ID: "9", Name: qname.Repo{Project: "it", Key: "hf-local"}, Class: repository.Local, Format: string(ID), Lifecycle: repository.Active}
}

func vRemote() repository.Repository {
	return repository.Repository{ID: "10", Name: qname.Repo{Project: "it", Key: "hf-hub"}, Class: repository.Remote, Format: string(ID), Lifecycle: repository.Active}
}

// virtualResolver stands in for the virtual engine of it/hf: the plan names every member in order, a local one first, unless a pin keeps
// a model to one member (a claim or a pin rule, R-REPO-023); the deployment target is it/hf-local unless noTarget; the shadowing check
// answers shadow, and records the repository it was asked for.
type virtualResolver struct {
	formattest.Resolver
	pins     map[string]string
	noTarget bool
	shadow   formats.ShadowOutcome
	asked    *[]qname.Repo
	// names records the package names the shadowing check was asked about, when set.
	names *[]string
}

func (r virtualResolver) Plan(_ context.Context, rq *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	plan := &formats.VirtualPlan{Admitted: true}
	for i, m := range rq.Repo.Members() {
		if pin, ok := r.pins[info.Package]; ok && pin != m.Name.Key {
			continue
		}
		pm := formats.PlannedMember{Member: formats.RepoRef{Name: m.Name, Class: m.Class, Format: ID}, Tier: formats.TierLocal, Position: i}
		if m.Class == repository.Remote {
			pm.Tier, pm.MayFill = formats.TierRemote, true
		}
		plan.Members = append(plan.Members, pm)
	}
	return plan, nil
}

func (r virtualResolver) DeployTarget(ctx context.Context, rq *formats.Request) (*repository.Repository, error) {
	if r.noTarget {
		return r.Resolver.DeployTarget(ctx, rq)
	}
	t := vLocal()
	return &t, nil
}

func (r virtualResolver) ShadowCheck(_ context.Context, rq *formats.Request, name string) (formats.ShadowOutcome, error) {
	if r.asked != nil {
		*r.asked = append(*r.asked, rq.Repo.Name)
	}
	if r.names != nil {
		*r.names = append(*r.names, name)
	}
	return r.shadow, nil
}

// virtualHost is a kit host of the virtual repository it/hf over it/hf-local and it/hf-hub (members, when given, in their place), the
// fixture's Hub as the remote's upstream. The kit's host keeps the rows of one repository, so the virtual repository carries the id of
// its deployment target, which the writes name.
func virtualHost(t *testing.T, res virtualResolver, members ...repository.Repository) (*formattest.Host, *formattest.MemRemote) {
	t.Helper()
	if !res.shadow.Proceed && res.shadow.Refusal == nil && res.shadow.RetryAfter == 0 {
		res.shadow.Proceed = true
	}
	hub := upstream()
	if len(members) == 0 {
		members = []repository.Repository{vLocal(), vRemote()}
	}
	h := formattest.NewHost(Format{}, formattest.HostOptions{
		Class: formats.Virtual, RepoKey: "hf", RepoID: 9, Members: members,
		Remote: hub, Data: &memStore{}, Resolver: res, XetTokens: fixedXetTokens{},
		Uploads: newMemUploads(1024, 64<<10), UploadGrants: testUploadGrants{exp: time.Now().Add(time.Hour)},
	})
	bind(h)
	return h, hub
}

// createThrough creates a model, or a dataset by its package name, through the host and commits to it, and returns the commit's answer. The commit holds no file: the kit's
// host commits a file into the repository it was made for, which is the virtual one here, where the production host commits it into
// the request's repository, the deployment target (the integration area huggingfacevirtual commits one).
func createThrough(t *testing.T, h *formattest.Host, id string) commitAnswer {
	t.Helper()
	n := nameOf(id)
	org, name, _ := strings.Cut(n.id, "/")
	if resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"`+name+`","organization":"`+org+`","type":"`+n.typ.word()+`"}`); resp.Code != http.StatusOK {
		t.Fatalf("create %s: %d %s", id, resp.Code, resp.Body.String())
	}
	resp := send(t, h, http.MethodPost, InfoPath(id)+"/commit/main", ndjson(headerLine("")))
	var got commitAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &got); resp.Code != http.StatusOK || err != nil {
		t.Fatalf("commit to %s: %d %s", id, resp.Code, resp.Body.String())
	}
	return got
}

// shaOf reads the commit a model info names.
func shaOf(t *testing.T, resp *formattest.Response) string {
	t.Helper()
	var doc struct {
		SHA string `json:"sha"`
	}
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &doc) != nil {
		t.Fatalf("model info: %d %s", resp.Code, resp.Body.String())
	}
	return doc.SHA
}

// TestR_HF_035_AModelResolvesToOneMember: through a virtual repository over a local and a remote member that both serve acme/tiny, the
// model info, the tree and the model info of main come from the local member, which holds the model; a commit only the remote's upstream
// has comes from the remote, and so does a model the local member lacks, whose Xet read token names the virtual repository's casUrl; each
// answer names its member in Quader-Resolved-From; a model no member holds is 404 RepoNotFound (R-HF-035). Unit tier, milliseconds; the fixture's documents of a few dozen bytes.
func TestR_HF_035_AModelResolvesToOneMember(t *testing.T) {
	h, hub := virtualHost(t, virtualResolver{})
	hub.Docs[RevisionInfoPath(otherModel, defaultRevision)] = modelInfoDoc(otherModel, otherCommit)
	local := createThrough(t, h, testModel)

	for _, path := range []string{"api/models/" + testModel, "api/models/" + testModel + "/revision/main"} {
		resp := get(t, h, http.MethodGet, path)
		if sha := shaOf(t, resp); sha != local.CommitOID || resp.Header().Get(resolvedFromHeader) != "hf-local" {
			t.Errorf("%s: the commit %s from %q, want the local member's %s", path, sha, resp.Header().Get(resolvedFromHeader), local.CommitOID)
		}
	}
	if resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/tree/main"); resp.Code != http.StatusOK || resp.Body.String() != "[]" ||
		resp.Header().Get(resolvedFromHeader) != "hf-local" {
		t.Errorf("the local member's tree: %d %q from %q", resp.Code, resp.Body.String(), resp.Header().Get(resolvedFromHeader))
	}
	resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/revision/"+keptCommit)
	if sha := shaOf(t, resp); sha != keptCommit || resp.Header().Get(resolvedFromHeader) != "hf-hub" {
		t.Errorf("a commit the local member lacks: %s from %q, want %s from the remote member", sha, resp.Header().Get(resolvedFromHeader), keptCommit)
	}
	resp = get(t, h, http.MethodGet, "api/models/"+otherModel)
	if sha := shaOf(t, resp); sha != otherCommit || resp.Header().Get(resolvedFromHeader) != "hf-hub" {
		t.Errorf("a model of the remote member alone: %s from %q", sha, resp.Header().Get(resolvedFromHeader))
	}
	resp = get(t, h, http.MethodGet, "api/models/"+otherModel+"/xet-read-token/main")
	var tok xetTokenAnswer
	cas := h.Links(&formats.Request{Repo: h.Repo()}).Registry(qname.Repo{Project: "it", Key: "hf"}) + "api/xet/read/" + otherModel + "/" + otherCommit
	if err := json.Unmarshal(resp.Body.Bytes(), &tok); resp.Code != http.StatusOK || err != nil || tok.CasURL != cas {
		t.Errorf("the Xet read token of the remote member's model: %d %s, want the casUrl %s", resp.Code, resp.Body.String(), cas)
	}
	resp = get(t, h, http.MethodGet, "api/models/acme/nowhere")
	if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != codeRepoNotFound || resp.Header().Get(resolvedFromHeader) != "" {
		t.Errorf("a model no member holds: %d %v", resp.Code, resp.Header())
	}
}

// TestR_HF_020_AModelInfoIsPrivateWhereACallerWithoutATokenIsRefused: a local model's info says private where a caller without a
// credential may not read the repository the client addressed (Host.ReadableAnonymously), not where the member that holds the model is
// public: through a public virtual repository it is private while its remote member is private (R-AUTHZ-009 rule 6) and not once every
// member is public; the local repository's own answer is TestR_HF_020_LocalReadsAnswerFromTheCommitRows's (R-HF-020). Unit tier,
// milliseconds; a commit without a file.
func TestR_HF_020_AModelInfoIsPrivateWhereACallerWithoutATokenIsRefused(t *testing.T) {
	public := func(r repository.Repository) repository.Repository {
		r.Visibility.Artifacts = repository.LevelPublic
		return r
	}
	for _, c := range []struct {
		name    string
		remote  repository.Repository
		private bool
	}{
		{"a private remote member", vRemote(), true},
		{"every member public", public(vRemote()), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, _ := virtualHost(t, virtualResolver{}, public(vLocal()), c.remote)
			h.Repo().Visibility.Artifacts = repository.LevelPublic
			createThrough(t, h, testModel)
			resp := get(t, h, http.MethodGet, "api/models/"+testModel)
			var info localInfo
			if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &info) != nil || resp.Header().Get(resolvedFromHeader) != "hf-local" {
				t.Fatalf("model info: %d from %q %s", resp.Code, resp.Header().Get(resolvedFromHeader), resp.Body.String())
			}
			if info.Private != c.private {
				t.Errorf("private %v, want %v", info.Private, c.private)
			}
		})
	}
}

// TestR_HF_035_AClaimThatPinsAModelToTheRemote: a model the plan keeps to the remote member, as a claim or a pin rule does, is read from
// the remote's upstream although the local member holds a model of that ID, and the local member's commits are not merged into it
// (R-HF-035, R-REPO-023). Unit tier, milliseconds; the fixture's files of a few dozen bytes.
func TestR_HF_035_AClaimThatPinsAModelToTheRemote(t *testing.T) {
	h, _ := virtualHost(t, virtualResolver{pins: map[string]string{testModel: "hf-hub"}})
	local := createThrough(t, h, testModel)
	resp := get(t, h, http.MethodGet, "api/models/"+testModel)
	if sha := shaOf(t, resp); sha != refusedCommit || resp.Header().Get(resolvedFromHeader) != "hf-hub" {
		t.Errorf("the pinned model: %s from %q, want the remote's %s", sha, resp.Header().Get(resolvedFromHeader), refusedCommit)
	}
	if resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/revision/"+local.CommitOID); resp.Code != http.StatusNotFound {
		t.Errorf("the local member's commit through the pin: %d, want 404", resp.Code)
	}
}

// TestR_HF_035_AWriteThroughTheVirtualRunsOnTheDeploymentTarget: create_repo and the commit through the virtual repository land in its
// deployment target, decided there, and their url, commitUrl and the LFS batch's URLs name the virtual repository; a write for a model the target does not hold
// is 404 RepoNotFound naming the target; without a target a write is 405 no_deploy_target (R-HF-035, R-REPO-021). Unit tier,
// milliseconds, no file.
func TestR_HF_035_AWriteThroughTheVirtualRunsOnTheDeploymentTarget(t *testing.T) {
	h, _ := virtualHost(t, virtualResolver{})
	base := h.Links(&formats.Request{Repo: h.Repo()}).Registry(qname.Repo{Project: "it", Key: "hf"})
	resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"fresh","organization":"acme"}`)
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"url":"`+base+`acme/fresh"`) {
		t.Fatalf("create through the virtual repository: %d %s, want the url below %s", resp.Code, resp.Body.String(), base)
	}
	resp = send(t, h, http.MethodPost, "api/models/acme/fresh/commit/main", ndjson(headerLine("")))
	var got commitAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &got); resp.Code != http.StatusOK || err != nil || got.CommitURL != base+"acme/fresh/commit/"+got.CommitOID {
		t.Fatalf("commit through the virtual repository: %d %s, want the commitUrl below %s", resp.Code, resp.Body.String(), base)
	}
	resp = send(t, h, http.MethodPost, "acme/fresh.git/info/lfs/objects/batch",
		`{"operation":"upload","transfers":["basic"],"hash_algo":"sha256","objects":[{"oid":"`+strings.Repeat("a", 64)+`","size":16}]}`)
	var batch batchAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &batch); resp.Code != http.StatusOK || err != nil || len(batch.Objects) != 1 ||
		batch.Objects[0].Actions == nil || !strings.HasPrefix(batch.Objects[0].Actions.Upload.Href, base+"acme/fresh.git/") ||
		!strings.HasPrefix(batch.Objects[0].Actions.Verify.Href, base+"acme/fresh.git/") {
		t.Errorf("the LFS batch through the virtual repository: %d %s, want its URLs below %s", resp.Code, resp.Body.String(), base)
	}
	for _, c := range h.Authorizations() {
		if slices.Contains(c.Target.Actions, formats.ActionDeploy) && c.Repo != "it/hf-local" {
			t.Errorf("a deploy was decided on %s, want the deployment target it/hf-local", c.Repo)
		}
	}
	if _, row, ok := h.VersionRows("acme/fresh", got.CommitOID); !ok || row.ID == 0 {
		t.Error("the commit has no version row in the deployment target")
	}

	resp = send(t, h, http.MethodPost, "api/models/"+otherModel+"/commit/main", ndjson(headerLine(""), fileLine("x.txt", "x")))
	if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != codeRepoNotFound || !strings.Contains(resp.Body.String(), "it/hf-local") {
		t.Errorf("a commit for a model the target lacks: %d %s %v, want 404 RepoNotFound naming it/hf-local", resp.Code, resp.Body.String(), resp.Header())
	}

	none, _ := virtualHost(t, virtualResolver{noTarget: true})
	resp = send(t, none, http.MethodPost, "api/repos/create", `{"name":"fresh","organization":"acme"}`)
	if resp.Code != http.StatusMethodNotAllowed {
		t.Errorf("a create without a deployment target: %d %s, want 405", resp.Code, resp.Body.String())
	}
}

// TestR_HF_022_TheFirstCreateOfAModelIsCheckedForShadowing: the first create of a model through a virtual repository asks the shadowing
// check for the deployment target; a refusal is the answer and stores nothing, a check that cannot decide is 503 with Retry-After for
// deploy alone; a check that proceeds on the strength of manage records the create with its pairs, and one that proceeds undetermined
// records the create marked undetermined, both in the create's transaction (RecordPublished: package.published with the guards,
// repository.remote_package_shadowed with the pairs); a create of a model that exists asks nothing (R-HF-022, R-REPO-048).
// Unit tier, milliseconds, no file.
func TestR_HF_022_TheFirstCreateOfAModelIsCheckedForShadowing(t *testing.T) {
	refusal := errs.E(errs.Forbidden, errs.CodeShadowsRemotePackage, "acme/fresh would shadow a model of it/hf.")
	for name, c := range map[string]struct {
		shadow formats.ShadowOutcome
		want   int
	}{
		"refused":                 {formats.ShadowOutcome{Code: errs.CodeShadowsRemotePackage, Refusal: refusal}, http.StatusForbidden},
		"undetermined":            {formats.ShadowOutcome{Code: errs.CodeShadowCheckUnavailable, RetryAfter: 30 * time.Second}, http.StatusServiceUnavailable},
		"shadowed":                {formats.ShadowOutcome{Proceed: true, Shadowed: []formats.ShadowPair{{Virtual: "it/hf", Remote: "it/hf-hub"}}}, http.StatusOK},
		"undetermined, by manage": {formats.ShadowOutcome{Proceed: true, Undetermined: true}, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			var asked []qname.Repo
			h, _ := virtualHost(t, virtualResolver{shadow: c.shadow, asked: &asked})
			resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"fresh","organization":"acme"}`)
			if resp.Code != c.want || len(asked) != 1 || asked[0].Key != "hf-local" {
				t.Fatalf("create: %d %s, the check asked for %v; want %d, asked for it/hf-local", resp.Code, resp.Body.String(), asked, c.want)
			}
			st := h.FormatData(ID).(*memStore)
			if c.want != http.StatusOK {
				if exists, _ := st.LocalPackageExists(t.Context(), 9, "acme/fresh"); exists {
					t.Error("a refused create stored the model")
				}
				if c.want == http.StatusServiceUnavailable && resp.Header().Get("Retry-After") != "30" {
					t.Errorf("the 503 says Retry-After %q", resp.Header().Get("Retry-After"))
				}
				return
			}
			var pairs []rows.ShadowPair
			for _, p := range c.shadow.Shadowed {
				pairs = append(pairs, rows.ShadowPair{Virtual: p.Virtual, Remote: p.Remote})
			}
			if got := st.local().published; len(got) != 1 || got[0].RepoKey != "it/hf-local" || got[0].Package != "acme/fresh" || !IsCommit(got[0].Commit) ||
				got[0].ShadowUndetermined != c.shadow.Undetermined || !slices.Equal(got[0].Shadowed, pairs) {
				t.Errorf("the recorded creates %+v, want one of acme/fresh in it/hf-local, undetermined %v, pairs %v", got, c.shadow.Undetermined, pairs)
			}
			if resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"fresh","organization":"acme"}`); resp.Code != http.StatusConflict || len(asked) != 1 {
				t.Errorf("a create of the existing model: %d, the check asked %d times", resp.Code, len(asked))
			}
		})
	}
}

// otherDataset is a dataset of the virtual repository's remote member alone.
const otherDataset = datasetPrefix + otherModel

// TestR_HF_046_ADatasetResolvesToOneMemberByItsPackageName: through a virtual repository over a local member that holds the dataset
// acme/tiny and a remote member whose Hub serves it and the model of its ID, the dataset's info comes from the local member, a commit only
// the remote's upstream has and a dataset the local member lacks from the remote, and the model acme/tiny, which no local member holds,
// from the remote; a claim that pins the dataset to the remote reads it there, and one that pins the model leaves the dataset local; a
// dataset no member holds is 404 RepoNotFound (R-HF-046, R-HF-035). Unit tier, milliseconds; the fixture's documents
// of a few dozen bytes.
func TestR_HF_046_ADatasetResolvesToOneMemberByItsPackageName(t *testing.T) {
	h, hub := virtualHost(t, virtualResolver{})
	hub.Docs[RevisionInfoPath(otherDataset, defaultRevision)] = infoDoc(otherDataset, otherCommit)
	local := createThrough(t, h, testDataset)
	for _, c := range []struct{ path, sha, from string }{
		{"api/datasets/" + testModel, local.CommitOID, "hf-local"},
		{"api/datasets/" + testModel + "/revision/main", local.CommitOID, "hf-local"},
		{"api/datasets/" + testModel + "/revision/" + keptCommit, keptCommit, "hf-hub"},
		{"api/datasets/" + otherModel, otherCommit, "hf-hub"},
		{"api/models/" + testModel, refusedCommit, "hf-hub"},
	} {
		resp := get(t, h, http.MethodGet, c.path)
		if sha := shaOf(t, resp); sha != c.sha || resp.Header().Get(resolvedFromHeader) != c.from {
			t.Errorf("%s: the commit %s from %q, want %s from %s", c.path, sha, resp.Header().Get(resolvedFromHeader), c.sha, c.from)
		}
	}
	resp := get(t, h, http.MethodGet, "api/datasets/acme/nowhere")
	if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != codeRepoNotFound || resp.Header().Get(resolvedFromHeader) != "" {
		t.Errorf("a dataset no member holds: %d %s %v", resp.Code, resp.Body.String(), resp.Header())
	}

	for _, c := range []struct {
		pin, from string
		sha       func(local commitAnswer) string
	}{
		{testDataset, "hf-hub", func(commitAnswer) string { return refusedCommit }},
		{testModel, "hf-local", func(l commitAnswer) string { return l.CommitOID }},
	} {
		h, _ := virtualHost(t, virtualResolver{pins: map[string]string{c.pin: "hf-hub"}})
		local := createThrough(t, h, testDataset)
		resp := get(t, h, http.MethodGet, "api/datasets/"+testModel)
		if sha := shaOf(t, resp); sha != c.sha(local) || resp.Header().Get(resolvedFromHeader) != c.from {
			t.Errorf("a claim on %s: the dataset's commit %s from %q, want %s from %s", c.pin, sha, resp.Header().Get(resolvedFromHeader), c.sha(local), c.from)
		}
	}
}

// TestR_HF_046_ADatasetsWritesThroughTheVirtualRunOnTheDeploymentTarget: create_repo with the type dataset through the virtual
// repository asks the shadowing check about datasets/acme/fresh for the deployment target and creates it there; the commit and the LFS
// batch land in the target and answer with the virtual repository's dataset addresses; a commit for a dataset the target does not hold is
// 404 RepoNotFound naming the target and the dataset (R-HF-046, R-HF-045, R-REPO-021). Unit tier, milliseconds, no file.
func TestR_HF_046_ADatasetsWritesThroughTheVirtualRunOnTheDeploymentTarget(t *testing.T) {
	var asked []qname.Repo
	var names []string
	h, _ := virtualHost(t, virtualResolver{asked: &asked, names: &names})
	base := h.Links(&formats.Request{Repo: h.Repo()}).Registry(qname.Repo{Project: "it", Key: "hf"})
	resp := send(t, h, http.MethodPost, "api/repos/create", `{"name":"fresh","organization":"acme","type":"dataset"}`)
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"url":"`+base+`datasets/acme/fresh"`) {
		t.Fatalf("create of a dataset through the virtual repository: %d %s, want the url below %s", resp.Code, resp.Body.String(), base)
	}
	if len(asked) != 1 || asked[0].Key != "hf-local" || !slices.Equal(names, []string{"datasets/acme/fresh"}) {
		t.Errorf("the shadowing check was asked about %v for %v, want datasets/acme/fresh for it/hf-local", names, asked)
	}
	resp = send(t, h, http.MethodPost, "api/datasets/acme/fresh/commit/main", ndjson(headerLine("")))
	var got commitAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &got); resp.Code != http.StatusOK || err != nil ||
		got.CommitURL != base+"datasets/acme/fresh/commit/"+got.CommitOID {
		t.Fatalf("a dataset's commit through the virtual repository: %d %s, want the commitUrl below %sdatasets/", resp.Code, resp.Body.String(), base)
	}
	if _, row, ok := h.VersionRows("datasets/acme/fresh", got.CommitOID); !ok || row.ID == 0 {
		t.Error("the dataset's commit has no version row in the deployment target")
	}
	resp = send(t, h, http.MethodPost, "datasets/acme/fresh.git/info/lfs/objects/batch",
		`{"operation":"upload","transfers":["basic"],"hash_algo":"sha256","objects":[{"oid":"`+strings.Repeat("b", 64)+`","size":16}]}`)
	var batch batchAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &batch); resp.Code != http.StatusOK || err != nil || len(batch.Objects) != 1 ||
		batch.Objects[0].Actions == nil || !strings.HasPrefix(batch.Objects[0].Actions.Upload.Href, base+"datasets/acme/fresh.git/") {
		t.Errorf("a dataset's LFS batch through the virtual repository: %d %s, want its URLs below %sdatasets/acme/fresh.git/", resp.Code, resp.Body.String(), base)
	}
	for _, c := range h.Authorizations() {
		if slices.Contains(c.Target.Actions, formats.ActionDeploy) && c.Repo != "it/hf-local" {
			t.Errorf("a deploy was decided on %s, want the deployment target it/hf-local", c.Repo)
		}
	}
	resp = send(t, h, http.MethodPost, "api/datasets/"+otherModel+"/commit/main", ndjson(headerLine(""), fileLine("x.txt", "x")))
	if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != codeRepoNotFound ||
		!strings.Contains(resp.Body.String(), `it/hf-local of this virtual repository does not hold the dataset \"acme/other\"`) {
		t.Errorf("a commit for a dataset the target lacks: %d %s, want 404 RepoNotFound naming it/hf-local and the dataset", resp.Code, resp.Body.String())
	}
}
