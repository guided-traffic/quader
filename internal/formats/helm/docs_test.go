package helm

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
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
// row, never the archive: the data port offers the view no way to open one, and a row whose text differs from the archive's is what the
// page shows. A copy takes the row's text along, and queues the read in the target for a row the source holds unread (Q-HELM-42). Unit,
// milliseconds; archives of a few hundred bytes and one of 70 KiB.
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
	if len(tw.facts.blobs) != 0 || len(tw.facts.described) != 0 {
		t.Fatalf("an upload queued a read (%d) or held an archive for one (%d)", len(tw.facts.described), len(tw.facts.blobs))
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
	if n := len(twinOf(dst).facts.described); n != 0 {
		t.Fatalf("a copy of a row that was read queued %d reads", n)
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
	if err := copyChart(t, src, dst, "small", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if got := twinOf(dst).facts.described; len(got) != 1 || got[0] != (vkey{2, "small", "1.0.0"}) {
		t.Fatalf("a copy of an unread row queued %v, want the target's read", got)
	}
}

// TestR_HELM_021_ARemotesArchiveIsReadByTheJobItsFillQueues: a remote's fill stores the archive without reading it and queues the job
// helm-describe for the version, which reads the stored archive once into the row; until then the page shows neither README nor
// values (Q-HELM-42). Unit, an index of one entry and an archive of a few hundred bytes.
func TestR_HELM_021_ARemotesArchiveIsReadByTheJobItsFillQueues(t *testing.T) {
	ctx := context.Background()
	e := upstreamEntry{kitChart, kitKept, chartOf(kitChart, kitKept, "fill")}
	h := remoteHost(kitRemote([]upstreamEntry{e}))
	if err := h.FillUpstream(ctx, fileIndex); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Fill(ctx, formats.Path{Path: ArchivePath(kitChart, kitKept)}, mediaArchive, e.archive, nil); err != nil {
		t.Fatalf("the fill of an archive: %v", err)
	}
	tw := twinOf(h)
	repoID := h.Ref().ID
	if _, ok := rowDocs(t, tw, repoID, kitChart, kitKept); ok || len(tw.facts.described) != 1 {
		t.Fatalf("after the fill: row read %v, %d reads queued, want unread and one", ok, len(tw.facts.described))
	}
	full := formats.ViewSummary | formats.ViewDetails | formats.ViewFacts | formats.ViewReadme
	if d := viewOf(t, h, kitChart, kitKept, full); d.HasReadme || d.Metadata[memberChartFiles] != nil {
		t.Fatalf("an unread row shows %+v", d)
	}
	tw.holdArchive(e.archive)
	if opened := tw.runDescribes(ctx); opened != 1 {
		t.Fatalf("the job opened %d archives, want 1", opened)
	}
	d := viewOf(t, h, kitChart, kitKept, full)
	files, _ := asJSON(t, d.Metadata)["chartFiles"].(map[string]any)
	if files["values"] != "# fill\nreplicaCount: 1\n" || !strings.Contains(d.Readme, readmeSample) {
		t.Fatalf("after the job: %v, README %q", files, d.Readme)
	}
	if opened := tw.runDescribes(ctx); opened != 0 {
		t.Fatalf("a second run opened %d archives", opened)
	}
}
