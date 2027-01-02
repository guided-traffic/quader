package rubygems

import (
	"context"
	"encoding/json"
	"maps"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/qname"
)

// twinPorts hands a format the twin.
type twinPorts struct{ t *twin }

func (p twinPorts) FormatData(formats.ID) any { return p.t }

// addressed is a file of acme 1.0 at a content address, its kept specification naming the platform and the Ruby.
func addressed(repo int64, address, platform, ruby string) rows.File {
	spec, _ := json.Marshal(map[string]any{"platform": platform, "requiredRuby": json.RawMessage(ruby)})
	return rows.File{RepoID: repo, Fold: "acme", Name: "acme", Version: "1.0", Platform: address, Spec: spec, State: rows.StateLive}
}

// TestR_GEMS_024_AFileAtAContentAddressIsNamedByWhatItIsBuiltFor: such a file, and the .rz beside it, is named by its platform and Ruby;
// no two files of a version share a name; a file with a name of its own is not renamed and costs no read; a file whose platform is unknown,
// one the repository does not hold and one of another repository have no label. Unit, milliseconds, no .gem.
func TestR_GEMS_024_AFileAtAContentAddressIsNamedByWhatItIsBuiltFor(t *testing.T) {
	const series, span, none = `[{"op":"~>","version":"4.0.0"}]`, `[{"op":">=","version":"3.2"},{"op":"<","version":"4.1.dev"}]`, `[{"op":">=","version":"0"}]`
	st := newTwin()
	remote, other := qname.Repo{Project: "platform", Key: "gems"}, qname.Repo{Project: "platform", Key: "other"}
	st.repos = map[int64]string{1: remote.String(), 2: other.String()}
	trashed := addressed(1, "aaaaaaa8", "java", none)
	trashed.State = rows.StateTrashed
	st.files = []rows.File{
		addressed(1, "aaaaaaa1", "arm64-darwin", series),
		addressed(1, "aaaaaaa2", "arm64-darwin", `[{"op":"~>","version":"3.4.0"}]`),
		addressed(1, "aaaaaaa3", "x86_64-linux-gnu", span),
		addressed(1, "aaaaaaa4", "= arm64-darwin", none),
		addressed(1, "aaaaaaa5", "x86_64-linux-musl", series),
		addressed(1, "aaaaaaa6", "x86_64-linux-musl", series), // no version of rubygems.org has two such files
		addressed(1, "aaaaaaa7", "", series),
		trashed,
		addressed(1, "arm64-darwin", "arm64-darwin", none),
		addressed(2, "bbbbbbb1", "java", none),
	}
	ref := func(path string) formats.FileRef { return formats.FileRef{Repo: remote, Path: path} }
	want := map[formats.FileRef]string{
		ref("gems/acme-1.0-aaaaaaa1.gem"):                     "arm64-darwin, Ruby 4.0",
		ref("quick/Marshal.4.8/acme-1.0-aaaaaaa1.gemspec.rz"): "arm64-darwin, Ruby 4.0",
		ref("gems/acme-1.0-aaaaaaa2.gem"):                     "arm64-darwin, Ruby 3.4",
		ref("gems/acme-1.0-aaaaaaa3.gem"):                     "x86_64-linux-gnu, Ruby >= 3.2, < 4.1.dev",
		ref("gems/acme-1.0-aaaaaaa4.gem"):                     "arm64-darwin",
		ref("gems/acme-1.0-aaaaaaa5.gem"):                     "x86_64-linux-musl, Ruby 4.0 (1)",
		ref("gems/acme-1.0-aaaaaaa6.gem"):                     "x86_64-linux-musl, Ruby 4.0 (2)",
		ref("gems/acme-1.0-aaaaaaa8.gem"):                     "java",
		{Repo: other, Path: "gems/acme-1.0-bbbbbbb1.gem"}:     "java",
	}
	own := []formats.FileRef{ref("gems/acme-1.0.gem"), ref("gems/acme-1.0-arm64-darwin.gem"), ref("gems/acme-1.0-mswin32.gem"), ref("info/acme"), ref("builds/4f2a9c1d.gem")}
	asked := append([]formats.FileRef{ref("gems/acme-1.0-aaaaaaa7.gem"), ref("gems/acme-1.0-bbbbbbb1.gem"), ref("gems/acme-2.0-aaaaaaa1.gem")}, own...)
	for r := range want {
		asked = append(asked, r)
	}
	got, err := New().FileNames(context.Background(), twinPorts{st}, asked, nil)
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("%v, error %v, want %v", got, err, want)
	}
	if st.asked != 1 {
		t.Errorf("%d reads for one page of files, want 1", st.asked)
	}
	if got, err := New().FileNames(context.Background(), twinPorts{st}, own, nil); err != nil || len(got) != 0 || st.asked != 1 {
		t.Errorf("files with a name of their own: %v, error %v, %d reads, want none", got, err, st.asked-1)
	}
}

// TestR_GEMS_024_AFileOfANameWithACapitalIsNamedInEveryClass: a local's rows are found by the name's fold, a remote's by the name as
// written (R-GEMS-003), in one read; of two spellings a remote holds each file is named by its own. Unit, milliseconds, no .gem.
func TestR_GEMS_024_AFileOfANameWithACapitalIsNamedInEveryClass(t *testing.T) {
	const none = `[{"op":">=","version":"0"}]`
	st := newTwin()
	remote, local := qname.Repo{Project: "platform", Key: "gems"}, qname.Repo{Project: "platform", Key: "own"}
	st.repos = map[int64]string{1: remote.String(), 2: local.String()}
	of := func(repo int64, fold, name, platform string) rows.File {
		f := addressed(repo, "aaaaaaa1", platform, none)
		f.Fold, f.Name = fold, name
		return f
	}
	st.files = []rows.File{of(1, "acme", "acme", "java"), of(1, "Acme", "Acme", "arm64-darwin"), of(2, "acme", "Acme", "x86_64-linux")}
	want := map[formats.FileRef]string{
		{Repo: remote, Path: "gems/acme-1.0-aaaaaaa1.gem"}: "java",
		{Repo: remote, Path: "gems/Acme-1.0-aaaaaaa1.gem"}: "arm64-darwin",
		{Repo: local, Path: "gems/Acme-1.0-aaaaaaa1.gem"}:  "x86_64-linux",
	}
	asked := []formats.FileRef{{Repo: local, Path: "gems/acme-1.0-aaaaaaa1.gem"}}
	for r := range want {
		asked = append(asked, r)
	}
	got, err := New().FileNames(context.Background(), twinPorts{st}, asked, nil)
	if err != nil || !maps.Equal(got, want) || st.asked != 1 {
		t.Errorf("%v, error %v, %d reads, want %v in one", got, err, st.asked, want)
	}
}
