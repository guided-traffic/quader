package condapkg_test

import (
	"archive/tar"
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// The link scripts of testdata/acme-tools-1.0.0-0, in the order they run.
var toolsScripts = []string{"Scripts/.acme-tools-post-link.bat", "bin/.acme-tools-post-link.sh", "bin/.acme-tools-pre-unlink.sh"}

// R-CONDA-11570: of the files conda-package-handling 2.6.0 wrote (testdata/make-fixtures.sh), a .conda and a .tar.bz2 of one tree, the list
// of files names the link scripts, and the pass over the payload reads the text of each. Milliseconds; 1,406 and 941 bytes.
func TestR_CONDA_11570_TheLinkScriptsOfBothForms(t *testing.T) {
	for _, file := range []string{"acme-tools-1.0.0-0.conda", "acme-tools-1.0.0-0.tar.bz2"} {
		t.Run(file, func(t *testing.T) {
			p, err := read(t, fixture(t, file), file, "noarch")
			if err != nil || !p.LinkScriptsRead || !slices.Equal(p.LinkScripts, toolsScripts) {
				t.Fatalf("%q, read %t, %v", p.LinkScripts, p.LinkScriptsRead, err)
			}
			got, err := condapkg.ReadLinkScripts(t.Context(), fixture(t, file), fileName(t, file), p.LinkScripts)
			if err != nil {
				t.Fatal(err)
			}
			for i, text := range []string{"@echo off\necho linked\n", "#!/bin/sh\necho linked >> \"$PREFIX/.messages.txt\"\n", "#!/bin/sh\necho leaving\n"} {
				if s := got[i]; s.Name != toolsScripts[i] || s.Kind != scripttext.Text || s.Text != text || s.Lines != 2 {
					t.Errorf("%+v, want %s with %q", s, toolsScripts[i], text)
				}
			}
		})
	}
}

// pathsOf is a paths.json of the paths.
func pathsOf(paths ...string) entry {
	return entry{name: "info/paths.json", body: `{"paths":[{"path_type":"hardlink","_path":"` + strings.Join(paths, `"},{"_path":"`) + `"}],"paths_version":1}`}
}

// R-CONDA-11570: which files of the list are link scripts: those with an action a client runs, in the folder and with the ending of either
// system, python-scripts too, whichever package they are named for: a client runs the package's own post-unlink script never, and another
// package's pre-link script never. paths.json stands where the package has both lists. A
// package without a list, or with one Quader does not read, says nothing of them, and is stored all the same. Milliseconds; files under 2 KB.
func TestR_CONDA_11570_WhichFilesAreLinkScripts(t *testing.T) {
	defer condapkg.SetScriptBounds(1<<10, 1<<10)()
	const own = "bin/.acme-hello-post-link.sh"
	index := func(noarch string) string {
		return strings.Replace(indexHello, `"noarch":"python"`, `"noarch":"`+noarch+`"`, 1)
	}
	files := func(lines ...string) entry { return entry{name: "info/files", body: strings.Join(lines, "\n")} }
	var many []string // the names of one script in other letter cases
	for i := range scripttext.MaxScripts + 1 {
		name := []byte("acmehello")
		for bit := range 7 {
			name[bit] -= byte(i>>bit&1) * ('a' - 'A')
		}
		many = append(many, "bin/."+string(name[:4])+"-"+string(name[4:])+"-pre-link.sh")
	}
	for _, c := range []struct {
		name  string
		index string
		info  []entry
		want  []string
		read  bool
	}{
		{
			"each action, in the order they run", index("generic"),
			[]entry{pathsOf("bin/.acme-hello-pre-unlink.sh", own, "share/x", "bin/.acme-hello-pre-link.sh")},
			[]string{"bin/.acme-hello-pre-link.sh", own, "bin/.acme-hello-pre-unlink.sh"},
			true,
		},
		{"Windows, in another letter case", index("generic"), []entry{pathsOf("scripts/.Acme-Hello-Post-Link.BAT")}, []string{"scripts/.Acme-Hello-Post-Link.BAT"}, true},
		{
			"python-scripts of a noarch: python package", indexHello,
			[]entry{pathsOf("python-scripts/.acme-hello-post-link.sh", "python-scripts/.acme-hello-pre-unlink.bat")},
			[]string{"python-scripts/.acme-hello-post-link.sh", "python-scripts/.acme-hello-pre-unlink.bat"},
			true,
		},
		{"python-scripts where index.json names no python", index("generic"), []entry{pathsOf("python-scripts/.acme-hello-post-link.sh")}, []string{"python-scripts/.acme-hello-post-link.sh"}, true},
		{
			"scripts named for another package", index("generic"),
			[]entry{pathsOf("bin/.python-post-unlink.sh", "bin/.python-pre-unlink.sh", "Scripts/.python-post-link.bat", "bin/.python-pre-link.sh")},
			[]string{"Scripts/.python-post-link.bat", "bin/.python-pre-unlink.sh", "bin/.python-post-unlink.sh"},
			true,
		},
		{"no link script", index("generic"), []entry{pathsOf("bin/.acme-hello-post-unlink.sh", "bin/.-post-link.sh", "bin/acme-hello-post-link.sh", "bin/.acme-hello-post-link.bat",
			"Scripts/.acme-hello-post-link.sh", "share/bin/.acme-hello-post-link.sh", "etc/conda/activate.d/acme-hello.sh")}, nil, true},
		{"info/files alone", index("generic"), []entry{files("share/x", own+"\r", "", " bin/.acme-hello-pre-link.sh")}, []string{"bin/.acme-hello-pre-link.sh", own}, true},
		{"both lists", index("generic"), []entry{files(own), pathsOf("share/x")}, nil, true},
		{"a path twice", index("generic"), []entry{pathsOf(own, "./"+own)}, []string{own}, true},
		{"no list", index("generic"), nil, nil, false},
		{"a list past its bound", index("generic"), []entry{pathsOf(own, strings.Repeat("x", 1<<10))}, nil, false},
		{"no JSON", index("generic"), []entry{files(own), {name: "info/paths.json", body: `{"paths":[`}}, nil, false},
		{"a _path that is no string", index("generic"), []entry{{name: "info/paths.json", body: `{"paths":[{"_path":1}]}`}}, nil, false},
		{"a list that is a link", index("generic"), []entry{{name: "info/paths.json", body: "index.json", typ: tar.TypeSymlink}}, nil, false},
	} {
		p, err := read(t, condaOf(t, "acme-hello-1.0.0-py_0", append(infoOf(c.index), c.info...)), helloConda, "noarch")
		if err != nil || p.LinkScriptsRead != c.read || !slices.Equal(p.LinkScripts, c.want) {
			t.Errorf("%s: %q, read %t, %v; want %q, %t", c.name, p.LinkScripts, p.LinkScriptsRead, err, c.want, c.read)
		}
	}
	defer condapkg.SetScriptBounds(1<<20, 1<<10)()
	if p, err := read(t, condaOf(t, "acme-hello-1.0.0-py_0", append(infoOf(indexHello), pathsOf(many...))), helloConda, "noarch"); err != nil || p.LinkScriptsRead {
		t.Errorf("more scripts than a file may have: read %t, %v", p.LinkScriptsRead, err)
	}
}

// R-CONDA-11570: the pass goes over the whole payload. A script the payload does not hold is missing; a pre-link script it holds and the list
// does not name is a row too. A payload it does not pass to its end (the bound of its entries, an entry the reader refuses), one that holds
// a script under a second spelling, whose folder of scripts is a link, or that writes below info/ again, leaves every script unread, those
// read before too. None of this is an error, which the end of the job's time, a source that fails and a memory guard without room are.
// Milliseconds; files under 2 KB.
func TestR_CONDA_11570_ThePassOverAPayload(t *testing.T) {
	const first, second, pre = "bin/.acme-hello-post-link.sh", "bin/.acme-hello-pre-unlink.sh", "bin/.acme-hello-pre-link.sh"
	const stem = "acme-hello-1.0.0-py_0"
	payload := func(es ...entry) source {
		return zipOf(t, []member{
			{name: "metadata.json", body: []byte(`{"conda_pkg_format_version": 2}`)},
			{name: "pkg-" + stem + ".tar.zst", body: tarZst(t, es)},
			{name: "info-" + stem + ".tar.zst", body: tarZst(t, infoOf(indexHello))},
		})
	}
	one, two, other := entry{name: first, body: "echo 1\n"}, entry{name: "./" + second, body: "echo 2\n"}, entry{name: "share/x", body: "x"}
	again := func(name string) entry { return entry{name: name, body: "echo again\n"} }
	defer condapkg.SetScriptBounds(condapkg.MaxListBytes, 4)()
	row := func(name, kind string) string { return name + " " + kind }
	unread := []string{row(first, scripttext.NotRead), row(second, scripttext.NotRead)}
	for _, c := range []struct {
		name string
		file string
		src  source
		want []string
	}{
		{"both", helloConda, payload(two, one), []string{row(first, scripttext.Text), row(second, scripttext.Text)}},
		{"one is not in the payload", helloConda, payload(other, one), []string{row(first, scripttext.Text), row(second, scripttext.Missing)}},
		{
			"a pre-link script the list does not name", helloConda, payload(one, two, again(pre)),
			[]string{row(pre, scripttext.Text), row(first, scripttext.Text), row(second, scripttext.Text)},
		},
		{
			"a hard link and a symbolic one", helloConda,
			payload(other, entry{name: first, body: "share/x", typ: tar.TypeLink}, entry{name: second, body: "../share/x", typ: tar.TypeSymlink}),
			[]string{row(first, scripttext.NotRead), row(second, scripttext.NotFile)},
		},
		{"the bound behind the last", helloConda, payload(one, two, other, again("share/y"), again("share/z")), unread},
		{"a refused entry behind the last", helloConda, payload(one, two, again("../x")), unread},
		{"a script twice", helloConda, payload(one, two, again(first)), unread},
		{"a script in another letter case", helloConda, payload(one, two, again(strings.ToUpper(first))), unread},
		{"only in another letter case", helloConda, payload(two, again(strings.ToUpper(first))), unread},
		{"such a script in two letter cases", helloConda, payload(one, again(pre), again("bin/.Acme-Hello-Pre-Link.sh")), append([]string{row(pre, scripttext.NotRead)}, unread...)},
		{"a folder of scripts that is a link", helloConda, payload(two, again("share/.acme-hello-pre-link.sh"), entry{name: "Scripts", body: "share", typ: tar.TypeSymlink}), unread},
		{"info/ in the payload", helloConda, payload(one, two, again("info/paths.json")), unread},
		{"no package", helloConda, source("no zip archive"), unread},
		{"a .tar.bz2 with info/ behind its content too", "acme-hello-1.0.0-py_0.tar.bz2", fixture(t, "crafted-info-again.tar.bz2"), unread},
	} {
		got, err := condapkg.ReadLinkScripts(t.Context(), c.src, fileName(t, c.file), []string{first, second})
		var kinds []string
		for _, s := range got {
			kinds = append(kinds, row(s.Name, s.Kind))
			if (s.Text != "") != (s.Kind == scripttext.Text) {
				t.Errorf("%s: %s has the text %q", c.name, s.Kind, s.Text)
			}
		}
		if err != nil || !slices.Equal(kinds, c.want) {
			t.Errorf("%s: %q, %v; want %q", c.name, kinds, err, c.want)
		}
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := condapkg.ReadLinkScripts(ended, payload(one, two), fileName(t, helloConda), []string{first}); !errors.Is(err, context.Canceled) {
		t.Errorf("a run that ended: %+v, %v", got, err)
	}
	broken := errors.New("connection reset")
	src := eventSource{source: payload(one, two), event: func() error { return broken }}
	if got, err := condapkg.ReadLinkScripts(t.Context(), src, fileName(t, helloConda), []string{first}); !errors.Is(err, broken) {
		t.Errorf("a source that fails: %+v, %v", got, err)
	}
	full := formattest.WorkLedger{Refuse: true}
	_, err := condapkg.ReadLinkScripts(full.In(t.Context()), payload(one, two), fileName(t, helloConda), []string{first})
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy {
		t.Errorf("a guard without room: %v", err)
	}
	var l formattest.WorkLedger
	if _, err := condapkg.ReadLinkScripts(l.In(t.Context()), payload(one, two), fileName(t, helloConda), []string{first}); err != nil || l.Charged == 0 || l.Held != 0 {
		t.Errorf("%d bytes charged, %d held, %v", l.Charged, l.Held, err)
	}
}

// R-CONDA-11570: the texts of one file are kept up to the host's bound together; the scripts past it keep their names and say that their
// text was not read. Milliseconds; one file of about 400 KB.
func TestR_CONDA_11570_TheTextsOfAFileAreBounded(t *testing.T) {
	const stem = "acme-hello-1.0.0-py_0"
	paths := []string{"bin/.acme-hello-pre-link.sh", "bin/.acme-hello-post-link.sh", "bin/.acme-hello-pre-unlink.sh", "python-scripts/.acme-hello-post-link.sh", "Scripts/.acme-hello-post-link.bat"}
	var es []entry
	for _, p := range paths {
		es = append(es, entry{name: p, body: noise(120 << 10)})
	}
	src := zipOf(t, []member{
		{name: "metadata.json", body: []byte(`{}`)},
		{name: "pkg-" + stem + ".tar.zst", body: tarZst(t, es)},
		{name: "info-" + stem + ".tar.zst", body: tarZst(t, infoOf(indexHello))},
	})
	got, err := condapkg.ReadLinkScripts(t.Context(), src, fileName(t, helloConda), paths)
	if err != nil {
		t.Fatal(err)
	}
	if kept, fits := scripttext.Kept(got); !fits || len(kept) != 5 || got[3].Kind != scripttext.Text || got[4].Kind != scripttext.NotRead || got[4].Text != "" {
		t.Errorf("fits %t; the last two are %s and %s", fits, got[3].Kind, got[4].Kind)
	}
}

// R-CONDA-11570: the pass has the two minutes the page of the format states, more than the time an archive's inspection has by default.
// Microseconds.
func TestR_CONDA_11570_TheTimeOfThePass(t *testing.T) {
	ctx, cancel := condapkg.PayloadContext(t.Context())
	defer cancel()
	if end, ok := ctx.Deadline(); !ok || time.Until(end) < 110*time.Second || time.Until(end) > 2*time.Minute {
		t.Errorf("the pass ends in %s, %t", time.Until(end), ok)
	}
	defer condapkg.SetPayloadTime(time.Nanosecond)()
	const script = "bin/.acme-tools-post-link.sh"
	got, err := condapkg.ReadLinkScripts(t.Context(), fixture(t, "acme-tools-1.0.0-0.conda"), fileName(t, "acme-tools-1.0.0-0.conda"), []string{script})
	if err != nil || len(got) != 1 || got[0].Kind != scripttext.NotRead {
		t.Errorf("a pass whose time is up: %+v, %v", got, err)
	}
}

// noise is n bytes of letters a compressor makes little of.
func noise(n int) string {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the content of a test's file
	b := make([]byte, n)
	for i := range b {
		b[i] = 'a' + byte(r.IntN(26))
	}
	return string(b)
}
