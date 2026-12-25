//go:build chart

package chart_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var (
	// renderedImage is an image line of a rendered pod.
	renderedImage = regexp.MustCompile(`(?m)^\s*(?:- )?image: "?([^"\s]+)"?\s*$`)
	// namedByTag is an image reference whose tag stands before the digest, if it has one.
	namedByTag = regexp.MustCompile(`^[a-z0-9.:/_-]+/([a-z0-9_-]+):([A-Za-z0-9_][A-Za-z0-9._-]{0,127})(@sha256:[0-9a-f]{64})?$`)
)

// TestR_HA_047_EveryImageNamesItsVersion: every image a chart renders names its version, beside the digest where one is set, for each
// chart and each of its value sets; with the default values the version of a project image is the chart's own. The digest alone decides
// what is pulled, so image.tag changes the name and nothing else.
func TestR_HA_047_EveryImageNamesItsVersion(t *testing.T) {
	t.Parallel()
	one, two := "sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("2", 64)
	for _, c := range []struct {
		name, dir string
		args      func(files []string, sets []string) []string
		sets      []string          // what the render needs beside required-only
		images    map[string]string // the project's images: repository -> the prefix of its values
	}{
		{"quader", "quader", func(f, s []string) []string { return templateArgs("quader", f, s) }, quaderWithDocsSearch, map[string]string{
			"quader": "image", "quader-docs-search": "docsSearch.image", "quader-docs-search-postgres": "docsSearch.postgres.image",
		}},
		{"quader-bastion", "quader-bastion", func(f, s []string) []string { return bastionArgs("quader-bastion", f, s) }, nil, map[string]string{"quader-bastion": "image"}},
		{"quader-docs", "quader-docs", docsArgs, nil, map[string]string{"quader-docs": "image"}},
		{"quader-docs-search", "quader/charts/quader-docs-search", docsSearchArgs, nil, map[string]string{
			"quader-docs-search": "image", "quader-docs-search-postgres": "postgres.image",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(repoRoot, "deploy", "helm", filepath.FromSlash(c.dir))
			var chart struct {
				AppVersion string `yaml:"appVersion"`
			}
			raw, err := os.ReadFile(filepath.Join(dir, "Chart.yaml"))
			if err != nil || yaml.Unmarshal(raw, &chart) != nil || chart.AppVersion == "" {
				t.Fatalf("Chart.yaml names no appVersion: %v", err)
			}
			// images renders the chart and returns the tag and the digest of each project image, by its repository's last part.
			images := func(files []string, sets ...string) map[string]string {
				t.Helper()
				out, stderr, err := helm(t, c.args(files, sets)...)
				if err != nil {
					t.Fatalf("helm template %v %v: %v\n%s", files, sets, err, stderr)
				}
				found := map[string]string{}
				for _, m := range renderedImage.FindAllStringSubmatch(out, -1) {
					ref := namedByTag.FindStringSubmatch(m[1])
					if ref == nil {
						t.Errorf("%v %v renders the image %q, which names no version", files, sets, m[1])
						continue
					}
					if c.images[ref[1]] == "" {
						continue
					}
					if had, ok := found[ref[1]]; ok && had != ref[2]+ref[3] {
						t.Errorf("%v renders %s as %s and as %s", files, ref[1], had, ref[2]+ref[3])
					}
					found[ref[1]] = ref[2] + ref[3]
				}
				return found
			}
			files, err := filepath.Glob(filepath.Join(dir, "ci", "*.yaml"))
			if err != nil || len(files) == 0 {
				t.Fatalf("no value sets under %s/ci (%v)", dir, err)
			}
			for _, f := range files {
				if got := images([]string{f}); len(got) == 0 {
					t.Errorf("%s renders none of the project's images", filepath.Base(f))
				}
			}

			required := []string{filepath.Join(dir, "ci", "required-only.yaml")}
			var digests, tags []string
			for _, prefix := range c.images {
				digests = append(digests, prefix+".digest="+one)
				tags = append(tags, prefix+".tag=v9.8.7")
			}
			for _, k := range []struct {
				name string
				sets []string
				want string
			}{
				{"no digest", nil, chart.AppVersion},
				{"a digest", digests, chart.AppVersion + "@" + one},
				{"another tag, no digest", tags, "v9.8.7"},
				{"another tag and a digest", append(slices.Clone(tags), digests...), "v9.8.7@" + one},
			} {
				got := images(required, append(slices.Clone(c.sets), k.sets...)...)
				for repo := range c.images {
					if got[repo] != k.want {
						t.Errorf("%s: %s is named %q, want %q", k.name, repo, got[repo], k.want)
					}
				}
			}
			// Each image has a digest of its own.
			for repo, prefix := range c.images {
				got := images(required, append(slices.Clone(c.sets), append(slices.Clone(digests), prefix+".digest="+two)...)...)
				for other := range c.images {
					want := one
					if other == repo {
						want = two
					}
					if got[other] != chart.AppVersion+"@"+want {
						t.Errorf("%s.digest set: %s is named %q", prefix, other, got[other])
					}
				}
			}
		})
	}
}
