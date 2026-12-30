package files

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// storedFile is a file as the fake store finds it, with digests that differ per algorithm.
func storedFile(path string) items.Item {
	return items.Item{
		ID: 9, Repository: qr("generic-local"), Path: path, Kind: items.KindFile, Size: 1,
		Digest: blob.Digest{0x11}, SHA512: bytes.Repeat([]byte{0x22}, 64), SHA1: bytes.Repeat([]byte{0x33}, 20), MD5: bytes.Repeat([]byte{0x44}, 16),
	}
}

func checksumUpload(path, body string) DeployRequest {
	return DeployRequest{Repo: qr("generic-local"), Path: repository.Cleaned{Path: path}, Body: strings.NewReader(body), ContentLength: int64(len(body))}
}

// TestR_STOR_010_ChecksumFiles: the generic layer answers a checksum file's read from its file and takes its upload as a
// declaration, deciding on the request's path and on the file's. In memory, bytes, milliseconds.
func TestR_STOR_010_ChecksumFiles(t *testing.T) {
	ctx := context.Background()
	t.Run("R-STOR-010 a read of <file>.sha1 where no item lives answers the file's digest, read decided on both paths", func(t *testing.T) {
		acc, st := &access{allow: true}, &store{byPath: map[string]items.Item{"tools/w.bin": storedFile("tools/w.bin")}}
		res, err := service(t, st).Stat(ctx, caller(acc), qr("generic-local"), repository.Cleaned{Path: "tools/w.bin.sha1"})
		if err != nil || res.Sidecar != sidecar.SHA1 || res.Item.Path != "tools/w.bin" {
			t.Fatalf("%+v %v", res, err)
		}
		if got := string(SidecarBody(res)); got != strings.Repeat("33", 20) {
			t.Errorf("body = %q", got)
		}
		if len(acc.decides) != 2 || acc.decides[0].Path != "tools/w.bin.sha1" || acc.decides[1].Path != "tools/w.bin" ||
			acc.decides[1].Actions[0] != authz.Read {
			t.Errorf("decisions = %+v", acc.decides)
		}
	})
	t.Run("R-STOR-010 an item stored at the checksum file's path is served as itself", func(t *testing.T) {
		st := &store{byPath: map[string]items.Item{"w.bin": storedFile("w.bin"), "w.bin.md5": storedFile("w.bin.md5")}}
		res, err := service(t, st).Stat(ctx, caller(&access{allow: true}), qr("generic-local"), repository.Cleaned{Path: "w.bin.md5"})
		// The fake's Usable refuses every object; what matters is that the stored item, not a checksum, was resolved.
		if res.Sidecar != "" || err == nil && res.Item.Path != "w.bin.md5" {
			t.Fatalf("%+v %v", res, err)
		}
	})
	t.Run("R-STOR-010 a checksum file of no file is a 404", func(t *testing.T) {
		st := &store{byPath: map[string]items.Item{}}
		if _, err := service(t, st).Stat(ctx, caller(&access{allow: true}), qr("generic-local"), repository.Cleaned{Path: "w.bin.sha256"}); errs.KindOf(err) != errs.NotFound {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-CUR-003 the checksum file of a stored file the remote's rules refuse is a 404", func(t *testing.T) {
		remote, err := repository.WithRules(repository.Repository{ID: "7", Name: qr("pkg-remote"), Class: repository.Remote, Format: "pkgfmt"}, rc.AllExceptBlocked,
			[]rules.Rule{{Kind: rc.KindSection, Pattern: "@acme/*", Effect: rc.Block}}, rules.Canon{})
		if err != nil {
			t.Fatal(err)
		}
		refused, delivered := "@acme/ui/-/ui-1.0.0.tgz", "@corp/ui/-/ui-1.0.0.tgz"
		st := &store{byPath: map[string]items.Item{refused: storedFile(refused), delivered: storedFile(delivered)}}
		svc, err := New(Options{Items: st, Formats: &keptSeam{}, Repos: repos{"pkg-remote": remote}})
		if err != nil {
			t.Fatal(err)
		}
		if res, err := svc.Stat(ctx, caller(&access{allow: true}), qr("pkg-remote"), repository.Cleaned{Path: refused + ".sha1"}); errs.KindOf(err) != errs.NotFound {
			t.Errorf("a refused file's checksum: %+v %v, want 404", res, err)
		}
		if res, err := svc.Stat(ctx, caller(&access{allow: true}), qr("pkg-remote"), repository.Cleaned{Path: delivered + ".sha1"}); err != nil || res.Sidecar != sidecar.SHA1 {
			t.Errorf("a delivered file's checksum: %+v %v", res, err)
		}
	})
	t.Run("R-STOR-010 a repository whose format answers no checksum files answers 404", func(t *testing.T) {
		st := &store{byPath: map[string]items.Item{"p/-/p-1.tgz": storedFile("p/-/p-1.tgz")}}
		svc, err := New(Options{Items: st, Formats: &packageSeam{}, Repos: repos{"pkg": {ID: "7", Name: qr("pkg"), Class: repository.Local, Format: "pkgfmt"}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Stat(ctx, caller(&access{allow: true}), qr("pkg"), repository.Cleaned{Path: "p/-/p-1.tgz.sha1"}); errs.KindOf(err) != errs.NotFound {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-STOR-010 an upload of <file>.sha1 is a declaration: deploy decided on both paths, recorded on the file's", func(t *testing.T) {
		acc, st := &access{allow: true}, &store{byPath: map[string]items.Item{"w.bin": storedFile("w.bin")}}
		res, err := service(t, st).Deploy(ctx, caller(acc), checksumUpload("w.bin.sha1", strings.Repeat("33", 20)+"  w.bin\n"))
		if err != nil || res.Sidecar == nil || res.Sidecar.Pending || res.Sidecar.File != "w.bin" || st.commit != nil {
			t.Fatalf("%+v %v", res, err)
		}
		if st.sidecar == nil || st.sidecar.File != "w.bin" || st.sidecar.Algorithm != sidecar.SHA1 || hex.EncodeToString(st.sidecar.Digest) != strings.Repeat("33", 20) {
			t.Fatalf("declared %+v", st.sidecar)
		}
		var paths []string
		for _, d := range acc.decides {
			paths = append(paths, d.Path+":"+string(d.Actions[0]))
		}
		if strings.Join(paths, ",") != "w.bin.sha1:deploy,w.bin:deploy,w.bin:deploy" {
			t.Errorf("decisions = %v", paths)
		}
		if len(acc.recorded) != 1 || acc.recorded[0].Path != "w.bin" {
			t.Errorf("recorded = %+v", acc.recorded)
		}
	})
	t.Run("R-STOR-010 an upload of a checksum file before its file is pending", func(t *testing.T) {
		st := &store{byPath: map[string]items.Item{}}
		res, err := service(t, st).Deploy(ctx, caller(&access{allow: true}), checksumUpload("w.bin.md5", strings.Repeat("ab", 16)))
		if err != nil || res.Sidecar == nil || !res.Sidecar.Pending || res.Sidecar.TTL != defaultSidecarTTL {
			t.Fatalf("%+v %v", res, err)
		}
	})
	t.Run("R-STOR-010 a body that is no digest is 400 checksum_invalid and declares nothing", func(t *testing.T) {
		st := &store{byPath: map[string]items.Item{"w.bin": storedFile("w.bin")}}
		_, err := service(t, st).Deploy(ctx, caller(&access{allow: true}), checksumUpload("w.bin.sha256", "not a digest"))
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != errs.CodeChecksumInvalid || st.sidecar != nil {
			t.Fatalf("err = %v, declared %+v", err, st.sidecar)
		}
		_, err = service(t, st).Deploy(ctx, caller(&access{allow: true}), checksumUpload("w.bin.sha256", strings.Repeat("a", sidecar.MaxBody+1)))
		if errs.KindOf(err) != errs.TooLarge || st.sidecar != nil {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-STOR-010 an item stored at the checksum file's path is replaced as any file", func(t *testing.T) {
		st := &store{byPath: map[string]items.Item{"w.bin.sha1": storedFile("w.bin.sha1")}}
		res, err := service(t, st).Deploy(ctx, caller(&access{allow: true, overwrite: true}), checksumUpload("w.bin.sha1", "x"))
		if err != nil || res.Sidecar != nil || st.commit == nil || st.sidecar != nil {
			t.Fatalf("%+v %v", res, err)
		}
	})
	t.Run("R-STOR-010 a file's commit checks the checksum files sent before it", func(t *testing.T) {
		st := &store{byPath: map[string]items.Item{}}
		if _, err := service(t, st).Deploy(ctx, caller(&access{allow: true}), upload("tools/w.bin")); err != nil {
			t.Fatal(err)
		}
		if len(st.applied) != 1 || st.applied[0] != "tools/w.bin" {
			t.Errorf("applied = %v", st.applied)
		}
	})
	t.Run("R-GENERIC-002 the UI's upload of a name over the bound, its ending counted, is refused before the body is spooled", func(t *testing.T) {
		st := &store{byPath: map[string]items.Item{}} // the fake takes every path: a refusal is the deploy's own
		req := checksumUpload(strings.Repeat("a", repository.MaxSegmentBytes)+".sha1", "notes")
		req.Literal = true
		_, err := service(t, st).Deploy(ctx, caller(&access{allow: true}), req)
		if e, _ := errs.As(err); e == nil || e.Code != errs.CodeInvalidPath || st.commit != nil {
			t.Fatalf("%v, committed %v; want invalid_path and no commit", err, st.commit != nil)
		}
	})
	t.Run("R-STOR-010 the UI's upload of a name like a checksum file stores the file", func(t *testing.T) {
		st := &store{byPath: map[string]items.Item{}}
		req := checksumUpload("w.bin.sha1", "notes, not a digest")
		req.Literal = true
		res, err := service(t, st).Deploy(ctx, caller(&access{allow: true}), req)
		if err != nil || res.Sidecar != nil || st.commit == nil || st.commit.Path.Path != "w.bin.sha1" || st.sidecar != nil {
			t.Fatalf("%+v %v", res, err)
		}
	})
}
