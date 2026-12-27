package formattest

import (
	"slices"
	"testing"
)

// TestR_BAS_013_EveryForwardedHeaderIsVariedAskedWithOrListed: check 12 covers every request header a Bastion forwards: its callers differ
// in it, it asks for a document with other values of it, or it is listed with the reason why no document differs by it. A header added to
// the Bastion's list fails here until it has its place, and so does an entry for a header no Bastion forwards.
func TestR_BAS_013_EveryForwardedHeaderIsVariedAskedWithOrListed(t *testing.T) {
	covered := map[string]string{}
	for _, caller := range callerHeaders() {
		for name := range caller {
			covered[name] = "the callers differ in it"
		}
	}
	for _, a := range generalForms() {
		if covered[a.header] = "asked with"; !slices.Contains(ForwardedHeaders(), a.header) {
			t.Errorf("the kit asks with %s, which no Bastion forwards", a.header)
		}
	}
	for name, reason := range unaskedHeaders() {
		if covered[name] != "" || reason == "" || !slices.Contains(ForwardedHeaders(), name) {
			t.Errorf("%s is listed as not asked with: reason %q, otherwise %q", name, reason, covered[name])
		}
		covered[name] = reason
	}
	for _, name := range ForwardedHeaders() {
		if covered[name] == "" {
			t.Errorf("check 12 never differs in %s, which a Bastion forwards: ask with it in generalForms, or list it in unaskedHeaders with the reason", name)
		}
	}
}
