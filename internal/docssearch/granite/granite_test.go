package granite

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestR_AGENT_017_TheModelIsPinnedByRevisionAndChecksums: model.sums names granite's repository, a revision of 40 hex digits and a
// SHA-256 for the graph, the tokenizer and the licence; the index records the repository at that revision with 384 dimensions, and
// Verify names a file that is missing or differs.
func TestR_AGENT_017_TheModelIsPinnedByRevisionAndChecksums(t *testing.T) {
	p := Pinned()
	if p.Repository != "ibm-granite/granite-embedding-97m-multilingual-r2" {
		t.Errorf("repository %q", p.Repository)
	}
	if m := p.Model(); m.Name != p.Repository+"@"+p.Revision || m.Dimensions != 384 {
		t.Errorf("model %+v", m)
	}
	files := map[string]string{}
	for _, f := range p.Files {
		files[f.Path] = f.SHA256
	}
	for _, want := range []string{onnxFile, "tokenizer.json", "LICENSE"} {
		if len(files[want]) != 64 {
			t.Errorf("no SHA-256 of %s", want)
		}
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("not the licence"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := p.Verify(dir)
	if err == nil || !strings.Contains(err.Error(), "LICENSE has the SHA-256") || !strings.Contains(err.Error(), onnxFile) {
		t.Errorf("Verify: %v", err)
	}
	if p.License != "Apache-2.0" {
		t.Errorf("license %q", p.License)
	}
	rev := "revision " + strings.Repeat("0", 40) + "\n"
	file := strings.Repeat("a", 64) + "  f\n"
	for _, bad := range []string{
		"repository a/b\nrevision 0123\nlicense MIT\n" + file,
		"repository a/b\n" + rev + "license MIT\n" + strings.Repeat("a", 64) + "  ../f\n",
		"repository a/b\n" + rev + "license MIT\nsomething else\n",
		"repository a/b\n" + rev + file,
		"repository a\n" + rev + "license MIT\n" + file,
		"repository a/b\n" + rev + "license MIT OR GPL\n" + file,
	} {
		if _, err := parseSums(bad); err == nil {
			t.Errorf("parseSums took %q", bad)
		}
	}
}

// TestR_AGENT_017_TheImagesSBOMNamesTheModel: the model's SPDX document, which the image carries for its SBOM, names the repository at
// the pinned revision with its licence, its one CPE and its package URL, dated as given, and every pinned file with its SHA-256; the
// release job's tools/sbom-generator/model-refs.sh, which asserts them in the attestation, derives the same two names from model.sums.
func TestR_AGENT_017_TheImagesSBOMNamesTheModel(t *testing.T) {
	p := Pinned()
	created := time.Date(2026, 12, 16, 12, 1, 31, 0, time.FixedZone("CET", 3600))
	b, err := p.SPDX(created)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		SPDXVersion  string `json:"spdxVersion"`
		CreationInfo struct {
			Created string `json:"created"`
		} `json:"creationInfo"`
		Packages []struct {
			Name, VersionInfo, LicenseDeclared string
			ExternalRefs                       []struct {
				ReferenceType, ReferenceLocator string
			}
		} `json:"packages"`
		Files []struct {
			FileName  string
			Checksums []struct{ Algorithm, ChecksumValue string }
		} `json:"files"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.SPDXVersion != "SPDX-2.3" || doc.CreationInfo.Created != "2026-12-16T11:01:31Z" || len(doc.Packages) != 1 {
		t.Fatalf("document %s", b)
	}
	pkg := doc.Packages[0]
	purl := "pkg:huggingface/ibm-granite/granite-embedding-97m-multilingual-r2@" + p.Revision
	cpe := "cpe:2.3:a:ibm-granite:granite-embedding-97m-multilingual-r2:" + p.Revision + ":*:*:*:*:*:*:*"
	refs := map[string]string{}
	for _, r := range pkg.ExternalRefs {
		refs[r.ReferenceType] = r.ReferenceLocator
	}
	// The CPE is the document's own, so syft guesses none for the package.
	if pkg.Name != p.Repository || pkg.VersionInfo != p.Revision || pkg.LicenseDeclared != "Apache-2.0" ||
		len(pkg.ExternalRefs) != 2 || refs["purl"] != purl || refs["cpe23Type"] != cpe {
		t.Errorf("package %+v", pkg)
	}
	out, err := exec.Command("bash", filepath.Join("..", "..", "..", "tools", "sbom-generator", "model-refs.sh"), "model.sums").Output()
	if err != nil || string(out) != p.PURL()+"\n"+p.CPE()+"\n" || p.PURL() != purl || p.CPE() != cpe {
		t.Errorf("model-refs.sh printed %q (%v), Pin %s %s", out, err, p.PURL(), p.CPE())
	}
	sums := map[string]string{}
	for _, f := range doc.Files {
		if len(f.Checksums) == 1 && f.Checksums[0].Algorithm == "SHA256" {
			sums[f.FileName] = f.Checksums[0].ChecksumValue
		}
	}
	for _, f := range p.Files {
		if sums["./model/"+f.Path] != f.SHA256 {
			t.Errorf("the document gives %s the SHA-256 %q, model.sums %s", f.Path, sums["./model/"+f.Path], f.SHA256)
		}
	}
}

// TestR_AGENT_017_TheModelRunsAsItsCardSays loads the real model from QUADER_DOCS_SEARCH_MODEL (a directory with the files of
// model.sums) and checks the card's example. CI has no model and skips it; the release's index build and every start of serve run the
// same check (CheckCard), so a model that does not run as its card says never reaches an index.
func TestR_AGENT_017_TheModelRunsAsItsCardSays(t *testing.T) {
	dir := os.Getenv("QUADER_DOCS_SEARCH_MODEL")
	if dir == "" {
		t.Skip("QUADER_DOCS_SEARCH_MODEL names no model directory")
	}
	e, err := Load(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := e.Close(); err != nil {
			t.Error(err)
		}
	}()
	worst, err := CheckCard(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("largest difference from the card: %.4f", worst)
}
