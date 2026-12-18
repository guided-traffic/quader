package index

import (
	"slices"
	"strings"
	"testing"
)

// TestR_CUR_007_AChartIsReadFromItsPartOfTheIndex: ReadChart reads the versions of one chart as Read reads them, from the chart's part
// of an index laid out as helm repo index writes it, the root's keys after the entries included; a chart the index does not list has
// none, and an index of another layout is read whole.
func TestR_CUR_007_AChartIsReadFromItsPartOfTheIndex(t *testing.T) {
	laidOut := strings.Replace(upstreamFixture, "entries:\n", "", 1)
	laidOut = strings.Replace(laidOut, "serverInfo: {contextPath: /charts}\n", "serverInfo: {contextPath: /charts}\nentries:\n", 1) +
		"generated: \"2026-12-01T10:00:00Z\"\n"
	fourSpaces := strings.ReplaceAll(upstreamFixture, "\n  ", "\n    ")
	versions := func(up *Upstream) []string {
		var out []string
		for _, e := range up.Entries {
			out = append(out, e.Chart.Name+"@"+e.Version)
		}
		return out
	}
	for _, doc := range []string{upstreamFixture, laidOut, fourSpaces} {
		full, err := Read([]byte(doc), testBase)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		for _, v := range versions(full) {
			if strings.HasPrefix(v, "nginx@") {
				want = append(want, v)
			}
		}
		got, err := ReadChart([]byte(doc), testBase, "nginx")
		if err != nil || !slices.Equal(versions(got), want) || len(want) == 0 {
			t.Errorf("ReadChart(nginx) = %v, %v; want %v", versions(got), err, want)
		}
		if got, err := ReadChart([]byte(doc), testBase, "absent"); err != nil || len(got.Entries) != 0 {
			t.Errorf("ReadChart(absent) = %v, %v; want none", versions(got), err)
		}
	}
	if _, laid := chartPart([]byte(fourSpaces), "nginx"); laid {
		t.Error("an index indented by four spaces was read as helm repo index lays it out")
	}
	if part, laid := chartPart([]byte(laidOut), "nginx"); !laid || strings.Contains(string(part), "redis") || strings.Contains(string(part), "generated") {
		t.Errorf("the part of nginx is %q", part)
	}
}
