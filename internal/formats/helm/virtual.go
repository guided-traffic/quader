package helm

import "github.com/guided-traffic/quader/internal/formats"

// virtualFacts are the descriptor's rows of the class virtual (R-HELM-001, R-HELM-017): a local chart's name keeps remotes away from it
// in a virtual repository's merge. The class itself joins with its adapter (R-HELM-017), here.
func virtualFacts(d *formats.Descriptor) {
	d.PriorityMembers = true
}
