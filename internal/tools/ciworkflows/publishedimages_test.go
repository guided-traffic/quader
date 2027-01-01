package ciworkflows

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// publishedImageScans are the images build.yml pushes, each with the reference the job container-scan builds and scans, and the target
// that builds it. The docs search's database is PostgreSQL's publisher's image and a directory of data (its base's pin is scanned by
// upstream-image-scan, which holds nothing back, Q-ARCH-596).
var publishedImageScans = map[string]struct{ ref, build string }{
	"quader":         {"quader:scan", "make image IMAGE=quader:scan"},
	"quader-bastion": {"quader-bastion:scan", "make image-bastion IMAGE_BASTION=quader-bastion:scan"},
	"quader-docs":    {"quader-docs:scan", "make image-docs IMAGE_DOCS=quader-docs:scan"},
	"quader-docs-search": {
		"quader-docs-search:scan", "make image-docs-search-program IMAGE_DOCS_SEARCH=quader-docs-search:scan",
	},
	"quader-docs-search-postgres": {"$DOCS_SEARCH_POSTGRES_IMAGE", ""},
}

// TestEveryPublishedImageIsScannedBeforeTheRelease (R-HA-047): each image build.yml pushes has a scan in container-scan that fails the
// job, which Semantic Release needs, and a report of it; the docs search's is scanned without its model, so the released image may
// differ from the scanned one by data files alone. One failed scan hides no other. Milliseconds, the files only.
func TestEveryPublishedImageIsScannedBeforeTheRelease(t *testing.T) {
	t.Parallel()
	all := loadWorkflows(t)
	release := all["release.yml"]
	pushed := map[string]bool{}
	name := regexp.MustCompile(`\bname=guidedtraffic/([a-z-]+)\b.*\bpush=true\b`)
	for _, j := range all["build.yml"].Jobs {
		for _, s := range j.Steps {
			if m := name.FindStringSubmatch(s.With["outputs"]); m != nil {
				pushed[m[1]] = true
			} else if strings.Contains(s.With["outputs"], "push=true") || s.With["push"] == "true" {
				t.Errorf("build.yml step %q pushes an image this test does not read", s.Name)
			}
		}
	}
	for image := range pushed {
		if _, ok := publishedImageScans[image]; !ok {
			t.Errorf("build.yml pushes guidedtraffic/%s, which no scan reads before the release", image)
		}
	}

	var needs []string
	semantic := release.Jobs["semantic-release"]
	if err := semantic.Needs.Decode(&needs); err != nil || !slices.Contains(needs, "container-scan") {
		t.Errorf("semantic-release needs %v (%v), not container-scan", needs, err)
	}
	gate := release.Jobs["container-scan"].Steps
	for image, scan := range publishedImageScans {
		if !pushed[image] {
			t.Errorf("build.yml pushes no guidedtraffic/%s any more: take it out of this table", image)
		}
		if scan.build == "" {
			if !slices.ContainsFunc(release.Jobs["upstream-image-scan"].Steps, func(s step) bool { given, ok := imageScan(s); return ok && given["IMAGE"] == scan.ref }) {
				t.Errorf("upstream-image-scan does not scan %s, the base of guidedtraffic/%s", scan.ref, image)
			}
			continue
		}
		built := slices.IndexFunc(gate, func(s step) bool { return strings.TrimSpace(s.Run) == scan.build })
		table, sarif := -1, -1
		for i, s := range gate {
			given, ok := imageScan(s)
			if !ok || given["IMAGE"] != scan.ref {
				continue
			}
			switch {
			case isGateScan(given):
				table = i
			case isReportScan(given):
				sarif = i
			}
			if first := image == "quader" && table == i; !first && s.If != "always() && steps.trivy_install.outcome == 'success'" {
				t.Errorf("container-scan step %q runs if %q: a failed scan before it hides its findings", s.Name, s.If)
			}
		}
		if built < 0 || table < built || sarif < built {
			t.Errorf("container-scan does not run %q and then scan %s as the gate and for the report", scan.build, scan.ref)
		}
	}
}

// R-VULN-057: before a release, the scanner's start and a whole scan run with the quader-grype of the built image, not with a build of its
// own that may link other libraries (one with cgo does); and that build, which cmd/quader-grype's test of its readers stands for, has no
// cgo. Milliseconds, the files only.
func TestR_VULN_057_TheShippedGrypeAnalyserIsTestedBeforeTheRelease(t *testing.T) {
	t.Parallel()
	gate := loadWorkflows(t)["release.yml"].Jobs["container-scan"].Steps
	built := slices.IndexFunc(gate, func(s step) bool { return strings.TrimSpace(s.Run) == publishedImageScans["quader"].build })
	tested := slices.IndexFunc(gate, func(s step) bool { return strings.TrimSpace(s.Run) == "make test-analysers GRYPE_IMAGE=quader:scan" })
	if built < 0 || tested < built {
		t.Errorf("container-scan builds quader:scan in step %d and runs the analyser of that image in step %d", built, tested)
	}
	build := strings.Join(stageLines(t, readRepoFile(t, "Containerfile"), "grype-build"), "\n")
	if !strings.Contains(build, "RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build ") {
		t.Error("the Containerfile's stage grype-build does not build without cgo")
	}
}

// The docs search's released image is the scanned one, docs-search-program, and data: the model's files and their SPDX document.
func TestTheDocsSearchImageAddsDataAloneToTheScannedOne(t *testing.T) {
	t.Parallel()
	lines := stageLines(t, readRepoFile(t, "Containerfile"), "docs-search")
	if lines[0] != "FROM docs-search-program AS docs-search" {
		t.Errorf("the stage docs-search begins with %q, not with the scanned stage", lines[0])
	}
	data := regexp.MustCompile(`^COPY --from=docs-search-(model|indexer) /\S+ /usr/share/quader-docs-search/model(\.spdx\.json)?$`)
	copies := 0
	for _, l := range lines[1:] {
		if l = strings.TrimSpace(l); l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if !data.MatchString(l) {
			t.Errorf("the stage docs-search adds more than the model's data to the scanned image: %q", l)
			continue
		}
		copies++
	}
	if copies != 2 {
		t.Errorf("the stage docs-search copies %d sources, want the model and its SPDX document", copies)
	}
}
