package chartarchive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

type entry struct {
	name, body, link string
	flag             byte
}

// archive writes a chart archive of a few hundred bytes, as `helm package` lays one out: every file below the chart's directory.
func archive(t *testing.T, entries ...entry) *bytes.Reader {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if e.flag != 0 {
			h.Typeflag, h.Linkname, h.Size = e.flag, e.link, 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

// docs is what the OCI format's chart page asks for.
const docs = Readme | Values

// helm is what the Helm format asks for.
const helm = Readme | Values | ChartYAML | Requirements

// refused is the old "invalid": an error that is no bound crossed.
func refused(err error) bool { return err != nil && !untrusted.IsTooLarge(err) }

// R-OCI-042: the README and values.yaml at the chart's root; a subchart's README and a link are not the chart's.
func TestR_OCI_042_ReadsTheReadmeAndTheValuesAtTheChartsRoot(t *testing.T) {
	got := Read(context.Background(), archive(t,
		entry{name: "web/Chart.yaml", body: "apiVersion: v2\nname: web\n"},
		entry{name: "web/charts/redis/README.md", body: "# not this one"},
		entry{name: "web/templates/README.md", body: "# nor this one"},
		entry{name: "web/README.txt", body: "plain"},
		entry{name: "web/README.md", body: "# web\n\nThe chart."},
		entry{name: "web/values.yaml", body: "replicaCount: 2\n"},
		entry{name: "web/LICENSE", flag: tar.TypeSymlink, link: "../README.md"},
	), docs)
	if got.Err != nil || got.ReadmeName != "README.md" || got.Readme != "# web\n\nThe chart." || !got.HasValues || got.Values != "replicaCount: 2\n" {
		t.Fatalf("%+v", got)
	}
	if got.ChartYAML != nil {
		t.Errorf("Chart.yaml was read without being asked for: %q", got.ChartYAML)
	}
}

// R-OCI-042: a link entry is never followed, even when its name is the README's; a chart without values has none; a file over the
// bound is cut and marked; a link that leaves the archive refuses the whole read.
func TestR_OCI_042_BoundsAndLinks(t *testing.T) {
	linked := Read(context.Background(), archive(t,
		entry{name: "web/README.md", flag: tar.TypeSymlink, link: "Chart.yaml"},
		entry{name: "web/Chart.yaml", body: "name: web"},
	), docs)
	if linked.Readme != "" || linked.HasValues || linked.Err != nil {
		t.Errorf("a link was read or a chart without values has some: %+v", linked)
	}
	big := Read(context.Background(), archive(t, entry{name: "web/values.yaml", body: strings.Repeat("a: b\n", MaxFileBytes/4)}), docs)
	if !big.ValuesCut || len(big.Values) != MaxFileBytes {
		t.Errorf("an oversized file: cut %v, %d bytes", big.ValuesCut, len(big.Values))
	}
	escaping := Read(context.Background(), archive(t, entry{name: "web/README.md", flag: tar.TypeSymlink, link: "../../etc/passwd"}), docs)
	if !refused(escaping.Err) {
		t.Errorf("a link out of the archive: %+v", escaping)
	}
	if got := Read(context.Background(), bytes.NewReader([]byte("not a gzip")), docs); got.Err == nil {
		t.Errorf("no archive: %+v", got)
	}
}

// R-HELM-005: Chart.yaml and requirements.yaml at the chart's root, a byte order mark removed; requirements.yaml is returned for a v2
// chart too, since Helm's loader reads it over every chart; a subchart's files are not the chart's; an empty requirements.yaml is
// present, a missing one absent.
func TestR_HELM_005_ReadsChartYAMLAndRequirementsAtTheChartsRoot(t *testing.T) {
	v1 := Read(context.Background(), archive(t,
		entry{name: "db/requirements.yaml", body: "dependencies:\n- name: mysql\n  repository: '@stable'\n"},
		entry{name: "db/charts/mysql/Chart.yaml", body: "name: mysql\n"},
		entry{name: "db/charts/mysql/requirements.yaml", body: "dependencies: []\n"},
		entry{name: "db/Chart.yaml", body: "\xEF\xBB\xBFname: db\nversion: 1.0.0\n"},
		entry{name: "db/values.yaml", body: "a: 1\n"},
	), helm)
	if v1.Err != nil || string(v1.ChartYAML) != "name: db\nversion: 1.0.0\n" || !strings.Contains(string(v1.RequirementsYAML), "mysql") || v1.Values != "a: 1\n" {
		t.Fatalf("v1 chart: %+v", v1)
	}
	v2 := Read(context.Background(), archive(t,
		entry{name: "web/Chart.yaml", body: "apiVersion: v2\nname: web\nversion: 0.1.0\n"},
		entry{name: "web/requirements.yaml", body: ""},
	), ChartYAML|Requirements)
	if v2.Err != nil || string(v2.ChartYAML) != "apiVersion: v2\nname: web\nversion: 0.1.0\n" || v2.RequirementsYAML == nil || len(v2.RequirementsYAML) != 0 {
		t.Fatalf("v2 chart with an empty requirements.yaml: %+v", v2)
	}
	if none := Read(context.Background(), archive(t, entry{name: "web/Chart.yaml", body: "name: web\n"}), helm); none.Err != nil || none.RequirementsYAML != nil {
		t.Errorf("no requirements.yaml: %+v", none)
	}
}

// R-HELM-005: `helm package` writes a dependency that lies in charts/ both unpacked and as an archive twice. Equal copies are one file, on
// the upload's walk and on the page's; copies that differ refuse the read with the file's name (Q-HELM-46).
func TestR_HELM_005_AFilePackedTwiceIsReadOnceWhenTheCopiesAreEqual(t *testing.T) {
	packed := func(first, second string) *bytes.Reader {
		return archive(t,
			entry{name: "web/Chart.yaml", body: "name: web\n"},
			entry{name: "web/charts/db/Chart.yaml", body: first},
			entry{name: "web/charts/db/values.yaml", body: "a: 1\n"},
			entry{name: "web/charts/db/Chart.yaml", body: second},
			entry{name: "web/charts/db/values.yaml", body: "a: 1\n"},
			entry{name: "web/README.md", body: "# web\n"},
		)
	}
	for walk, want := range map[string]Member{"the upload": helm, "the page": docs} {
		if got := Read(context.Background(), packed("version: 0.1.0\n", "version: 0.1.0\n"), want); got.Err != nil || got.Readme != "# web\n" {
			t.Errorf("%s, equal copies: %+v", walk, got)
		}
		got := Read(context.Background(), packed("version: 0.1.0\n", "version: 0.2.0\n"), want)
		if !refused(got.Err) || !strings.Contains(got.Err.Error(), `"web/charts/db/Chart.yaml" twice, and the two copies differ`) {
			t.Errorf("%s, copies that differ: %v", walk, got.Err)
		}
	}
}

// R-HELM-005: Chart.yaml at its bound is read and one byte above refuses the read, as requirements.yaml above its bound does, never
// cut; a name Helm's loader reads differently from the walk refuses the read where Chart.yaml is asked for, and not for the page.
func TestR_HELM_005_AMemberAboveItsBoundOrAnAmbiguousNameRefusesTheRead(t *testing.T) {
	at := Read(context.Background(), archive(t, entry{name: "web/Chart.yaml", body: strings.Repeat("#", MaxChartYAML)}), helm)
	if at.Err != nil || len(at.ChartYAML) != MaxChartYAML {
		t.Errorf("Chart.yaml of 128 KiB: %v, %d bytes", at.Err, len(at.ChartYAML))
	}
	for name, a := range map[string][]entry{
		"Chart.yaml of 128 KiB and one byte":       {{name: "web/Chart.yaml", body: strings.Repeat("#", MaxChartYAML+1)}},
		"requirements.yaml of 64 KiB and one byte": {{name: "web/Chart.yaml", body: "name: web\n"}, {name: "web/requirements.yaml", body: strings.Repeat("#", MaxRequirementsYAML+1)}},
	} {
		if got := Read(context.Background(), archive(t, a...), helm); !untrusted.IsTooLarge(got.Err) || got.RequirementsYAML != nil {
			t.Errorf("%s: %v, want a bound crossed and nothing of it", name, got.Err)
		}
	}
	for name, a := range map[string][]entry{
		"a second top directory":  {{name: "web/Chart.yaml", body: "name: web\n"}, {name: "other/Chart.yaml", body: "name: other\n"}},
		"a path cleaning changes": {{name: "web/Chart.yaml", body: "name: web\n"}, {name: "web/./requirements.yaml", body: "dependencies: []\n"}},
		"a backslash":             {{name: "web/Chart.yaml", body: "name: web\n"}, {name: `web\requirements.yaml`, body: "dependencies: []\n"}},
		"a file at the top":       {{name: "Chart.yaml", body: "name: web\n"}},
		"a Chart.yaml twice":      {{name: "web/Chart.yaml", body: "name: web\n"}, {name: "web/chart.yaml", body: "name: other\n"}},
		"requirements.yaml twice": {{name: "web/Chart.yaml", body: "name: web\n"}, {name: "web/requirements.yaml"}, {name: "web/Requirements.yaml"}},
	} {
		if got := Read(context.Background(), archive(t, a...), helm); !refused(got.Err) {
			t.Errorf("%s: %v, want refused", name, got.Err)
		}
		if got := Read(context.Background(), archive(t, a...), docs); got.Err != nil {
			t.Errorf("%s for the page: %v, want read", name, got.Err)
		}
	}
}
