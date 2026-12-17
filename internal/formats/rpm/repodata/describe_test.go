package repodata_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
)

// TestR_RPM_026_AVersionIsDescribedFromItsStoredEntries: the version screens read a package's summary, links, build facts, requirements
// and provides and its newest changelog entries from the frames the upload stored, never from the file. Two fixtures of a few KiB,
// milliseconds.
func TestR_RPM_026_AVersionIsDescribedFromItsStoredEntries(t *testing.T) {
	fs := frames(t)
	d, err := repodata.Describe(fs[0].Primary, fs[0].Other, 2)
	if err != nil {
		t.Fatal(err)
	}
	if d.Summary != "Says hello & means it <really>" || d.URL != "https://quader.invalid/hello" || d.License != "Apache-2.0" ||
		d.SourceRPM != "quader-hello-1.0-1.src.rpm" || d.BuildTime != 1767225600 || d.InstalledSize != 68 {
		t.Fatalf("the description reads %+v", d)
	}
	if !strings.Contains(d.Description, "Grüße") {
		t.Errorf("the description %q lost its text", d.Description)
	}
	if got := d.Requires[len(d.Requires)-1]; got != (repodata.Dependency{Name: "bash", Flags: "GE", Epoch: "0", Ver: "4.0"}) {
		t.Errorf("the last requirement reads %+v", got)
	}
	if len(d.Provides) != 3 || d.Provides[2].Name != "quader-hello" || d.Provides[2].Rel != "1" {
		t.Errorf("the provides read %+v", d.Provides)
	}
	// The newest entries first, as many as asked for.
	if len(d.Changelog) != 2 || d.Changelog[0].Date < d.Changelog[1].Date || !strings.Contains(d.Changelog[0].Text, "entry 12") {
		t.Errorf("the changelog reads %+v", d.Changelog)
	}
	// Without other, or without entries asked for, no changelog is read.
	if d, err := repodata.Describe(fs[0].Primary, nil, 5); err != nil || d.Changelog != nil {
		t.Errorf("Describe without other = %+v, %v", d.Changelog, err)
	}
	if _, err := repodata.Describe([]byte("no frame"), nil, 0); err == nil {
		t.Error("a frame that does not read is described")
	}
}
