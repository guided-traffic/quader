package ansible

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection/collectiontest"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the local class: the routes serve over the in-memory twin of the data port, a publish is
// driven through the route, and the checks of the remote and the virtual class and of the client surface are skipped with the reason
// until their classes join (the kit refuses a skip the format contradicts).
func conformance(t testing.TB) formattest.Fixture {
	versions := []string{"1.0.0", "1.1.0", "2.0.0-beta.1", "2.0.0"}
	seed := func(vs ...string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			for _, v := range vs {
				if err := publishVersion(v)(h); err != nil {
					return err
				}
			}
			return nil
		}
	}
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	const notLocal = "the role routes are served by remote and virtual repositories (R-ANS-014) and the kit's host is a local repository; the remote handlers are proven over HTTP in test/integration/ansibleremote"
	return formattest.Fixture{
		// The journal of a removal is ansible.version.deleted, one per tombstoned number (R-ANS-029).
		Journaled:  func(h *formattest.Host) []string { return slices.Clone(h.FormatData(ID).(*ansibletest.Store).Deleted) },
		Signatures: signatureCases(t),
		GateCases:  gateCases(),
		Rejects:    []string{"v3/collections/%2e%2e/x/", "../v3/collections/acme/tools/", "v3/collections/acme/tools%00/"},
		Paths: []formattest.PathCase{
			{Path: "collections/acme/tools/acme-tools-1.0.0.tar.gz", Want: formats.PathInfo{Kind: formats.Content, Package: "acme.tools", Version: "1.0.0"}},
			{Path: "collections/acme/tools/collection.json", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme.tools"}},
			{Path: "collections/acme/tools/versions.json", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme.tools"}},
			{Path: "collections/acme/tools/1.0.0.json", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme.tools", Version: "1.0.0"}},
			{Path: "api-root.json", Want: formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}},
			{Path: "roles/lookup.json", Want: formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}},
			{Path: "roles/search", Want: formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}},
		},
		Canonical: canonicalOfExample,
		Protocol: func(canonical string) string {
			if id, ok := strings.CutSuffix(strings.TrimPrefix(canonical, "roles/"), "/versions.json"); ok && strings.HasPrefix(canonical, "roles/") {
				return "v1/roles/" + id + "/versions/"
			}
			ns, name, _ := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(canonical, "collections/"), "/"+CollectionDocument), "/")
			return "v3/collections/" + ns + "/" + name + "/"
		},
		Host: hostOptions,
		// The README texts the content cases seed (collectionSpec): check 15 fails when one is in an answer for a caller who may not read the wiki.
		WikiSamples: []string{"# tools 1.0.0", "# tools 1.1.0", "# tools 2.0.0"},
		Remote:      remoteFixture(),
		Delivery:    deliveryFixture(),
		// Check 28 (R-REPO-065, Q-ANS-80): the version document of 2.0.0, beside the HEAD of its archive.
		Probes: []string{"v3/collections/acme/tools/versions/2.0.0/"},
		UnsentProbes: map[string]string{
			"HEAD ansible.role.archive": "a role is a package of its own, which the Delivery fixture's collection is not; " +
				"TestR_REPO_065_WhatAProbeOfTheGalaxyIs holds the HEAD of a role's archive",
		},
		Catalogue: catalogueFixture(),
		Merge:     mergeFixture(),
		Discovery: discoveryFixture(),
		Names: []formattest.NameCase{
			{Spellings: []string{"acme.tools"}},
			{Spellings: []string{"community.general", "Community.General", "COMMUNITY.general"}},
			// The package of a role of a remote's upstream (R-ANS-020, Q-ANS-36).
			{Spellings: []string{"role/16"}},
		},
		// The collection beside every content case's own, for check 21 (R-BAS-086): the one acme.tools depends on, which no case reads.
		OtherPackage: &formattest.OtherPackage{Name: "community.general", Seed: publishOther()},
		OptionNames:  optionNames(),
		Inspect:      formattest.InspectTarGz("collections/acme/tools/acme-tools-1.0.0.tar.gz", "MANIFEST.json"),
		Content: []formattest.ContentCase{
			{Name: "root", Path: ""},
			{Name: "collection", Path: "v3/collections/acme/tools/", Seed: seed("1.0.0")},
			{Name: "versions", Path: "v3/collections/acme/tools/versions/", Seed: seed("1.0.0", "1.1.0")},
			{Name: "version", Path: "v3/collections/acme/tools/versions/1.0.0/", Seed: seed("1.0.0")},
			{Name: "artifact", Path: "v3/artifacts/collections/acme-tools-1.0.0.tar.gz", Seed: seed("1.0.0")},
			{Name: "documentation of a version", Path: "v3/collections/acme/tools/versions/1.0.0/docs-blob/", Seed: seed("1.0.0")},
			{Name: "an unknown collection", Path: "v3/collections/acme/nope/", Status: http.StatusNotFound},
			{Name: "an unknown task", Path: "v3/imports/collections/6f1c0000-0000-4000-8000-000000000002/", Status: http.StatusNotFound},
			// A publish's task id is random: the case stores a task of its own, as a publish's commit does (R-ANS-009).
			{Name: "an import task", Path: "v3/imports/collections/" + kitTask + "/", Status: http.StatusOK, Seed: storeTask},
			// The kit's host is a local repository, which has no role API: the remote and virtual classes serve the four role
			// routes, and the remote handlers are proven over HTTP in test/integration/ansibleremote.
			{Name: "role lookup", Path: "v1/roles/", Status: http.StatusNotImplemented},
			{Name: "role versions", Path: "v1/roles/16/versions/", Status: http.StatusNotImplemented},
			{Name: "role archive", Path: "v1/roles/archives/16/v1.0.0.tar.gz", Status: http.StatusNotImplemented},
			{Name: "role search", Path: "v1/search/roles/", Status: http.StatusNotImplemented},
		},
		NoContent: map[string]string{routeRolesFind: notLocal, routeRoleVersions: notLocal, routeRoleArchive: notLocal, routeRoleSearch: notLocal},
		Changes: []formattest.ChangeCase{
			{Name: "a first publish (OnCommit)", Package: "acme.tools", Do: do(publishVersion("1.0.0"))},
			{Name: "a later version (OnCommit)", Package: "acme.tools", Seed: seed("1.0.0"), Do: do(publishVersion("1.1.0"))},
			{
				// Galaxy's PATCH of the collection document (R-ANS-060, Q-ANS-161): the deprecation raises the package's revision.
				Name: "Galaxy's deprecation of the collection", Package: "acme.tools", Seed: seed("1.0.0"),
				Do: func(ctx context.Context, h *formattest.Host) error {
					resp, err := h.Serve(ctx, http.MethodPatch, "v3/collections/acme/tools/", strings.NewReader(`{"deprecated": true}`), false)
					if err != nil {
						return err
					}
					if resp.Code != http.StatusOK {
						return fmt.Errorf("PATCH of the collection document: %d %s", resp.Code, resp.Body.String())
					}
					return nil
				},
			},
			{
				Name: "the removal of a version through the items (OnItemsRemoved)", Package: "acme.tools", Seed: seed("1.0.0", "1.1.0"),
				Do: func(ctx context.Context, h *formattest.Host) error {
					rq, err := h.NewRequest(ctx, http.MethodGet, "v3/collections/acme/tools/", nil)
					if err != nil {
						return err
					}
					return h.Remove(ctx, rq, "delete", ArtifactPath("acme", "tools", "1.0.0"))
				},
			},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: "acme.tools",
				Seed: func(h *formattest.Host) error {
					if err := seed("1.0.0", "1.1.0")(h); err != nil {
						return err
					}
					return h.Remove(context.Background(), nil, "trash", ArtifactPath("acme", "tools", "1.0.0"))
				},
				Do: func(ctx context.Context, h *formattest.Host) error {
					return h.Restore(ctx, nil, ArtifactPath("acme", "tools", "1.0.0"))
				},
			},
		},
		NoRevision: map[string]string{},
		Actions: map[string]formattest.RouteAction{
			routeDeprecate: {Extra: []formats.Action{formats.ActionRead}, Why: "the answer is the collection document, which the GET answers to who may read it (Q-ANS-161)"},
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme.tools", Prereleases: []string{"2.0.0-beta.1"},
			Lines: map[string]formattest.Line{
				"1.0.0": {Major: "1", Minor: "0", Patch: "0"}, "1.1.0": {Major: "1", Minor: "1", Patch: "0"},
				"2.0.0-beta.1": {Major: "2", Minor: "0", Patch: "0"}, "2.0.0": {Major: "2", Minor: "0", Patch: "0"},
			},
			// How ansible-galaxy reads a requirement (R-API-086, Q-API-490): comma-joined operators, loose versions, a pre-release
			// only where pinned, nothing trimmed.
			Ranges: []formattest.RangeCase{
				{Range: ">=1.0,<2.0", Version: "1.1.0", Want: formats.RangeHolds},
				{Range: "*", Version: "2.0.0-beta.1", Want: formats.RangeOutside},
				{Range: "2.0.0-beta.1", Version: "2.0.0-beta.1", Want: formats.RangeHolds},
				{Range: "!=1.1.0", Version: "1.1.0", Want: formats.RangeOutside},
				{Range: "", Version: "1.0.0", Want: formats.RangeUnknown},
				{Range: ">= 1.0", Version: "1.0.0", Want: formats.RangeUnknown},
			},
			Seed: func(h *formattest.Host) error { return seed(versions...)(h) },
		},
	}
}

// publishOther publishes community.general 8.0.0 through the route, the collection check 21 stores beside every case's own
// (R-BAS-086); the archive is built once.
func publishOther() func(h *formattest.Host) error {
	spec := collectionSpec("8.0.0")
	spec.Namespace, spec.Name, spec.Dependencies = "community", "general", nil
	spec.Files = map[string]string{"README.md": "# general 8.0.0\n", "meta/runtime.yml": "---\nrequires_ansible: '>=2.14.0'\n"}
	archive := collectiontest.Build(spec)
	return func(h *formattest.Host) error {
		r, err := publish(h, archive, true, "")
		if err == nil && r.Code != http.StatusAccepted {
			err = fmt.Errorf("publish community.general 8.0.0: status %d: %s", r.Code, r.Body.String())
		}
		return err
	}
}

// canonicalOfExample maps an escaped route example to the canonical path of the thing it addresses (kit check 3).
func canonicalOfExample(example string) (string, bool) {
	f := New()
	r, params, err := f.Match(http.MethodGet, example)
	if err != nil {
		r, params, err = f.Match(http.MethodPost, example)
	}
	if err != nil {
		return "", false
	}
	for _, k := range []string{paramNamespace, paramName} {
		if v, ok := params[k]; ok {
			params[k] = strings.ToLower(v)
		}
	}
	return CanonicalPath(r.Name, params)
}

// TestR_ARCH_010_Conformance runs the conformance kit over the local class.
func TestR_ARCH_010_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance(t))
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }

// kitTask is the id of the import task storeTask stores.
const kitTask = "6f1c0000-0000-4000-8000-000000000001"

// storeTask stores a completed import task with the id kitTask in the host's twin, as a publish's commit stores one (R-ANS-009).
func storeTask(h *formattest.Host) error {
	st, ok := h.FormatData(ID).(*ansibletest.Store)
	if !ok {
		return fmt.Errorf("the host's Ansible data port is %T, no twin", h.FormatData(ID))
	}
	at := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	return st.CreateTask(context.Background(), nil, rows.Task{
		ID: kitTask, State: rows.TaskCompleted, RepoID: h.Ref().ID, CreatedAt: at, StartedAt: at, UpdatedAt: at, FinishedAt: at,
	}, rows.Audit{})
}
