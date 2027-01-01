package ciworkflows

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// nightlyImageRows are the rows of .github/scripts/nightly-images.sets: the names (job keys and sets) that use each image, and under
// "none" those that use none.
func nightlyImageRows(t *testing.T) map[string][]string {
	t.Helper()
	rows := map[string][]string{}
	for _, l := range strings.Split(readRepoFile(t, filepath.Join(".github", "scripts", "nightly-images.sets")), "\n") {
		if words := strings.Fields(l); len(words) > 1 && !strings.HasPrefix(l, "#") {
			rows[words[0]] = append(rows[words[0]], words[1:]...)
		}
	}
	return rows
}

// imagesAJobLoads are the images of the run the steps of a job load, by their names in nightly-images.sets.
func imagesAJobLoads(j job) []string {
	var out []string
	for _, s := range j.Steps {
		if s.Uses == "./.github/actions/quader-image" {
			out = append(out, "quader")
		}
		if isClientImages(s) && s.With["set"] != "" {
			out = append(out, s.With["set"])
		}
	}
	return out
}

// nightlyLegs are the jobs of the nightly a dispatch can name: each job key with the sets its legs take, read from the step select-leg.
func nightlyLegs(t *testing.T, w workflow) map[string][]string {
	t.Helper()
	matrixLeg := regexp.MustCompile(`^\$\{\{ matrix\.([A-Za-z0-9_-]+) \}\}$`)
	legs := map[string][]string{}
	for id, j := range w.Jobs {
		at := stepIndex(j, func(s step) bool { return s.Uses == "./.github/actions/select-leg" })
		if at < 0 || id == "image" || id == "client-images" {
			continue
		}
		leg := j.Steps[at].With["leg"]
		if m := matrixLeg.FindStringSubmatch(leg); m != nil {
			legs[id] = matrixValues(j.Strategy, m[1])
		} else {
			legs[id] = []string{leg}
		}
	}
	return legs
}

// The table of the nightly's images says what the jobs load, in both directions: the job key and each set stand in the row of every image
// the steps of the job load and in no other, and no row holds a name the workflow lacks. Each image a job can build has its row.
func TestTheTableOfTheNightlysImagesIsWhatItsJobsLoad(t *testing.T) {
	t.Parallel()
	w := loadWorkflows(t)["performance.yml"]
	rows := nightlyImageRows(t)
	want := map[string][]string{"quader": nil}
	for _, set := range matrixValues(w.Jobs["client-images"].Strategy, "images") {
		want[set] = nil
	}
	for id, sets := range nightlyLegs(t, w) {
		images := imagesAJobLoads(w.Jobs[id])
		if len(images) == 0 {
			images = []string{"none"}
		}
		for _, image := range images {
			for _, name := range append([]string{id}, sets...) {
				if !slices.Contains(want[image], name) {
					want[image] = append(want[image], name)
				}
			}
		}
	}
	for image, names := range want {
		for _, name := range names {
			if !slices.Contains(rows[image], name) {
				t.Errorf("nightly-images.sets: no row %s names %s, whose steps load it", image, name)
			}
		}
		if len(names) == 0 {
			t.Errorf("performance.yml builds the image %s, which no job loads", image)
		}
	}
	for image, names := range rows {
		for _, name := range names {
			if !slices.Contains(want[image], name) {
				t.Errorf("nightly-images.sets: a row %s names %s, which loads no such image or is no job and no set of performance.yml", image, name)
			}
		}
	}
}

// The jobs image and client-images ask nightly-images.sh right after the checkout, by the image they make and the sets of the run, and
// hand select-leg the sets when the answer is skip and none when it is run.
func TestTheImageJobsOfTheNightlyAskWhatADispatchUses(t *testing.T) {
	t.Parallel()
	w := loadWorkflows(t)["performance.yml"]
	for id, image := range map[string]string{"image": "quader", "client-images": "${{ matrix.images }}"} {
		j := w.Jobs[id]
		ask := stepIndex(j, func(s step) bool { return strings.Contains(s.Run, ".github/scripts/nightly-images.sh") })
		leg := stepIndex(j, func(s step) bool { return s.Uses == "./.github/actions/select-leg" })
		if ask != 1 || leg != 2 {
			t.Errorf("job %s asks nightly-images.sh at step %d and select-leg at step %d; they follow the checkout", id, ask, leg)
			continue
		}
		s := j.Steps[ask]
		if s.ID != "uses" || s.Env["IMAGE"] != image || s.Env["SETS"] != "${{ inputs.sets }}" ||
			!strings.Contains(s.Run, `.github/scripts/nightly-images.sh "$IMAGE" "$SETS"`) {
			t.Errorf("job %s asks with the image %q and the sets %q: %q", id, s.Env["IMAGE"], s.Env["SETS"], s.Run)
		}
		if got := j.Steps[leg].With["sets"]; got != "${{ steps.uses.outputs.image == 'skip' && inputs.sets || '' }}" {
			t.Errorf("job %s hands select-leg the sets %q", id, got)
		}
	}
}

// What a dispatch makes: the images its sets use, all of them without sets or with a name the table does not have. A job that waits for
// the success of the job image is one that loads its image, so a dispatch that skips the steps of that job starts none.
func TestADispatchOfTheNightlyMakesTheImagesItsSetsUse(t *testing.T) {
	t.Parallel()
	script, err := filepath.Abs(filepath.Join(repoRoot, ".github", "scripts", "nightly-images.sh"))
	if err != nil {
		t.Fatal(err)
	}
	w := loadWorkflows(t)["performance.yml"]
	all := []string{"quader"}
	for _, set := range matrixValues(w.Jobs["client-images"].Strategy, "images") {
		if !slices.Contains(all, set) {
			all = append(all, set)
		}
	}
	for _, c := range []struct {
		name, sets string
		want       []string
	}{
		{"the schedule and a dispatch of every leg", "", all},
		{"a format's job", "format-npm", []string{"quader", "npm"}},
		{"a set of two clients and a fuzz job", "fuzz-readers,drain-load-pooler", []string{"quader", "npm", "nuget"}},
		{"a set without clients images", "helm", []string{"quader"}},
		{"a job that loads no image", "fuzz-stored-format", nil},
		{"the jobs that load no image", "latency,vuln-perf,ui-layout,docs-search-index", nil},
		{"a name the table does not have", "fuzz-stored-format,no-such-set", all},
		{"the job of the images itself", "client-images", all},
		{"a list with a space, which every leg refuses", "npm, oci", all},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, image := range all {
				out, err := exec.Command("bash", script, image, c.sets).CombinedOutput()
				if err != nil {
					t.Fatalf("nightly-images.sh %s %q: %v\n%s", image, c.sets, err, out)
				}
				switch strings.TrimSpace(string(out)) {
				case "run":
					got = append(got, image)
				case "skip":
				default:
					t.Fatalf("nightly-images.sh %s %q answers %q", image, c.sets, out)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("a dispatch of %q makes %v, want %v", c.sets, got, c.want)
			}
		})
	}
	for id, j := range w.Jobs {
		if strings.Contains(j.If, "needs.image.result == 'success'") && !slices.Contains(imagesAJobLoads(j), "quader") {
			t.Errorf("job %s waits for the success of the job image, whose image it does not load", id)
		}
	}
}
