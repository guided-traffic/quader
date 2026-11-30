package ciworkflows

import (
	"regexp"
	"strings"
	"testing"
)

// clusterStateRun is the whole of a leg's step "Cluster state (failure only)": the script reads every namespace of the cluster
// and the namespaces whose logs it keeps are named in deploy/dev/cluster-logs.sh, so no copy in a workflow can miss one a set
// adds, as the 27 copies of the namespace loop missed the Bastion's.
const clusterStateRun = "deploy/dev/cluster-state.sh .out/cluster-state"

// namespaceLoop is a loop over namespaces or a kubectl call with a namespace of its own in a step of a workflow.
var namespaceLoop = regexp.MustCompile(`\bfor ns in\b|kubectl\b[^\n]*\s(-n|--namespace)[ =]`)

// Every leg that uploads the cluster state collects it with deploy/dev/cluster-state.sh alone, before the upload, and no step of
// a workflow keeps a list of namespaces of its own.
func TestALegsClusterStateIsCollectedByTheScriptAlone(t *testing.T) {
	t.Parallel()
	legs := 0
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			where := file + " job " + name
			for _, s := range j.Steps {
				if m := namespaceLoop.FindString(s.Run); m != "" {
					t.Errorf("%s step %q names namespaces itself (%q); collect the cluster state with %s", where, s.Name, m, clusterStateRun)
				}
			}
			upload := stepIndex(j, func(s step) bool {
				return strings.HasPrefix(s.Uses, "actions/upload-artifact@") && strings.TrimSuffix(s.With["path"], "/") == ".out/cluster-state"
			})
			collect := stepIndex(j, func(s step) bool { return s.Name == "Cluster state (failure only)" })
			if upload < 0 && collect < 0 {
				continue
			}
			legs++
			switch {
			case collect < 0 || upload < 0:
				t.Errorf("%s has the step that collects the cluster state at %d and its upload at %d; a leg has both", where, collect, upload)
			case collect > upload:
				t.Errorf("%s uploads the cluster state before it collects it", where)
			case strings.TrimSpace(j.Steps[collect].Run) != clusterStateRun:
				t.Errorf("%s collects the cluster state with %q; run %q and nothing else", where, j.Steps[collect].Run, clusterStateRun)
			case j.Steps[collect].If != j.Steps[upload].If:
				t.Errorf("%s collects the cluster state if %q and uploads it if %q", where, j.Steps[collect].If, j.Steps[upload].If)
			}
		}
	}
	if legs == 0 {
		t.Fatal("no leg collects the cluster state: the check checked nothing")
	}
}
