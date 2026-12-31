package remotecuration

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_CUR_034_QuadersSentenceNamesTheBoundByItsKey: the server's English sentence of a bound names what it counts in the words of its
// key, and a key it does not know (one a failure kept from before) reads without a name and keeps both numbers (Q-CUR-330). It names a remedy only where the
// bound says who raises it, and never the place an archive's reader stopped at as a size.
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
	for key, says := range map[errs.BoundKey]string{
		errs.BoundRepositoryDocumentBytes: "12,000 bytes of a document the repository limits, more than the 10,000 it reads. " +
			"A Maintainer or Owner can raise the limit in the repository's settings (limits.maxMetadataBytes).",
		errs.BoundInstallationDocumentBytes: "12,000 bytes of a document this installation limits, more than the 10,000 it reads. " +
			"An operator can raise the limit as proxy.max_metadata_bytes.",
		errs.BoundUpstreamDocumentBytes: "12,000 bytes of a document of the upstream, more than the 10,000 it reads. No setting raises this limit.",
		errs.BoundArchiveEntries:        "more than 10,000 entries of an archive. No setting raises this limit.",
		errs.BoundArchiveRatio:          "more than 10,000 times its packed size that an archive, or one file in it, unpacks to. No setting raises this limit.",
		errs.BoundHexContentsRatio:      "more than 10,000 times its packed size that a Hex package's contents.tar.gz unpacks to.",
	} {
		r := key.Raised()
		f.Bound.Key, f.Bound.RaisedBy, f.Bound.Setting = key.String(), r.By, r.Setting
		want := "Quader does not take this: " + says + " Another attempt ends the same."
		if got := f.Sentence("", ""); got != want {
			t.Errorf("R-CUR-034 the sentence of %s is %q, want %q", key, got, want)
		}
	}
	// A read may end in time at the next attempt, so its sentence never says that the attempts end alike.
	r := errs.BoundReadSeconds.Raised()
	f.Bound = &FailureBound{Key: errs.BoundReadSeconds.String(), Limit: 30, Value: 30, RaisedBy: r.By, Setting: r.Setting}
	if got, want := f.Sentence("", ""), "Quader did not finish reading the file within 30 s, so nothing was stored. No setting raises this limit; "+
		"another attempt reads it again."; got != want || f.Recourse(false) != RetryMayPass {
		t.Errorf("R-CUR-034 the sentence of a read out of time is %q (%s), want %q (%s)", got, f.Recourse(false), want, RetryMayPass)
	}
}
