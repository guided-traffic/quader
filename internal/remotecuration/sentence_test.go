package remotecuration

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_CUR_034_QuadersSentenceNamesTheBoundByItsKey: the server's English sentence of a bound names what it counts in the words of its
// key, and a key it does not know (one a failure kept from before) reads without a name and keeps both numbers (Q-CUR-330). It says who raises the bound,
// writes a size as a size, and never says the place an archive's reader stopped at, or a size that reads as the limit does.
// Microseconds.
func TestR_CUR_034_QuadersSentenceNamesTheBoundByItsKey(t *testing.T) {
	f := Failure{Class: ClassBound, Code: errs.CodeOllamaManifestInvalid, Bound: &FailureBound{Key: errs.BoundModelLayers.String(), Limit: 10000, Value: 12000, RaisedBy: errs.RaisedByNobody}}
	if got, want := f.Sentence("", ""), "Quader does not take this: 12,000 layers of a model's manifest, more than the 10,000 it reads. No setting raises this limit. Another attempt ends the same."; got != want {
		t.Errorf("R-CUR-034 the sentence is %q, want %q", got, want)
	}
	f.Bound.Key = "a_key_of_nobody"
	if got, want := f.Sentence("", ""), "Quader does not take this: 12,000 where a bound of its own takes 10,000. No setting raises this limit. Another attempt ends the same."; got != want {
		t.Errorf("R-CUR-034 the sentence of an unknown key is %q, want %q", got, want)
	}
	for key, says := range map[errs.BoundKey]string{
		errs.BoundRepositoryDocumentBytes: "a document the repository limits is 11.7 KiB, more than the 9.8 KiB it reads. " +
			"A Maintainer or Owner can raise the limit in the repository's settings (limits.maxMetadataBytes).",
		errs.BoundInstallationDocumentBytes: "a document this installation limits is 11.7 KiB, more than the 9.8 KiB it reads. " +
			"An operator can raise the limit as proxy.max_metadata_bytes.",
		errs.BoundUpstreamDocumentBytes: "a document of the upstream is 11.7 KiB, more than the 9.8 KiB it reads. No setting raises this limit.",
		errs.BoundArchiveEntries:        "more than 10,000 entries of an archive. No setting raises this limit.",
		errs.BoundArchiveRatio:          "more than 10,000 times its packed size, and 64 MiB for the archive as a whole, that an archive or one file in it unpacks to. No setting raises this limit.",
		errs.BoundHexContentsRatio:      "more than 10,000 times its packed size, and 64 MiB, that a Hex package's contents.tar.gz unpacks to. No setting raises this limit.",
		errs.BoundUpstreamDocumentDepth: "12,000 nested levels in one document of the upstream, more than the 10,000 it reads. No setting raises this limit.",
	} {
		r := key.Raised()
		f.Bound.Key, f.Bound.RaisedBy, f.Bound.Setting = key.String(), r.By, r.Setting
		want := "Quader does not take this: " + says + " Another attempt ends the same."
		if got := f.Sentence("", ""); got != want {
			t.Errorf("R-CUR-034 the sentence of %s is %q, want %q", key, got, want)
		}
	}
	// Where the reader stopped at the limit, the value reads as the limit and is not said.
	f.Bound = &FailureBound{Key: errs.BoundDecoderWindowBytes.String(), Limit: 8 << 20, Value: 8<<20 + 1, RaisedBy: errs.RaisedByNobody}
	if got, want := f.Sentence("", ""), "Quader does not take this: the memory a compressed file asks its reader for is larger than 8 MiB. "+
		"No setting raises this limit. Another attempt ends the same."; got != want {
		t.Errorf("R-CUR-034 the sentence of a size that reads as the limit is %q, want %q", got, want)
	}
	// A read may end in time at the next attempt, so its sentence never says that the attempts end alike.
	r := errs.BoundReadSeconds.Raised()
	f.Bound = &FailureBound{Key: errs.BoundReadSeconds.String(), Limit: 30, Value: 30, RaisedBy: r.By, Setting: r.Setting}
	if got, want := f.Sentence("", ""), "Quader did not finish reading the file within 30 s, so nothing was stored. No setting raises this limit; "+
		"another attempt reads it again."; got != want || f.Recourse(false) != RetryMayPass {
		t.Errorf("R-CUR-034 the sentence of a read out of time is %q (%s), want %q (%s)", got, f.Recourse(false), want, RetryMayPass)
	}
}
