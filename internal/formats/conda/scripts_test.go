package conda

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// linked is a package with three link scripts, one of them named for another package.
func linked(name string) condatest.Spec {
	return condatest.Spec{Name: name, Version: "1.0", Build: "h0_0", Paths: true, Files: map[string]string{
		"bin/." + name + "-pre-unlink.sh": "echo leaving\n", "bin/." + name + "-post-link.sh": "#!/bin/sh\necho linked\n", "bin/.other-post-link.sh": "exit 1\n",
	}}
}

// linkedWant are its scripts as a page shows them, and linkedNames as it names them.
func linkedWant(name string) []scripttext.Script {
	return []scripttext.Script{
		{Name: "bin/." + name + "-post-link.sh", Kind: scripttext.Text, Size: 22, Lines: 2, Text: "#!/bin/sh\necho linked\n"},
		{Name: "bin/.other-post-link.sh", Kind: scripttext.Text, Size: 7, Lines: 1, Text: "exit 1\n"},
		{Name: "bin/." + name + "-pre-unlink.sh", Kind: scripttext.Text, Size: 13, Lines: 1, Text: "echo leaving\n"},
	}
}

func linkedNames(name string) []string {
	return []string{"bin/." + name + "-post-link.sh", "bin/.other-post-link.sh", "bin/." + name + "-pre-unlink.sh"}
}

// scriptsFixture is the package file of check 40 (R-CONDA-11570): the upload's commit hands the names to the host, the job's reader the
// texts.
func scriptsFixture() *formattest.ScriptsFixture {
	s := linked("acme-tool")
	return &formattest.ScriptsFixture{
		Package: s.Name, Version: s.Version, Label: noarch, Seed: uploaded(s), Want: linkedWant(s.Name),
		Read: func(ctx context.Context, file []byte, _ string) ([]scripttext.Script, bool, error) {
			fn, err := condapkg.ParseFileName(condatest.FileName(s))
			if err != nil {
				return nil, false, err
			}
			list, err := condapkg.ReadLinkScripts(ctx, formattest.Spool(file), fn, linkedNames(s.Name))
			return list, true, err
		},
	}
}

// namesStore is a data port that answers the names of the versions' link scripts.
type namesStore struct {
	*twin
	names map[int64][]string
}

func (s namesStore) ScriptNames(context.Context, []int64) (map[int64][]string, error) {
	return s.names, nil
}

// runCases are what a client runs of a version (check 11, R-UI-221, R-CONDA-11570): the link scripts by their paths, in the order they run;
// nothing is said until those of every file are known.
func runCases() []formattest.RunCase {
	of := func(name string, names map[int64][]string, want []formats.Run) formattest.RunCase {
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: namesStore{newTwin(), names}}, Version: formats.ViewVersion{ID: 1, Package: "acme-tool", Version: "1.0"}, Want: want,
		}
	}
	return []formattest.RunCase{
		of("three scripts", map[int64][]string{1: {"Scripts/.acme-tool-pre-unlink.bat", "bin/.acme-tool-pre-link.sh", "bin/.acme-tool-post-link.sh"}},
			[]formats.Run{{Kind: formats.RunLinkScripts, Names: []string{"bin/.acme-tool-pre-link.sh", "bin/.acme-tool-post-link.sh", "Scripts/.acme-tool-pre-unlink.bat"}}}),
		of("no link script", map[int64][]string{1: nil}, []formats.Run{}),
		of("files not read yet", nil, nil),
	}
}

// TestR_CONDA_11570_TheCommitNamesTheLinkScripts: the commit that stores an uploaded file writes the names of its link scripts and queues the
// reading of their texts, for a package that has one alone; one without a list of its files says nothing of them. A list of versions does
// not read them. In process, three packages of under 1.2 KB, milliseconds.
func TestR_CONDA_11570_TheCommitNamesTheLinkScripts(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	tw := twinOf(h)
	tw.hosts = []*formattest.Host{h}
	for _, c := range []struct {
		spec  condatest.Spec
		state string
		want  []scripttext.Script
	}{
		{linked("acme-tool"), scripttext.Read, condapkg.PendingLinkScripts(linkedNames("acme-tool"))},
		{condatest.Spec{Name: "acme-none", Version: "1.0", Build: "h0_0", Paths: true}, scripttext.Read, nil},
		{condatest.Spec{Name: "acme-bare", Version: "1.0", Build: "h0_0"}, scripttext.Unread, nil},
	} {
		if err := uploaded(c.spec)(h); err != nil {
			t.Fatal(err)
		}
		file, got, ok, err := h.VersionScripts(t.Context(), c.spec.Name, "1.0", "")
		if err != nil || !ok || file.State != c.state || !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v with %+v, %t, %v; want %s with %+v", c.spec.Name, file, got, ok, err, c.state, c.want)
		}
	}
	if want := []string{"1:acme-tool"}; !slices.Equal(tw.scriptJobs, want) {
		t.Errorf("the reading is queued for %v, want %v", tw.scriptJobs, want)
	}
	_, v, _ := h.VersionRows("acme-tool", "1.0")
	for want, runs := range map[formats.ViewFields][]formats.Run{
		formats.ViewSummary: nil, formats.ViewDetails: {{Kind: formats.RunLinkScripts, Names: linkedNames("acme-tool")}},
	} {
		if got, err := (viewAdapter{}).Describe(t.Context(), h, []formats.ViewVersion{{ID: v.ID}}, want, nil); err != nil || !reflect.DeepEqual(got[v.ID].Runs, runs) {
			t.Errorf("fields %d: %+v, %v; want %+v", want, got[v.ID].Runs, err, runs)
		}
	}
}

// TestR_CONDA_11570_ACopyKeepsTheLinkScripts: a copied file has the link scripts of the file it is a copy of, texts included, and none of
// it is read again; where the source waits for its texts the copy's reading is queued too, and what is not known of the source is not known of
// the copy. In process, one package of under 1.2 KB, milliseconds.
func TestR_CONDA_11570_ACopyKeepsTheLinkScripts(t *testing.T) {
	names := linkedNames("acme-lib")
	for _, c := range []struct {
		what string
		read bool // the state the source is left in: read with scripts, or unread
		list []scripttext.Script
		jobs []string
	}{
		{"texts", true, linkedWant("acme-lib"), nil},
		{"names", true, condapkg.PendingLinkScripts(names), []string{"2:acme-lib"}},
		{"unread", false, nil, nil},
	} {
		src, dst, _, tw := copyHosts(t, linked("acme-lib"))
		tw.hosts = []*formattest.Host{src, dst}
		file, _, _, err := src.VersionScripts(t.Context(), "acme-lib", "1.0", "")
		if err != nil {
			t.Fatal(err)
		}
		if err := src.WriteCopy(t.Context(), copyRequest(t.Context(), t, src), func(_ formats.Tx, w formats.PackageWriter) error {
			return w.SetScripts(t.Context(), formats.ItemRef{ID: file.ItemID, Path: file.Path}, c.read, c.list)
		}); err != nil {
			t.Fatal(err)
		}
		tw.scriptJobs = nil
		if err := copyVersion(t.Context(), t, src, dst, tw, "1.0"); err != nil {
			t.Fatal(err)
		}
		state := map[bool]string{true: scripttext.Read, false: scripttext.Unread}[c.read]
		got, list, ok, err := dst.VersionScripts(t.Context(), "acme-lib", "1.0", "")
		if err != nil || !ok || got.State != state || !slices.Equal(list, c.list) || !slices.Equal(tw.scriptJobs, c.jobs) {
			t.Errorf("%s: %+v with %+v, %t, %v, queued %v; want %s with %+v, %v", c.what, got, list, ok, err, tw.scriptJobs, state, c.list, c.jobs)
		}
	}
}

// TestR_CONDA_11570_AFileIsNamedByItsSubdirAndBuild: the files of a version are told apart by their subdir, by the build where a subdir has
// more than one, and by the form where a build is stored in both. Unit, microseconds.
func TestR_CONDA_11570_AFileIsNamedByItsSubdirAndBuild(t *testing.T) {
	var files []rows.ViewFile
	want := map[string]string{
		"noarch/a-1-0.conda": "noarch", "linux-64/a-1-py313_0.conda": "linux-64 py313_0", "linux-64/a-1-py314_0.conda": "linux-64 py314_0 .conda",
		"linux-64/a-1-py314_0.tar.bz2": "linux-64 py314_0 .tar.bz2",
	}
	for _, p := range slices.Sorted(maps.Keys(want)) {
		cp, _ := parsePath(p)
		files = append(files, rows.ViewFile{Subdir: cp.subdir, File: cp.file.String()})
	}
	if got := fileLabels(files); !maps.Equal(got, want) {
		t.Errorf("the files are named %v, want %v", got, want)
	}
}
