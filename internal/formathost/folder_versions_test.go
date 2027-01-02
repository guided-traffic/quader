package formathost

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface"
	"github.com/guided-traffic/quader/internal/qname"
)

// commitFormat is the Hugging Face format, whose files lie below <model>/<commit>/, with the names of its commits read from no database.
type commitFormat struct {
	formats.Format
	reads *int
}

func (f commitFormat) VersionNames(_ context.Context, _ formats.DataPorts, _ formats.RepoRef, of []formats.NameVersion) (map[formats.NameVersion]formats.VersionName, error) {
	*f.reads++
	out := map[formats.NameVersion]formats.VersionName{}
	for _, nv := range of {
		if nv.Version != strings.Repeat("9", 40) {
			out[nv] = formats.VersionName{CommittedAt: time.Unix(int64(len(nv.Name)), 0)}
		}
	}
	return out, nil
}

// TestR_UI_283_ACommitsFolderIsNamedAsItsVersion: the folder of a commit is named by what names the version, held to the caller's decision
// over the commit's files; the package's folder, one below the commit, one nothing names and
// one of a repository that is gone are not named.
func TestR_UI_283_ACommitsFolderIsNamedAsItsVersion(t *testing.T) {
	const model = "models/acme/tiny"
	named, withheld, unnamed := strings.Repeat("1", 40), strings.Repeat("2", 40), strings.Repeat("9", 40)
	reads := 0
	formats.Register(commitFormat{Format: huggingface.New(), reads: &reads})
	vs := NewViewAdapters(nil, noPorts{})
	repoOf := func(_ context.Context, n qname.Repo) (formats.RepoRef, bool, error) {
		if n == qr("gone") {
			return formats.RepoRef{}, false, nil
		}
		return formats.RepoRef{Name: n, Format: huggingface.ID}, true, nil
	}
	var asked []string
	shown := func(_ context.Context, of []formats.FileRef) ([]bool, error) {
		out := make([]bool, len(of))
		for i, f := range of {
			asked, out[i] = append(asked, f.Path), !strings.HasPrefix(f.Path, model+"/"+withheld+"/")
		}
		return out, nil
	}
	at := func(repo string, paths ...string) (out []formats.FileRef) {
		for _, p := range paths {
			out = append(out, formats.FileRef{Repo: qr(repo), Path: p})
		}
		return out
	}

	got, err := vs.FolderVersions(t.Context(), repoOf, append(at("hub", "models", model, model+"/"+named, model+"/"+withheld, model+"/"+unnamed, model+"/"+named+"/"+named, ""), at("gone", model+"/"+named)...), shown)
	if err != nil {
		t.Fatal(err)
	}
	if n := got[at("hub", model+"/"+named)[0]]; len(got) != 1 || n.CommittedAt.IsZero() || reads != 1 {
		t.Errorf("named %v with %d reads, want the folder of the first commit alone with one", got, reads)
	}
	if len(asked) != 3 {
		t.Errorf("the caller's decision was asked of %v, want a file of each of the three commits", asked)
	}
	if got, err := vs.FolderVersions(t.Context(), repoOf, at("hub", model, model+"/"+named+"/onnx"), shown); err != nil || len(got) != 0 || reads != 1 || len(asked) != 3 {
		t.Errorf("folders of no commit: %v, %v, %d reads, asked %v; want nothing read and nothing asked", got, err, reads, asked)
	}
}
