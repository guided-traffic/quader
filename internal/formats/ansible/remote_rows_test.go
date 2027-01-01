package ansible

import (
	"context"
	"slices"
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
		must(twin.PutRoles(ctx, nil, repo, "", []rows.Role{
			{ID: "16", Owner: "Acme", Name: "Tools"}, {ID: "17", Owner: "acme", Name: "tools"}, {ID: "18", Owner: "acme", Name: "other"},
		}))
		twin.MarkPackaged(repo, "17")
		for _, id := range []string{"16", "17", "18"} {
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
		if r, ok := twin.RoleFacts(h.Ref().ID, "16"); !ok || r.Readme.State != rows.RoleReadmeAvailable {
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
		if _, ok := twin.RoleFacts(repo, "16"); ok {
			t.Error("the facts of role 16 stayed")
		}
		if r, ok := twin.RoleFacts(repo, "17"); !ok || r.Readme.State != rows.RoleReadmeAvailable {
			t.Errorf("held role 17: %+v, %v", r, ok)
		}
		if r, ok := twin.RoleFacts(repo, "18"); !ok || r.Readme.State != rows.RoleReadmeNone || r.Readme.HTML != "" {
			t.Errorf("role 18: %+v, %v; want its facts with no README", r, ok)
		}
		if n := h.Notifications(); len(n) != 2 {
			t.Errorf("notified %v; want acme.kept and acme.tools", n)
		}
	})
	t.Run("R-STOR-045 a role's facts go with the last document that gives them", func(t *testing.T) {
		h, twin := seed(t)
		repo := h.Ref().ID
		lookup := formats.RemovedDocument{Path: formats.Path{Path: RoleLookupDocument}, Variant: lookupVariant("acme", "tools")}
		stored := func(d formats.RemovedDocument, is bool) {
			twin.SetStored(repo, rows.DocumentKey{Path: d.Path.Path, Variant: d.Variant}, is)
		}
		stored(doc(RoleDocumentPath("16")), true)
		drop(t, h, twin, lookup)
		if _, ok := twin.RoleFacts(repo, "16"); !ok {
			t.Error("the facts of role 16 went with a lookup while its own document is stored")
		}
		stored(doc(RoleDocumentPath("16")), false)
		stored(lookup, true)
		drop(t, h, twin, doc(RoleDocumentPath("16")))
		if _, ok := twin.RoleFacts(repo, "16"); !ok {
			t.Error("the facts of role 16 went with its document while a lookup of its name is stored")
		}
		stored(lookup, false)
		drop(t, h, twin, doc(RoleDocumentPath("16")), doc(RoleDocumentPath("17")))
		if _, ok := twin.RoleFacts(repo, "16"); ok {
			t.Error("the facts of role 16 stayed though no document gives them")
		}
		if _, ok := twin.RoleFacts(repo, "17"); !ok {
			t.Error("the facts of the held role 17 went with its document")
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
			twin.SetStored(repo, rows.DocumentKey{Path: DocsDocumentPath("acme", "tools", "1.0.0"), Variant: documentVariant}, tc.docs)
			twin.SetStored(repo, rows.DocumentKey{Path: VersionDocumentPath("acme", "tools", "1.0.0"), Variant: documentVariant}, tc.version)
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

// TestR_ANS_018_WhatARemoteShowsOfARemovedArchiveGoesWithIt: the removal of a cached archive takes the version out of the package list, and
// with the last version what was read from a document that is no longer stored: the upstream's flag of the collection, the facts of the role
// and its README. A stored document keeps what was read from it, a lookup in another spelling of the case too, and a version that stays
// keeps everything. Unit tier against the twin, no data, milliseconds.
func TestR_ANS_018_WhatARemoteShowsOfARemovedArchiveGoesWithIt(t *testing.T) {
	ctx := context.Background()
	lookup := func(owner, name string) rows.DocumentKey {
		return rows.DocumentKey{Path: RoleLookupDocument, Variant: lookupVariant(owner, name)}
	}
	for _, tc := range []struct {
		name                string
		stored              []rows.DocumentKey
		unlisted, held      bool // the lookup was answered again without the role; another version of each stays
		flag, facts, readme bool // what stays
	}{
		{name: "R-ANS-018 no document is stored"},
		{name: "R-ANS-018 another version is held", held: true, flag: true, facts: true, readme: true},
		{name: "R-ANS-018 the collection document is stored", stored: []rows.DocumentKey{{Path: CollectionDocumentPath("acme", "tools"), Variant: documentVariant}}, flag: true},
		{name: "R-ANS-018 a lookup in another spelling is stored", stored: []rows.DocumentKey{lookup("ACME", "Web")}, facts: true},
		{name: "R-ANS-018 the lookup and the content are stored", stored: []rows.DocumentKey{lookup("acme", "web"), {Path: RoleContentDocumentPath("16"), Variant: documentVariant}}, facts: true, readme: true},
		{name: "R-ANS-018 the role's own document is stored", stored: []rows.DocumentKey{{Path: RoleDocumentPath("16"), Variant: documentVariant}}, facts: true},
		{name: "R-ANS-018 only the lookup of another role is stored", stored: []rows.DocumentKey{lookup("acme", "webs")}},
		{name: "R-ANS-018 the stored lookup no longer lists the role", stored: []rows.DocumentKey{lookup("acme", "web")}, unlisted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
			must(twin.SetUpstreamDeprecated(ctx, nil, repo, "acme.tools", true))
			must(twin.PutRoles(ctx, nil, repo, "", []rows.Role{{ID: "16", Owner: "acme", Name: "web"}}))
			must(twin.SetRoleReadme(ctx, nil, repo, "16", rows.RoleReadme{State: rows.RoleReadmeAvailable, HTML: "<p>x</p>"}))
			twin.MarkPackaged(repo, "16")
			if tc.unlisted {
				must(twin.UnlistRoles(ctx, nil, repo, rows.RoleLookup{Owner: "acme", Name: "web"}, nil))
			}
			for _, d := range tc.stored {
				twin.SetStored(repo, d, true)
			}
			versions := map[string]formats.VersionID{}
			must(h.Write(ctx, nil, func(_ formats.Tx, w formats.PackageWriter) error {
				for _, name := range []string{"acme.tools", RolePackage("16")} {
					pkg, _, err := w.EnsureLocked(ctx, h.Ref(), name, name)
					if err != nil {
						return err
					}
					for _, v := range []string{"1.0.0", "2.0.0"} {
						if v == "2.0.0" && !tc.held {
							continue
						}
						id, err := w.InsertVersion(ctx, pkg, formats.NewVersion{Version: v, DisplayVersion: v})
						if err != nil {
							return err
						}
						versions[name+" "+v] = id
					}
				}
				return nil
			}))
			if tc.held {
				must(twin.PutCachedVersion(ctx, nil, rows.VersionRow{RepoID: repo, Name: "acme.tools", Version: "2.0.0"}))
			} else {
				twin.EvictRole(repo, "16")
			}
			must(h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
				return New().OnItemsRemoved(ctx, tx, formats.ItemsEvent{
					Repo: h.Ref(), Reason: "delete", Packages: w, Data: twin,
					Items: []formats.RemovedItem{
						{Item: formats.ItemRef{ID: 7, Path: RoleArchivePath("16", "1.0.0")}, Version: versions[RolePackage("16")+" 1.0.0"]},
						{Item: formats.ItemRef{ID: 8, Path: ArtifactPath("acme", "tools", "1.0.0")}, Version: versions["acme.tools 1.0.0"]},
					},
				})
			}))
			for _, name := range []string{"acme.tools", RolePackage("16")} {
				if _, _, ok := h.VersionRows(name, "1.0.0"); ok {
					t.Errorf("%s 1.0.0 is still listed", name)
				}
				if _, _, ok := h.VersionRows(name, "2.0.0"); ok != tc.held {
					t.Errorf("%s 2.0.0 listed %v, want %v", name, ok, tc.held)
				}
			}
			_, flag, err := twin.CollectionDeprecation(ctx, nil, repo, "acme.tools")
			must(err)
			r, facts := twin.RoleFacts(repo, "16")
			got := []bool{flag, facts, r.Readme.State == rows.RoleReadmeAvailable}
			if want := []bool{tc.flag, tc.facts, tc.readme}; !slices.Equal(got, want) {
				t.Errorf("flag, facts, README stay %v, want %v", got, want)
			}
		})
	}
}

// TestR_ANS_018_ACachedArchivesDocumentationIsFetchedAgain: the documentation that went with an archive is asked for again when the archive
// is cached again, though the version document that announced it is stored still and its fill does not run; not when it is there or known to
// be none, nor for a version nothing announced. Unit tier against the twin, no data, milliseconds.
func TestR_ANS_018_ACachedArchivesDocumentationIsFetchedAgain(t *testing.T) {
	ctx := context.Background()
	st := &ansibletest.Store{}
	var known []rows.Announced
	for _, v := range []string{"1.0.0", "2.0.0", "3.0.0"} {
		known = append(known, rows.Announced{Name: "acme.tools", Version: v, SHA256: [32]byte{1}})
	}
	if _, err := st.RecordAnnounced(ctx, nil, 1, known); err != nil {
		t.Fatal(err)
	}
	if err := st.PutDocs(ctx, nil, 1, "acme.tools", "2.0.0", rows.DocSet{Source: rows.DocSourceUpstream}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDocFetch(ctx, nil, 1, "acme.tools", "3.0.0", rows.DocFetchNone, ""); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"1.0.0", "2.0.0", "3.0.0", "4.0.0"} {
		if err := queueMissingDocs(ctx, nil, st, 1, "acme.tools", v); err != nil {
			t.Fatal(err)
		}
		s, err := st.DocState(ctx, 1, "acme.tools", v)
		if err != nil {
			t.Fatal(err)
		}
		if queued := s.State == rows.DocPending; queued != (v == "1.0.0") {
			t.Errorf("%s: %+v; want only 1.0.0 queued", v, s)
		}
	}
}
