package ciworkflows

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestR_HA_033_EveryImageOfTheContainerfileIsPinnedByDigest holds what the release image is built with to the pins (Q-ARCH-1680): each
// FROM names an earlier stage, or a build argument whose value in tools/versions.env carries a digest. A literal image, or a tag put
// together from a version, would let the build of one commit take another toolchain tomorrow.
func TestR_HA_033_EveryImageOfTheContainerfileIsPinnedByDigest(t *testing.T) {
	from := regexp.MustCompile(`^FROM (?:--platform=\S+ )?(\S+)(?: AS (\S+))?$`)
	argument := regexp.MustCompile(`^\$\{([A-Z0-9_]+)\}$`)
	digest := regexp.MustCompile(`^[a-z0-9./_-]+:[A-Za-z0-9._-]+@sha256:[a-f0-9]{64}$`)
	var stages []string
	pinned := 0
	for line := range strings.SplitSeq(readRepoFile(t, "Containerfile"), "\n") {
		if !strings.HasPrefix(line, "FROM ") {
			continue
		}
		m := from.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("%q is not read by this test", line)
			continue
		}
		if a := argument.FindStringSubmatch(m[1]); a != nil {
			pinned++
			if v := pinValue(t, a[1]); !digest.MatchString(v) {
				t.Errorf("%q: %s of tools/versions.env is %q, want <image>:<tag>@sha256:<digest>", line, a[1], v)
			}
		} else if !slices.Contains(stages, m[1]) {
			t.Errorf("%q names neither an earlier stage nor one build argument of tools/versions.env", line)
		}
		if m[2] != "" {
			stages = append(stages, m[2])
		}
	}
	if pinned == 0 || len(stages) == 0 {
		t.Errorf("%d pinned images and %d stages were read: this test checks nothing", pinned, len(stages))
	}
}

// TestR_HA_033_EveryBuilderNamesThePinnedBuildKit holds the program that puts the images together to its pin, as the images are held
// that they start from: a job that sets up Buildx either builds with the daemon's own BuildKit (driver: docker) or names BUILDKIT_IMAGE,
// which load-pins has put into the job's environment before, and so does the builder of the SBOM generator's check. The default of
// Buildx is a tag that moves. No workflow, action or script names a BuildKit image of its own. Milliseconds, the files only.
func TestR_HA_033_EveryBuilderNamesThePinnedBuildKit(t *testing.T) {
	if v := pinValue(t, "BUILDKIT_IMAGE"); !regexp.MustCompile(`^docker\.io/moby/buildkit:v[0-9.]+@sha256:[a-f0-9]{64}$`).MatchString(v) {
		t.Errorf("BUILDKIT_IMAGE of tools/versions.env is %q, want docker.io/moby/buildkit:<version>@sha256:<digest>", v)
	}
	builders, daemons := 0, 0
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			pins := false
			for _, s := range j.Steps {
				pins = pins || s.Uses == "./.github/actions/load-pins"
				if !strings.HasPrefix(s.Uses, "docker/setup-buildx-action@") {
					continue
				}
				if s.With["driver"] == "docker" {
					daemons++
					continue
				}
				builders++
				if !slices.Contains(strings.Split(strings.TrimSpace(s.With["driver-opts"]), "\n"), "image=${{ env.BUILDKIT_IMAGE }}") {
					t.Errorf("%s job %s step %q starts the BuildKit of the day: its driver-opts are %q, want image=${{ env.BUILDKIT_IMAGE }}",
						file, name, s.Name, s.With["driver-opts"])
				}
				if !pins {
					t.Errorf("%s job %s step %q runs before load-pins, so BUILDKIT_IMAGE is empty there", file, name, s.Name)
				}
			}
		}
	}
	if builders == 0 || daemons == 0 {
		t.Errorf("%d builders and %d uses of the daemon's BuildKit were read: this test checks nothing for one of them", builders, daemons)
	}

	created := 0
	for _, f := range committedFiles(t) {
		if !strings.HasPrefix(f, ".github/") && (!strings.HasPrefix(f, "tools/") || !strings.HasSuffix(f, ".sh")) {
			continue
		}
		for i, line := range strings.Split(readRepoFile(t, f), "\n") {
			if strings.Contains(line, "moby/buildkit:") {
				t.Errorf("%s:%d names a BuildKit image itself, want BUILDKIT_IMAGE: %s", f, i+1, strings.TrimSpace(line))
			}
			if strings.Contains(line, "docker buildx create ") {
				created++
				if !strings.Contains(line, `--driver-opt "image=$BUILDKIT_IMAGE"`) {
					t.Errorf(`%s:%d creates a builder without --driver-opt "image=$BUILDKIT_IMAGE": %s`, f, i+1, strings.TrimSpace(line))
				}
			}
			if strings.HasPrefix(f, ".github/actions/") && strings.Contains(line, "uses: docker/setup-buildx-action@") {
				t.Errorf("%s:%d sets up Buildx in an action, which this test does not read", f, i+1)
			}
		}
	}
	if created == 0 {
		t.Error("no script that creates a builder was read: this test checks nothing for them")
	}
}
