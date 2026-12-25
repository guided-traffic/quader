package helm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// rowDocs reads the README and values the twin's row of a version holds; ok is false for a row that holds none.
func rowDocs(t *testing.T, tw *twin, repoID int64, name, version string) (chartarchive.Docs, bool) {
	t.Helper()
	if _, found, err := tw.Version(context.Background(), nil, repoID, name, version); err != nil || !found {
		t.Fatalf("the row of %s %s: %v %v", name, version, found, err)
	}
	tw.mu.Lock()
	defer tw.mu.Unlock()
	return chartarchive.ParseDocs(tw.versions[vkey{repoID, name, version}].Files)
}

// TestR_HELM_021_AnUploadKeepsItsReadmeAndValuesAndTheViewReadsTheRow: the upload's one walk reads the README and the values, bounded as
// the page shows them (a README of 70 KiB cut at 64 KiB and marked), and keeps them with the version's row; the version's page reads the
// row, never the archive: a row whose text differs from the archive's is what the page shows. A copy takes the row's text along
// (Q-HELM-42), and one of a row nothing read the archive of is refused (Q-HELM-901). Unit, milliseconds; archives of a few hundred bytes
// and one of 70 KiB.
func TestR_HELM_021_AnUploadKeepsItsReadmeAndValuesAndTheViewReadsTheRow(t *testing.T) {
	src, dst := copyPair(t)
	long := "# Big\n" + strings.Repeat("a", 70<<10)
	r, err := pushForm(src, "big-1.0.0.tgz", tarOf("big", map[string]string{
		"Chart.yaml": chartYAML("big", "1.0.0"), "README.md": long, "values.yaml": "replicaCount: 3\n",
	}))
	wantAnswer(t, r, err, http.StatusCreated, "")
	tw := twinOf(src)
	docs, ok := rowDocs(t, tw, 1, "big", "1.0.0")
	if !ok || !docs.ReadmeCut || len(docs.Readme) != chartarchive.MaxFileBytes || docs.ReadmeName != "README.md" ||
		!docs.HasValues || docs.Values != "replicaCount: 3\n" || docs.ValuesCut || docs.Unreadable != "" {
		t.Fatalf("the row keeps %v %+v", ok, docs)
	}

	// The page shows the row: a row whose values differ from the archive's shows the row's.
	tw.mu.Lock()
	k := vkey{1, "big", "1.0.0"}
	row := tw.versions[k]
	row.Files = chartarchive.Docs{Readme: "# Kept\n", ReadmeName: "README.md", Values: "kept: true\n", HasValues: true}.JSON()
	tw.versions[k] = row
	tw.mu.Unlock()
	d := viewOf(t, src, "big", "1.0.0", formats.ViewSummary|formats.ViewDetails|formats.ViewFacts|formats.ViewReadme)
	files, _ := asJSON(t, d.Metadata)["chartFiles"].(map[string]any)
	if files["values"] != "kept: true\n" || d.Readme != "# Kept\n" || !d.HasReadme {
		t.Fatalf("the page shows %v and README %q, want the row's", files, d.Readme)
	}

	// A copy carries the row's text; the target reads no archive.
	if err := copyChart(t, src, dst, "big", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if got, ok := rowDocs(t, twinOf(dst), 2, "big", "1.0.0"); !ok || got.Values != "kept: true\n" {
		t.Fatalf("the copy's row keeps %v %+v", ok, got)
	}
	if err := push("small", "1.0.0")(src); err != nil {
		t.Fatal(err)
	}
	tw.mu.Lock()
	k = vkey{1, "small", "1.0.0"}
	row = tw.versions[k]
	row.Files = nil
	tw.versions[k] = row
	tw.mu.Unlock()
	if err := copyChart(t, src, dst, "small", "1.0.0"); !hasCode(err, errs.CodeUploadWouldBeRefused) {
		t.Fatalf("a copy of a row whose archive nothing read: %v", err)
	}
}

// fetch fills an archive into the remote h as the engine does: the format's fill inspection of the spooled bytes, then the commit.
func fetch(t *testing.T, h *formattest.Host, name, version string, archive []byte) {
	t.Helper()
	ctx := context.Background()
	p := formats.Path{Path: ArchivePath(name, version)}
	fi := formats.CapabilitiesOf(h.Format()).Remote
	if fi.Fill == nil || !fi.Fill.InspectsFill(p) || fi.FillStreams == nil || !fi.FillStreams.StreamsFill(p) {
		t.Fatalf("%s: the fill hook %v, streaming %v; want one that streams", p.Path, fi.Fill, fi.FillStreams)
	}
	ins, err := fi.Fill.InspectFill(ctx, formats.RemoteContext{}, p, formattest.Spool(archive))
	if err != nil {
		t.Fatalf("the inspection of %s: %v", p.Path, err)
	}
	if _, err := h.Fill(ctx, p, mediaArchive, archive, ins); err != nil {
		t.Fatalf("the fill of %s: %v", p.Path, err)
	}
}

// TestR_HELM_021_ARemotesArchiveIsReadByItsFill: a remote's fill reads the archive as an upload does while it streams, and keeps the
// README and values with the version's row in its own transaction, so the version's page shows them at once (Q-HELM-901); a provenance
// file is not read. A spool that fails and a fetch that ended fail the fill, and nothing is said of the chart. Unit, an index of one
// entry and an archive of a few hundred bytes.
func TestR_HELM_021_ARemotesArchiveIsReadByItsFill(t *testing.T) {
	e := upstreamEntry{kitChart, kitKept, chartOf(kitChart, kitKept, "fill")}
	h := remoteHost(kitRemote([]upstreamEntry{e}))
	if err := h.FillUpstream(context.Background(), fileIndex); err != nil {
		t.Fatal(err)
	}
	fetch(t, h, e.name, e.version, e.archive)
	d := viewOf(t, h, kitChart, kitKept, formats.ViewSummary|formats.ViewDetails|formats.ViewFacts|formats.ViewReadme)
	files, _ := asJSON(t, d.Metadata)["chartFiles"].(map[string]any)
	if files["values"] != "# fill\nreplicaCount: 1\n" || !strings.Contains(d.Readme, readmeSample) {
		t.Fatalf("after the fill: %v, README %q", files, d.Readme)
	}

	fi := formats.CapabilitiesOf(h.Format()).Remote.Fill
	p := formats.Path{Path: ArchivePath(kitChart, kitKept)}
	if fi.InspectsFill(formats.Path{Path: p.Path + suffixProvenance}) || fi.InspectsFill(remoteIndexPath()) {
		t.Error("the fill of a provenance file or of the index is inspected")
	}
	broken := errors.New("the spool failed")
	if ins, err := fi.InspectFill(context.Background(), formats.RemoteContext{}, p, failingSpool{formattest.Spool(e.archive), broken}); !errors.Is(err, broken) {
		t.Errorf("a spool that fails: %+v %v, want its error", ins, err)
	}
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if ins, err := fi.InspectFill(ended, formats.RemoteContext{}, p, formattest.Spool(e.archive)); !errors.Is(err, context.Canceled) {
		t.Errorf("a fetch that ended: %+v %v, want its error", ins, err)
	}
}

// failingSpool fails its second read.
type failingSpool struct {
	formats.Spooled
	err error
}

func (s failingSpool) Open() (io.ReadCloser, error) {
	rc, err := s.Spooled.Open()
	return struct {
		io.Reader
		io.Closer
	}{io.MultiReader(io.LimitReader(rc, 20), iotest.ErrReader(s.err)), rc}, err
}
