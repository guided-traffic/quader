package ciworkflows

import (
	"path"
	"strings"
	"testing"
)

// replacesTheWorkspace names the first step that checks a repository out over the workspace after a step used an action of this
// repository, and that action's step; both are empty when no step does. The runner reads such an action (./.github/actions/…) from the
// workspace a second time at the job's end, for the post phase of the actions inside it.
func replacesTheWorkspace(j job) (checkout, action string) {
	for _, s := range j.Steps {
		switch {
		case strings.HasPrefix(s.Uses, "./") && action == "":
			action = s.Name
		case strings.HasPrefix(s.Uses, "actions/checkout@") && action != "" && path.Clean(s.With["path"]) == ".":
			return s.Name, action
		}
	}
	return "", ""
}

// TestNoCheckoutReplacesTheActionsAJobStillNeeds: a job that used an action of this repository keeps the checkout that holds it to the
// job's end, so a later checkout names a folder of its own (path). The chart job of every release ended red on this after it had
// published everything.
func TestNoCheckoutReplacesTheActionsAJobStillNeeds(t *testing.T) {
	t.Parallel()
	withAction := 0
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			if stepIndex(j, func(s step) bool { return strings.HasPrefix(s.Uses, "./") }) >= 0 {
				withAction++
			}
			if checkout, action := replacesTheWorkspace(j); checkout != "" {
				t.Errorf("%s job %s: the step %q checks out over the workspace, which holds the action of the step %q until the job ends; give it a path",
					file, name, checkout, action)
			}
		}
	}
	if withAction < 20 {
		t.Fatalf("only %d jobs use an action of the repository; the test reads the workflows wrongly", withAction)
	}
}
