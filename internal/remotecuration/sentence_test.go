package remotecuration

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_CUR_034_QuadersSentenceNamesTheBoundByItsKey: the server's English sentence of a bound names what it counts in the words of its
// key, and a key it does not know (one a failure kept from before) reads without a name and keeps both numbers (Q-CUR-330).
// Microseconds.
func TestR_CUR_034_QuadersSentenceNamesTheBoundByItsKey(t *testing.T) {
	f := Failure{Class: ClassBound, Code: errs.CodeOllamaManifestInvalid, Bound: &FailureBound{Key: errs.BoundModelLayers.String(), Limit: 10000, Value: 12000}}
	if got, want := f.Sentence("", ""), "Quader does not take this: 12,000 layers of a model's manifest, more than the 10,000 it reads. Another attempt ends the same."; got != want {
		t.Errorf("R-CUR-034 the sentence is %q, want %q", got, want)
	}
	f.Bound.Key = "a_key_of_nobody"
	if got, want := f.Sentence("", ""), "Quader does not take this: 12,000 where a bound of its own takes 10,000. Another attempt ends the same."; got != want {
		t.Errorf("R-CUR-034 the sentence of an unknown key is %q, want %q", got, want)
	}
	for key, raise := range map[errs.BoundKey]string{
		errs.BoundRepositoryDocumentBytes:   "A Maintainer or Owner raises the repository's limits.maxMetadataBytes. ",
		errs.BoundInstallationDocumentBytes: "An operator raises the installation's proxy.max_metadata_bytes. ",
		errs.BoundUpstreamDocumentBytes:     "",
	} {
		f.Bound.Key = key.String()
		want := "Quader does not take this: 12,000 " + key.Words() + ", more than the 10,000 it reads. " + raise + "Another attempt ends the same."
		if got := f.Sentence("", ""); got != want {
			t.Errorf("R-CUR-034 the sentence of %s is %q, want %q", key, got, want)
		}
	}
}
