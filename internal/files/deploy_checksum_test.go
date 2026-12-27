package files

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// byChecksum is a service over st whose deploy by checksum is on with at most 7 candidates, and the request of form mode for the
// content st stores: generic-other (id 7) holds it at shared/widget.bin.
func byChecksum(t *testing.T, st *store, mode ChecksumMode, enabled bool) (*Service, DeployRequest) {
	t.Helper()
	st.stored.SHA256[0], st.stored.SHA512[0], st.stored.Size = 0xAB, 0xCD, 6
	st.referrers = []items.Referrer{{RepoID: 7, Path: "shared/widget.bin"}}
	st.byPath = map[string]items.Item{"shared/widget.bin": {Path: "shared/widget.bin", ID: 41, Repository: qr("generic-other"), Kind: items.KindFile, Digest: st.stored.SHA256, Size: 6}}
	svc, err := New(Options{Items: st, Repos: repos{
		"generic-local": {ID: "5", Name: qr("generic-local"), Class: repository.Local, Format: "generic"},
		"generic-other": {ID: "7", Name: qr("generic-other"), Class: repository.Local, Format: "generic"},
	}, DeployByChecksum: config.StorageDeployByChecksum{Enabled: enabled, MaxCandidates: 7}})
	if err != nil {
		t.Fatal(err)
	}
	req := DeployRequest{
		Repo: qr("generic-local"), Path: repository.Cleaned{Path: "copy/widget.bin"}, Body: strings.NewReader(""), ByChecksum: mode,
		Expect: items.Expected{SHA256: st.stored.SHA256[:]},
	}
	if mode == ChecksumTransparent {
		req.Body, req.ContentLength = strings.NewReader("widget"), 6
	}
	return svc, req
}

// code is the problem code of err, "" for none.
func code(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

func TestR_STOR_008_DeployByChecksum(t *testing.T) {
	ctx := context.Background()
	t.Run("R-STOR-008 the explicit form links the stored blob, checked for read on a listing of the referencing file, without a body", func(t *testing.T) {
		acc, st := &access{allow: true}, &store{}
		svc, req := byChecksum(t, st, ChecksumExplicit, true)
		res, err := svc.Deploy(ctx, caller(acc), req)
		if err != nil || !res.Created || st.linked == nil || st.commit != nil {
			t.Fatalf("res %+v, err %v, linked %v, uploaded %v", res, err, st.linked != nil, st.commit != nil)
		}
		if st.linked.Spooled.Size != 6 || st.linked.Origin != items.OriginUpload || st.linked.Path.Path != "copy/widget.bin" {
			t.Errorf("linked commit = %+v", st.linked)
		}
		if st.limit != 7 {
			t.Errorf("the candidates asked = %d, want max_candidates 7", st.limit)
		}
		if len(acc.paths) == 0 || acc.paths[0] != "read:it/generic-other" {
			t.Errorf("the read of the reference was not asked of the holder: %v", acc.paths)
		}
		if len(acc.recorded) != 1 || acc.recorded[0].Path != "copy/widget.bin" {
			t.Errorf("the allowed write was not recorded: %+v", acc.recorded)
		}
	})
	t.Run("R-STOR-008 a reference the caller may not list answers exactly as unknown content", func(t *testing.T) {
		st := &store{}
		svc, req := byChecksum(t, st, ChecksumExplicit, true)
		_, hidden := svc.Deploy(ctx, caller2(&readAccess{access: &access{allow: true}, hide: "shared/"}), req)
		unknown := req
		unknown.Expect = items.Expected{SHA256: make([]byte, 32)}
		_, missing := svc.Deploy(ctx, caller(&access{allow: true}), unknown)
		if code(hidden) != errs.CodeContentNotFound || hidden.Error() != missing.Error() {
			t.Errorf("hidden: %v; unknown: %v", hidden, missing)
		}
		if st.linked != nil || st.commit != nil {
			t.Error("a refused deploy by checksum stored a file")
		}
	})
	t.Run("R-STOR-008 a sha-512 member that differs from the stored content's is unknown content", func(t *testing.T) {
		st := &store{}
		svc, req := byChecksum(t, st, ChecksumExplicit, true)
		req.Expect.SHA512 = make([]byte, 64)
		if _, err := svc.Deploy(ctx, caller(&access{allow: true}), req); code(err) != errs.CodeContentNotFound {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("R-STOR-008 the explicit form needs a SHA-256, no body and a file's path", func(t *testing.T) {
		st := &store{}
		svc, req := byChecksum(t, st, ChecksumExplicit, true)
		noDigest := req
		noDigest.Expect = items.Expected{}
		body := req
		body.Body, body.ContentLength = strings.NewReader("x"), -1
		folder := req
		folder.Path = repository.Cleaned{Path: "copy", Folder: true}
		for name, r := range map[string]DeployRequest{"no sha-256": noDigest, "a body": body, "a folder": folder} {
			if _, err := svc.Deploy(ctx, caller(&access{allow: true}), r); errs.KindOf(err) != errs.Invalid {
				t.Errorf("%s: err = %v", name, err)
			}
		}
	})
	t.Run("R-STOR-008 every rule of a plain deploy holds: the upload limit and the decision of the target", func(t *testing.T) {
		st := &store{}
		svc, req := byChecksum(t, st, ChecksumExplicit, true)
		limited, err := New(Options{Items: st, Repos: repos{
			"generic-local": {ID: "5", Name: qr("generic-local"), Class: repository.Local, Format: "generic", Config: []byte(`{"storage":{"maxUploadSize":5}}`)},
			"generic-other": {ID: "7", Name: qr("generic-other"), Class: repository.Local, Format: "generic"},
		}, DeployByChecksum: config.StorageDeployByChecksum{Enabled: true}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := limited.Deploy(ctx, caller(&access{allow: true}), req); errs.KindOf(err) != errs.TooLarge {
			t.Errorf("above the repository's upload limit: %v", err)
		}
		if _, err := svc.Deploy(ctx, caller(&access{allow: false}), req); errs.KindOf(err) != errs.NotFound || code(err) == errs.CodeContentNotFound {
			t.Errorf("a caller without deploy: %v", err)
		}
		if st.linked != nil {
			t.Error("a refused deploy linked the content")
		}
	})
	t.Run("R-STOR-008 the transparent form links before the body is read, and uploads the body when it cannot", func(t *testing.T) {
		st := &store{}
		svc, req := byChecksum(t, st, ChecksumTransparent, true)
		if res, err := svc.Deploy(ctx, caller(&access{allow: true}), req); err != nil || !res.Created || st.linked == nil || st.commit != nil {
			t.Fatalf("res %+v, err %v", res, err)
		}
		if rest, _ := req.Body.(*strings.Reader); rest.Len() != 6 {
			t.Errorf("%d bytes of the body were read", 6-rest.Len())
		}
		for name, change := range map[string]func(*DeployRequest){
			"the reference hidden": func(*DeployRequest) {},
			"another length":       func(r *DeployRequest) { r.ContentLength = 7 },
		} {
			st := &store{}
			svc, req := byChecksum(t, st, ChecksumTransparent, true)
			change(&req)
			var c Caller
			if name == "the reference hidden" {
				c = caller2(&readAccess{access: &access{allow: true}, hide: "shared/"})
			} else {
				c = caller(&access{allow: true})
			}
			if _, err := svc.Deploy(ctx, c, req); err != nil || st.linked != nil || st.commit == nil {
				t.Errorf("%s: err %v, linked %v, uploaded %v", name, err, st.linked != nil, st.commit != nil)
			}
		}
	})
	t.Run("R-STOR-008 storage.deploy_by_checksum.enabled false: the explicit form finds nothing, the transparent form uploads", func(t *testing.T) {
		st := &store{}
		svc, req := byChecksum(t, st, ChecksumExplicit, false)
		if _, err := svc.Deploy(ctx, caller(&access{allow: true}), req); code(err) != errs.CodeContentNotFound {
			t.Errorf("explicit: %v", err)
		}
		st2 := &store{}
		svc2, req2 := byChecksum(t, st2, ChecksumTransparent, false)
		if _, err := svc2.Deploy(ctx, caller(&access{allow: true}), req2); err != nil || st2.linked != nil || st2.commit == nil {
			t.Errorf("transparent: err %v, linked %v", err, st2.linked != nil)
		}
	})
}

// TestR_STOR_015_ADeployByChecksumIsADownloadOfItsSource: a linked deploy gives the caller the content of the file it was decided on, so
// it is recorded as a download of that file by the caller, once and after the commit; a deploy that gives the caller nothing records none.
func TestR_STOR_015_ADeployByChecksumIsADownloadOfItsSource(t *testing.T) {
	for name, mode := range map[string]ChecksumMode{"explicit": ChecksumExplicit, "transparent": ChecksumTransparent} {
		t.Run(name, func(t *testing.T) {
			st := &store{}
			svc, req := byChecksum(t, st, mode, true)
			c := caller(&access{allow: true})
			c.Actor, c.Source = audit.Actor{Kind: "user", ID: "u-1", Name: "ci"}, audit.Source{ClientAddr: "192.0.2.7"}
			c.Subject.Endpoint = "default"
			if _, err := svc.Deploy(t.Context(), c, req); err != nil || len(st.served) != 1 {
				t.Fatalf("err %v, downloads %+v", err, st.served)
			}
			e := st.served[0]
			if e.Item.ID != 41 || e.Item.Repository != qr("generic-other") || e.Item.Path != "shared/widget.bin" || e.Item.Digest != st.stored.SHA256 {
				t.Errorf("the download is of %+v, want the file the deploy was decided on", e.Item)
			}
			if e.Actor != c.Actor || e.Source != c.Source || e.Endpoint != "default" || !e.CountStats || e.Delivery != "" {
				t.Errorf("the download %+v", e)
			}
		})
	}
	for name, change := range map[string]func(*store, *access){
		"the content is at the path already": func(st *store, _ *access) { st.identical = true },
		"the commit fails":                   func(st *store, _ *access) { st.linkErr = errs.E(errs.Unavailable, errs.CodeUnavailable, "no database") },
		"the blob was collected meanwhile":   func(st *store, _ *access) { st.linkErr = errs.E(errs.NotFound, errs.CodeNotFound, "gone") },
		"the target is refused":              func(_ *store, a *access) { a.allow = false },
		"the file holds other content meanwhile": func(st *store, _ *access) {
			st.byPath["shared/widget.bin"] = items.Item{Path: "shared/widget.bin", Kind: items.KindFile}
		},
	} {
		t.Run(name, func(t *testing.T) {
			st, acc := &store{}, &access{allow: true}
			svc, req := byChecksum(t, st, ChecksumExplicit, true)
			change(st, acc)
			_, err := svc.Deploy(t.Context(), caller(acc), req)
			if len(st.served) != 0 || (err == nil) != st.identical {
				t.Errorf("err %v, downloads %+v", err, st.served)
			}
		})
	}
}
