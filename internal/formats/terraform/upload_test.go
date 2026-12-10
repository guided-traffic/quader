package terraform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// problemCode reads the code of a problem document.
func problemCode(t *testing.T, r *formattest.Response) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(r.Body.Bytes(), &p)
	return p.Code
}

// TestR_TF_004_APublish: a publish answers 201 with the address as written, the stored version, the SHA-256 and the archive's type; the
// same bytes again answer 200, other bytes 409 terraform_version_exists, a deleted number 409 terraform_version_deleted, and a restore
// from the trash gives the number back (R-TF-003, R-TF-004, R-TF-011).
func TestR_TF_004_APublish(t *testing.T) {
	h := formattest.NewHost(Format{}, hostOptions())
	up := func(path, file string) *formattest.Response {
		t.Helper()
		r, err := put(h, path, fixture(file))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	sum := sha256.Sum256(fixture("module.tar.gz"))
	r := up("upload/modules/Acme/Network/aws/v1.0.0", "module.tar.gz")
	want := `{"namespace":"Acme","name":"Network","system":"aws","version":"1.0.0","sha256":"` + hex.EncodeToString(sum[:]) + `","archive":"tar.gz"}`
	if r.Code != http.StatusCreated || r.Body.String() != want {
		t.Fatalf("first publish: %d %s", r.Code, r.Body.String())
	}
	if _, found, _ := h.Items().Stat(context.Background(), h.Ref(), formats.Path{Path: ArchivePath("acme/network/aws", "1.0.0", ArchiveTarGz)}); !found {
		t.Fatal("the archive is not stored at its canonical path")
	}
	if r := up("upload/modules/acme/network/aws/1.0.0", "module.tar.gz"); r.Code != http.StatusOK {
		t.Errorf("the same bytes again: %d %s", r.Code, r.Body.String())
	}
	if r := up("upload/modules/acme/network/aws/1.0.0", "module-v2.tar.gz"); r.Code != http.StatusConflict || problemCode(t, r) != CodeVersionExists {
		t.Errorf("other bytes: %d %s", r.Code, r.Body.String())
	}
	if r := up("upload/modules/acme/network/aws/1.0.0", "module.zip"); r.Code != http.StatusConflict || problemCode(t, r) != CodeVersionExists {
		t.Errorf("the same number as a zip: %d %s", r.Code, r.Body.String())
	}
	ctx := context.Background()
	path := ArchivePath("acme/network/aws", "1.0.0", ArchiveTarGz)
	if err := h.Remove(ctx, nil, "trash", path); err != nil {
		t.Fatal(err)
	}
	if r := up("upload/modules/acme/network/aws/1.0.0", "module.tar.gz"); r.Code != http.StatusConflict || problemCode(t, r) != CodeVersionDeleted {
		t.Errorf("a deleted number: %d %s", r.Code, r.Body.String())
	}
	if err := h.Restore(ctx, nil, path); err != nil {
		t.Fatal(err)
	}
	if dead, _ := h.FormatData(ID).(*memStore).Tombstoned(ctx, nil, h.Ref().ID, "acme/network/aws", "1.0.0"); dead {
		t.Error("the restore left the tombstone")
	}
}

// TestR_TF_004_TheRefusalsOfAPublish: a name or a version outside the grammars and an archive that breaks a rule answer 422 with the
// code of the rule, and nothing is stored.
func TestR_TF_004_TheRefusalsOfAPublish(t *testing.T) {
	h := formattest.NewHost(Format{}, hostOptions())
	for _, c := range []struct {
		path, file, code string
	}{
		{"upload/modules/acme/net.work/aws/1.0.0", "module.tar.gz", CodeInvalidName},
		{"upload/modules/acme/network/AWS/1.0.0", "module.tar.gz", CodeInvalidName},
		{"upload/modules/acme/network/aws/1.0", "module.tar.gz", CodeInvalidVersion},
		{"upload/modules/acme/network/aws/1.0.0+build.1", "module.tar.gz", CodeInvalidVersion},
		{"upload/modules/acme/network/aws/1.0.0", "no-root-config.tar.gz", CodeInvalidArchive},
		{"upload/modules/acme/network/aws/1.0.0", "symlink.zip", CodeInvalidArchive},
	} {
		r, err := put(h, c.path, fixture(c.file))
		if err != nil {
			t.Fatal(err)
		}
		if r.Code != http.StatusUnprocessableEntity || problemCode(t, r) != c.code || r.Header().Get("Content-Type") != errs.ProblemContentType {
			t.Errorf("%s with %s: %d %s, want 422 %s", c.path, c.file, r.Code, r.Body.String(), c.code)
		}
	}
	for _, typ := range []string{ArchiveTarGz, ArchiveZip} {
		if _, found, _ := h.Items().Stat(context.Background(), h.Ref(), formats.Path{Path: ArchivePath("acme/network/aws", "1.0.0", typ)}); found {
			t.Errorf("an archive of type %s is stored after the refusals", typ)
		}
	}
}
