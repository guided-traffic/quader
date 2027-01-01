package ciworkflows

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	// runsGo: an instruction of the Containerfile that starts the go command.
	runsGo = regexp.MustCompile(`(^|[\s;&|(])go (build|run|mod|install|test|generate|list|tool)\s`)
	// stageStart is a FROM with the parent and the name of its stage; the last stage has no name.
	stageStart = regexp.MustCompile(`^FROM (?:--platform=\S+ )?(\S+)(?: AS (\S+))?$`)
)

// goStagesWithoutWorkers are the stages of a Containerfile that start the go command before GOMAXPROCS is set from the build argument
// GO_BUILD_WORKERS, in the stage itself or in the one it is built from. count is the number of stages that start it.
func goStagesWithoutWorkers(containerfile string) (without []string, count int) {
	bounded := map[string]bool{}
	var stage string
	var argument, runs bool
	for _, l := range strings.Split(containerfile, "\n") {
		l = strings.TrimSpace(l)
		if m := stageStart.FindStringSubmatch(l); m != nil {
			stage, argument, runs = m[2], false, false
			bounded[stage] = bounded[m[1]]
			continue
		}
		switch {
		case strings.HasPrefix(l, "#"):
		case l == "ARG GO_BUILD_WORKERS=8":
			argument = true
		case l == "ENV GOMAXPROCS=${GO_BUILD_WORKERS}":
			bounded[stage] = argument
		case runsGo.MatchString(l) && !runs:
			runs = true
			count++
			if !bounded[stage] {
				without = append(without, stage)
			}
		}
	}
	return without, count
}

// A container of an image build sees the cores of the node, not the settings of the job that started it, so every stage of the
// Containerfile that compiles Go sets the number of Go's workers itself. Milliseconds.
func TestEveryGoStageOfTheImageBoundsItsWorkers(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(repoRoot, "Containerfile"))
	if err != nil {
		t.Fatal(err)
	}
	without, count := goStagesWithoutWorkers(string(raw))
	if count != 9 {
		t.Fatalf("%d stages start the go command, want the 9 the Containerfile has: the check reads it wrong", count)
	}
	if len(without) != 0 {
		t.Errorf("the stages %q start the go command without GOMAXPROCS from GO_BUILD_WORKERS", without)
	}
}

// The job that publishes the charts reads no history: its first checkout fetches the one commit of the release.
func TestTheChartJobFetchesOneCommit(t *testing.T) {
	t.Parallel()
	j, ok := loadWorkflows(t)["build.yml"].Jobs["release-helm-gh"]
	if !ok {
		t.Fatal("build.yml has no job release-helm-gh")
	}
	checkouts := 0
	for _, s := range j.Steps {
		if !strings.HasPrefix(s.Uses, "actions/checkout@") {
			continue
		}
		checkouts++
		if d, ok := s.With["fetch-depth"]; ok && d != "1" {
			t.Errorf("step %q fetches with the depth %s", s.Name, d)
		}
	}
	if checkouts != 2 {
		t.Errorf("%d checkouts, want the release's and that of gh-pages", checkouts)
	}
}

// Helm comes from a host that may not answer: outside the jobs that gate a release, whose downloads
// TestTheGatingJobsBoundTheirDownloads holds, every step that installs it ends in minutes too.
func TestEveryHelmInstallHasABound(t *testing.T) {
	t.Parallel()
	steps := 0
	for file, w := range loadWorkflows(t) {
		if file == "release.yml" {
			continue
		}
		for name, j := range w.Jobs {
			for _, s := range j.Steps {
				if !strings.HasPrefix(s.Uses, "azure/setup-helm@") {
					continue
				}
				steps++
				if limit, ok := minutes(s.TimeoutMinutes); !ok || limit > 5 {
					t.Errorf("%s, job %s, step %q: timeout-minutes %q, want at most 5", file, name, s.Name, s.TimeoutMinutes.Value)
				}
			}
		}
	}
	if steps == 0 {
		t.Error("no workflow installs Helm: the check reads them wrong")
	}
}
