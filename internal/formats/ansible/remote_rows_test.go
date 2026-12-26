package ansible

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_STOR_045_ARemovedGalaxyDocumentTakesTheRowsItsFillWrote: the documents of an Ansible remote the cache cleanup removes take the
// rows the fill parsed from them (storage.md R-STOR-045, Q-ANS-162): a collection document the upstream's flag (R-ANS-060), a version
// document its digest and the documentation's fetch row (R-ANS-018), a docs-blob document the documentation, a lookup the facts of the
// roles of its owner and name, compared without case (R-ANS-056), a role's content document the README. What a cached archive needs stays:
// the flag of a collection and the digest and documentation of a version the remote holds an archive of, the facts and README of a role it
// holds. The version lists, the discovery document, a role's versions, an archive and another variant drop nothing. Unit tier against the
// twin, no data, milliseconds.
func TestR_STOR_045_ARemovedGalaxyDocumentTakesTheRowsItsFillWrote(t *testing.T) {
	ctx := context.Background()
	seed := func(t *testing.T) (*formattest.Host, *ansibletest.Store) {
		t.Helper()
		twin := &ansibletest.Store{}
		h := formattest.NewHost(New(), formattest.HostOptions{
			Class: formats.Remote, RemoteURL: "https://galaxy.example/api/", Data: twin, Resolver: noShadow{},
		})
		repo := h.Ref().ID
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, n := range []string{"acme.tools", "acme.kept"} {
			must(twin.SetUpstreamDeprecated(ctx, nil, repo, n, true))
			_, err := twin.RecordAnnounced(ctx, nil, repo, []rows.Announced{{Name: n, Version: "1.0.0", SHA256: [32]byte{1}}})
			must(err)
			must(twin.PutDocs(ctx, nil, repo, n, "1.0.0", rows.DocSet{Source: rows.DocSourceUpstream}))
		}
		must(twin.SetDocFetch(ctx, nil, repo, "acme.tools", "2.0.0", rows.DocFetchNone, ""))
		// acme.kept 1.0.0 is cached: its version row stands for the archive.
		must(twin.PutCachedVersion(ctx, nil, rows.VersionRow{RepoID: repo, Name: "acme.kept", Version: "1.0.0"}))
		must(twin.PutRoles(ctx, nil, repo, []rows.Role{
			{ID: 16, Owner: "Acme", Name: "Tools"}, {ID: 17, Owner: "acme", Name: "tools"}, {ID: 18, Owner: "acme", Name: "other"},
		}))
		twin.MarkPackaged(repo, 17)
		for _, id := range []int64{16, 17, 18} {
			must(twin.SetRoleReadme(ctx, nil, repo, id, rows.RoleReadme{State: rows.RoleReadmeAvailable, File: "README.md", HTML: "<p>x</p>"}))
		}
		return h, twin
	}
	drop := func(t *testing.T, h *formattest.Host, twin *ansibletest.Store, docs ...formats.RemovedDocument) {
		t.Helper()
		rd, ok := New().Remote().(formats.DocumentRowsDropper)
		if !ok {
			t.Fatal("the remote adapter has no DocumentRowsDropper")
		}
		err := h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return rd.DropDocumentRows(ctx, tx, formats.RemovedDocuments{Repo: h.Ref(), Documents: docs, Packages: w, Data: twin})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	doc := func(p string) formats.RemovedDocument {
		return formats.RemovedDocument{Path: formats.Path{Path: p}, Variant: documentVariant}
	}

	t.Run("R-STOR-045 paths that recorded nothing drop nothing", func(t *testing.T) {
		h, twin := seed(t)
		drop(t, h, twin,
			formats.RemovedDocument{Path: formats.Path{Path: VersionsDocumentPath("acme", "tools")}, Variant: "offset=0"},
			formats.RemovedDocument{Path: formats.Path{Path: CollectionDocumentPath("acme", "tools")}, Variant: "offset=0"},
			formats.RemovedDocument{Path: formats.Path{Path: RoleVersionsDocumentPath("16")}, Variant: "page=1"},
			formats.RemovedDocument{Path: formats.Path{Path: "roles/lookup.json"}, Variant: documentVariant},
			doc(RootDocument), doc(ArtifactPath("acme", "tools", "1.0.0")), doc("-/no-document"))
		if _, ok, _ := twin.CollectionDeprecation(ctx, nil, h.Ref().ID, "acme.tools"); !ok {
			t.Error("the flag went with a document that is not the collection's")
		}
		if _, ok, _ := twin.Announced(ctx, h.Ref().ID, "acme.tools", "1.0.0"); !ok {
			t.Error("the digest went")
		}
		if r, ok := twin.RoleFacts(h.Ref().ID, 16); !ok || r.Readme.State != rows.RoleReadmeAvailable {
			t.Errorf("role 16: %+v, %v", r, ok)
		}
		if n := h.Notifications(); len(n) != 0 {
			t.Errorf("notified %v", n)
		}
	})
	t.Run("R-STOR-045 each document takes its rows and a cached archive keeps what it needs", func(t *testing.T) {
		h, twin := seed(t)
		repo := h.Ref().ID
		drop(t, h, twin,
			doc(CollectionDocumentPath("acme", "tools")), doc(CollectionDocumentPath("acme", "kept")),
			doc(VersionDocumentPath("acme", "tools", "1.0.0")), doc(VersionDocumentPath("acme", "kept", "1.0.0")),
			doc(VersionDocumentPath("acme", "tools", "2.0.0")),
			doc(DocsDocumentPath("acme", "tools", "1.0.0")), doc(DocsDocumentPath("acme", "kept", "1.0.0")),
			formats.RemovedDocument{Path: formats.Path{Path: "roles/lookup.json"}, Variant: lookupVariant("acme", "tools")},
			doc(RoleContentDocumentPath("17")), doc(RoleContentDocumentPath("18")))
		for n, want := range map[string]bool{"acme.tools": false, "acme.kept": true} {
			if _, ok, _ := twin.CollectionDeprecation(ctx, nil, repo, n); ok != want {
				t.Errorf("%s flagged %v, want %v", n, ok, want)
			}
			if _, ok, _ := twin.Announced(ctx, repo, n, "1.0.0"); ok != want {
				t.Errorf("%s 1.0.0 digest kept %v, want %v", n, ok, want)
			}
			if st, _ := twin.DocState(ctx, repo, n, "1.0.0"); (st.State == rows.DocAvailable) != want {
				t.Errorf("%s 1.0.0 documentation %q, want kept %v", n, st.State, want)
			}
		}
		if st, _ := twin.DocState(ctx, repo, "acme.tools", "2.0.0"); st.NoneKnown {
			t.Error("the fetch row of an uncached version stayed")
		}
		// Role 16 matches the lookup without case and is not held; 17 is held; 18 is another name, whose README went with its content.
		if _, ok := twin.RoleFacts(repo, 16); ok {
			t.Error("the facts of role 16 stayed")
		}
		if r, ok := twin.RoleFacts(repo, 17); !ok || r.Readme.State != rows.RoleReadmeAvailable {
			t.Errorf("held role 17: %+v, %v", r, ok)
		}
		if r, ok := twin.RoleFacts(repo, 18); !ok || r.Readme.State != rows.RoleReadmeNone || r.Readme.HTML != "" {
			t.Errorf("role 18: %+v, %v; want its facts with no README", r, ok)
		}
		if n := h.Notifications(); len(n) != 2 {
			t.Errorf("notified %v; want acme.kept and acme.tools", n)
		}
	})
}

// TestR_ANS_043_ARemovedArchiveTakesTheRowsOfItsVersionThatNoStoredDocumentStandsFor: the documentation of a remote's version, its fetch
// row and the digest its version document announced stay while the archive or their document is stored, and go with whichever goes last. A
// version whose archive stays keeps its own, and a removed file that is no archive takes nothing. Unit tier against the twin, no data,
// milliseconds.
func TestR_ANS_043_ARemovedArchiveTakesTheRowsOfItsVersionThatNoStoredDocumentStandsFor(t *testing.T) {
	ctx := context.Background()
	const name = "acme.tools"
	for _, tc := range []struct {
		name            string
		docs, version   bool // the document is stored
		keptDocs, keptD bool // the documentation and the digest stay
	}{
		{name: "R-ANS-043 no document is stored"},
		{name: "R-ANS-043 the docs-blob document is stored", docs: true, keptDocs: true},
		{name: "R-ANS-043 the version document is stored", version: true, keptD: true},
		{name: "R-ANS-043 both are stored", docs: true, version: true, keptDocs: true, keptD: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			twin := &ansibletest.Store{}
			h := formattest.NewHost(New(), formattest.HostOptions{
				Class: formats.Remote, RemoteURL: "https://galaxy.example/api/", Data: twin, Resolver: noShadow{},
			})
			repo := h.Ref().ID
			for _, v := range []string{"1.0.0", "2.0.0"} {
				if err := twin.PutCachedVersion(ctx, nil, rows.VersionRow{RepoID: repo, Name: name, Version: v}); err != nil {
					t.Fatal(err)
				}
				if _, err := twin.RecordAnnounced(ctx, nil, repo, []rows.Announced{{Name: name, Version: v, SHA256: [32]byte{1}}}); err != nil {
					t.Fatal(err)
				}
				if err := twin.PutDocs(ctx, nil, repo, name, v, rows.DocSet{Source: rows.DocSourceUpstream}); err != nil {
					t.Fatal(err)
				}
			}
			twin.SetStored(repo, DocsDocumentPath("acme", "tools", "1.0.0"), tc.docs)
			twin.SetStored(repo, VersionDocumentPath("acme", "tools", "1.0.0"), tc.version)
			remove := func(path string) {
				t.Helper()
				err := h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
					return New().OnItemsRemoved(ctx, tx, formats.ItemsEvent{
						Repo: h.Ref(), Reason: "delete", Packages: w, Data: twin,
						Items: []formats.RemovedItem{{Item: formats.ItemRef{ID: 7, Path: path}}},
					})
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			state := func(v string) (docs, digest bool) {
				t.Helper()
				st, err := twin.DocState(ctx, repo, name, v)
				if err != nil {
					t.Fatal(err)
				}
				_, digest, err = twin.Announced(ctx, repo, name, v)
				if err != nil {
					t.Fatal(err)
				}
				return st.State == rows.DocAvailable, digest
			}
			remove("roles/16/2.0.0.tar.gz")
			if docs, digest := state("1.0.0"); !docs || !digest {
				t.Errorf("after the removal of another file: documentation %v, digest %v; want both", docs, digest)
			}
			twin.EvictCachedVersion(repo, name, "1.0.0")
			remove(ArtifactPath("acme", "tools", "1.0.0"))
			if docs, digest := state("1.0.0"); docs != tc.keptDocs || digest != tc.keptD {
				t.Errorf("after the removal of the archive: documentation %v, digest %v; want %v, %v", docs, digest, tc.keptDocs, tc.keptD)
			}
			if docs, digest := state("2.0.0"); !docs || !digest {
				t.Errorf("the version that stays: documentation %v, digest %v; want both", docs, digest)
			}
		})
	}
}
