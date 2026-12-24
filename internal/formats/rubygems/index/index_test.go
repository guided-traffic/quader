package index

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Lines of rubygems.org's info/nokogiri as served on 2026-12-18: a line before created_at was kept, platform lines, a line with two
// dependencies, ruby's two constraints in the order of their text, rubygems' constraint.
var nokogiri = []string{
	"1.3.1 |checksum:72355dfd8169956870b2c581111e638059e2c62251c6ffb8d40f7e3f36a246b9,created_at:2009-07-25T18:05:05Z",
	"1.3.1-x86-mswin32 |checksum:37a0547a3d4510baeaff07f9a8e7da4b0005061445fd846b6b34af822c7c5368,created_at:2009-07-25T18:05:05Z",
	"1.19.7-x86_64-linux-gnu racc:~> 1.4|checksum:25865ccb462f714e712fdf8906fde07849cb6704a808e3d629d75baa5af5dd3b," +
		"ruby:< 4.1.dev&>= 3.2,rubygems:>= 3.3.22,created_at:2026-11-02T18:22:52Z",
	"1.19.7 mini_portile2:~> 2.8.2,racc:~> 1.4|checksum:abe94507c54cb18f872777b16bdca4aad32b1abdc4c52fe843f1c80fbdf992b8," +
		"ruby:>= 3.2,created_at:2026-11-02T18:22:56Z",
}

// addressed are lines of files named by their content address: rubygems.org's info/content_addressable_test as served on 2026-12-24, and
// one whose key platform is written with an operator.
var addressed = []string{
	"0.2.1-58d0a144 |checksum:58d0a14412841da6358f403189a3433a9191820d2012920722fe45d0cb763e9f,ruby:~> 4.0.0," +
		"rubygems:>= 4.1.0.beta1,platform:arm64-darwin,created_at:2026-09-07T21:53:01Z",
	"0.2.1-58d0a144 |checksum:58d0a14412841da6358f403189a3433a9191820d2012920722fe45d0cb763e9f,platform:= arm64-darwin",
}

func TestR_GEMS_005_InfoLinesAreReadAndWrittenAsRubyGemsOrgWritesThem(t *testing.T) {
	for _, line := range append(addressed, nokogiri...) {
		l, err := ParseInfoLine(line + "\n")
		if err != nil {
			t.Fatal(err)
		}
		if got := l.String(); got != line {
			t.Errorf("read and written:\n got %s\nwant %s", got, line)
		}
	}
	l, _ := ParseInfoLine(nokogiri[2])
	if l.Version != "1.19.7" || l.Platform != "x86_64-linux-gnu" || len(l.Ruby) != 2 || l.Dependencies[0].Name != "racc" ||
		l.CreatedAt != "2026-11-02T18:22:52Z" {
		t.Errorf("read %+v", l)
	}
	if l, _ := ParseInfoLine(addressed[0]); l.Platform != "58d0a144" || l.BuiltFor != "arm64-darwin" {
		t.Errorf("a content-addressed file's line %+v", l)
	}
	if l, err := ParseInfoLine("2.0 a:>= 1|checksum:x,future:y"); err != nil || l.Checksum != "x" {
		t.Errorf("a field it does not know: %+v, %v", l, err)
	}
	for _, bad := range []string{"", " |checksum:x", "1.0 nodep|checksum:x", "1.0 :>= 1|checksum:x"} {
		if _, err := ParseInfoLine(bad); !untrusted.IsRefused(err) {
			t.Errorf("%q: %v, want a refusal", bad, err)
		}
	}
	doc := RenderInfo([]InfoLine{l})
	lines, err := ParseInfo(doc)
	if err != nil || len(lines) != 1 || !strings.HasPrefix(string(doc), "---\n1.19.7-x86_64-linux-gnu racc:~> 1.4|") || MD5(doc) == "" {
		t.Errorf("%q: %+v, %v", doc, lines, err)
	}
}

func TestR_GEMS_005_TheInfoLineOfAGemIsItsSpecifications(t *testing.T) {
	at := time.Date(2026, 12, 18, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	for file, want := range map[string]string{
		"quaderdemo-0.1.0.gem": "0.1.0 json:< 3&>= 2.0,rack:~> 3.0|checksum:c,ruby:>= 3.2,created_at:2026-12-18T08:30:00Z",
		"quaderdemo-0.2.0.rc1-x86_64-linux.gem": "0.2.0.rc1-x86_64-linux quaderdemo-core:= 0.2.0.rc1|checksum:c," +
			"created_at:2026-12-18T08:30:00Z",
		"Acme_Tools-1.0.gem": "1.0 quaderdemo:= 0.1.0,quaderdemo-core:!= 1.0.3&~> 1.0|checksum:c,created_at:2026-12-18T08:30:00Z",
	} {
		f, err := os.Open(filepath.Join("..", "gemfile", "testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		g, err := gemfile.Read(context.Background(), f, untrusted.DefaultLimits())
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got := FromSpec(g.Spec, "c", at).String(); got != want {
			t.Errorf("%s:\n got %s\nwant %s", file, got, want)
		}
	}
	s := gemfile.Spec{Name: "a", Version: gemver.MustParse("1.0"), Platform: gemver.Ruby}
	if got := FromSpec(s, "c", time.Time{}).String(); got != "1.0 |checksum:c" {
		t.Errorf("no dependency, no requirement, no time: %q", got)
	}
}

func TestR_GEMS_005_TheVersionsFileIsReadWrittenAndAddedUp(t *testing.T) {
	doc := "created_at: 2024-04-01T00:00:05Z\n---\n" +
		"rack 1.0.0,1.1.0,2.0.0.rc1 5f3c9c2b0d8e4a7b6c1d2e3f4a5b6c7d\n" +
		"nokogiri 1.19.7,1.19.7-x86_64-linux-gnu 0a1b\n" +
		"rack -1.1.0,3.0.0-java 9f8e\n" +
		"old 0.1\n"
	v, err := ParseVersions([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if v.CreatedAt != "2024-04-01T00:00:05Z" || len(v.Lines) != 4 || string(v.Render()) != doc {
		t.Fatalf("read %+v; written %q", v, v.Render())
	}
	if e := v.Lines[2].Versions[0]; !e.Removed || e.Version != "1.1.0" {
		t.Errorf("removal %+v", e)
	}
	if e := v.Lines[1].Versions[1]; e.Version != "1.19.7" || e.Platform != "x86_64-linux-gnu" {
		t.Errorf("platform %+v", e)
	}
	s := Fold("rack", []VersionsLine{v.Lines[0], v.Lines[2]})
	if got, want := JoinEntries(s.Versions)+" "+s.MD5, "1.0.0,2.0.0.rc1,3.0.0-java 9f8e"; s.Name != "rack" || got != want {
		t.Errorf("added up:\n got %s\nwant %s", got, want)
	}
	if h := VersionsHeader(time.Date(2026, 12, 18, 10, 30, 0, 0, time.FixedZone("CET", 3600))); h != "created_at: 2026-12-18T09:30:00Z\n---\n" {
		t.Errorf("header %q", h)
	}
	for _, bad := range []string{"no separator\n", "x ---\nrack 1.0 m\n", "---\nrack\n", "---\nrack 1.0,,2.0 m\n", "---\nr\xffck 1.0 m\n"} {
		if _, err := ParseVersions([]byte(bad)); !untrusted.IsRefused(err) {
			t.Errorf("%q: %v, want a refusal", bad, err)
		}
	}
	names := RenderNames([]string{"nokogiri", "rack"})
	if n, err := ParseNames(names); err != nil || strings.Join(n, ",") != "nokogiri,rack" || string(names) != "---\nnokogiri\nrack\n" {
		t.Errorf("names %q: %v, %v", names, n, err)
	}
}

func TestR_GEMS_005_InfoLinesAreInRubyGemsOrder(t *testing.T) {
	var lines []InfoLine
	for _, v := range []string{"1.10.0", "1.9.0-java", "1.9.0", "2.0.0.rc1", "1.9.0-arm64-darwin", "not a version", "2.0.0"} {
		version, platform, _ := strings.Cut(v, "-")
		lines = append(lines, InfoLine{Version: version, Platform: platform})
	}
	SortInfo(lines)
	var got []string
	for _, l := range lines {
		got = append(got, strings.TrimSuffix(l.Version+"-"+l.Platform, "-"))
	}
	want := "1.9.0 1.9.0-arm64-darwin 1.9.0-java 1.10.0 2.0.0.rc1 2.0.0 not a version"
	if strings.Join(got, " ") != want {
		t.Errorf("got %s\nwant %s", strings.Join(got, " "), want)
	}
}

func FuzzR_GEMS_005_ParseLines(f *testing.F) {
	for _, l := range nokogiri {
		f.Add(l)
	}
	f.Add("rack 1.0.0,-1.1.0,2.0-java 5f3c")
	f.Fuzz(func(t *testing.T, line string) {
		if l, err := ParseInfoLine(line); err == nil {
			if again, err := ParseInfoLine(l.String()); err != nil || again.Version != l.Version {
				t.Fatalf("%q written as %q reads as %+v, %v", line, l.String(), again, err)
			}
		}
		if l, err := ParseVersionsLine(line); err == nil {
			if again, err := ParseVersionsLine(l.String()); err != nil || again.Name != l.Name || len(again.Versions) != len(l.Versions) {
				t.Fatalf("%q written as %q reads as %+v, %v", line, l.String(), again, err)
			}
		}
	})
}
