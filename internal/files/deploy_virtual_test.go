package files

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// virtualService is the files service over a virtual repository of a format whose members are of every format: files-all writes to
// generic-local, files-pkg to pkg-local (a format with a protocol of its own), files-none has no deploy target and files-off one that
// is disabled.
func virtualService(t *testing.T, st *store) *Service {
	t.Helper()
	generic := repository.Repository{ID: "5", Name: qr("generic-local"), Class: repository.Local, Format: "generic"}
	pkg := repository.Repository{ID: "7", Name: qr("pkg-local"), Class: repository.Local, Format: "pkgfmt"}
	off := repository.Repository{ID: "8", Name: qr("off-local"), Class: repository.Local, Format: "generic", Disabled: true}
	virtual := func(key string, target *repository.Repository) repository.Repository {
		v := repository.Repository{ID: "9", Name: qr(key), Class: repository.Virtual, Format: "filesfmt"}
		return repository.Assemble(v, []repository.Repository{generic, pkg, off}, target, 0)
	}
	svc, err := New(Options{Items: st, Formats: &packageSeam{}, Repos: repos{
		"generic-local": generic, "pkg-local": pkg, "off-local": off,
		"files-all": virtual("files-all", &generic), "files-pkg": virtual("files-pkg", &pkg),
		"files-none": virtual("files-none", nil), "files-off": virtual("files-off", &off),
	}})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func throughVirtual(key, path string) DeployRequest {
	req := upload(path)
	req.Repo = qr(key)
	return req
}

func TestR_REPO_021_ADeployThroughAVirtualRepositoryIsItsTargetsWrite(t *testing.T) {
	ctx := context.Background()
	t.Run("R-REPO-021 R-AUTHZ-009 the file is stored in the target and every decision is on the virtual address", func(t *testing.T) {
		acc, st := &access{allow: true}, &store{}
		res, err := virtualService(t, st).Deploy(ctx, caller(acc), throughVirtual("files-all", "up/x.bin"))
		if err != nil {
			t.Fatal(err)
		}
		if st.commit == nil || st.commit.Repo.Name != qr("generic-local") || res.Repo != qr("generic-local") || !res.Created {
			t.Fatalf("committed to %+v, answered %v", st.commit, res.Repo)
		}
		if len(acc.decides) == 0 || slices.ContainsFunc(acc.decides, func(c authz.Coordinate) bool { return c.Repository != qr("files-all") }) {
			t.Fatalf("decisions %+v, want every one on files-all", acc.decides)
		}
		if len(acc.recorded) != 1 || acc.recorded[0].Repository != qr("files-all") {
			t.Fatalf("recorded %+v", acc.recorded)
		}
	})
	t.Run("R-REPO-021 a local repository's deploy names itself", func(t *testing.T) {
		res, err := virtualService(t, &store{}).Deploy(ctx, caller(&access{allow: true}), throughVirtual("generic-local", "up/x.bin"))
		if err != nil || res.Repo != qr("generic-local") {
			t.Fatalf("answered %v, %v", res.Repo, err)
		}
	})
	t.Run("R-EP-014 the path is decided on the coordinate the target's format gives it, and the target's format answers", func(t *testing.T) {
		acc, st := &access{allow: true}, &store{}
		_, err := virtualService(t, st).Deploy(ctx, caller(acc), throughVirtual("files-pkg", "ui/-/ui-1.0.0.tgz"))
		if e, ok := errs.As(err); !ok || e.Kind != errs.Conflict {
			t.Fatalf("err = %v, want the 409 of a format with a protocol of its own", err)
		}
		if len(acc.decides) != 1 || acc.decides[0].Package != "ui" || acc.decides[0].Version != "1.0.0" || st.commit != nil {
			t.Fatalf("decisions %+v, committed %v", acc.decides, st.commit != nil)
		}
	})
	t.Run("R-STOR-010 a checksum file through the virtual repository is declared in the target", func(t *testing.T) {
		st := &store{}
		req := throughVirtual("files-all", "up/x.bin.sha256")
		req.Body = strings.NewReader(strings.Repeat("ab", 32))
		res, err := virtualService(t, st).Deploy(ctx, caller(&access{allow: true}), req)
		if err != nil {
			t.Fatal(err)
		}
		if st.sidecar == nil || st.sidecar.Repo.Name != qr("generic-local") || res.Sidecar == nil || res.Repo != qr("generic-local") {
			t.Fatalf("declared %+v, answered %v", st.sidecar, res.Repo)
		}
	})
	t.Run("R-REPO-021 without a target the write is 405 no_deploy_target and stores nothing", func(t *testing.T) {
		st := &store{}
		_, err := virtualService(t, st).Deploy(ctx, caller(&access{allow: true}), throughVirtual("files-none", "up/x.bin"))
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.MethodNotAllowed || e.Code != errs.CodeNoDeployTarget || !slices.Equal(e.Allow, []string{"GET", "HEAD"}) || st.commit != nil {
			t.Fatalf("err = %v, committed %v", err, st.commit != nil)
		}
	})
	t.Run("R-REPO-021 a disabled target is 404 repository_disabled", func(t *testing.T) {
		st := &store{}
		_, err := virtualService(t, st).Deploy(ctx, caller(&access{allow: true}), throughVirtual("files-off", "up/x.bin"))
		if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound || e.Code != errs.CodeRepositoryDisabled || st.commit != nil {
			t.Fatalf("err = %v, committed %v", err, st.commit != nil)
		}
	})
}
