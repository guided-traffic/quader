package debfile

import (
	"archive/tar"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// scriptsDeb is a package file with the entries beside control in its control archive and the data archive given.
func scriptsDeb(t *testing.T, how string, data []byte, es ...tarEntry) []byte {
	t.Helper()
	return arOf(
		arMember{"debian-binary", "2.0\n"},
		arMember{"control.tar" + how, string(compress(t, how, tarOf(t, append([]tarEntry{{name: "./control", data: goodControl}}, es...)...)))},
		arMember{"data.tar.gz", string(data)},
	)
}

func emptyData(t *testing.T) []byte {
	t.Helper()
	return compress(t, ".gz", tarOf(t, tarEntry{name: "./", typeflag: tar.TypeDir}))
}

// TestR_DEB_3980_TheScriptsOfDpkgDebAreRead: the maintainer scripts of the package files dpkg-deb built with xz, Zstandard and gzip are
// read alike, with their size, lines and text, in the order a page names them. Unit, milliseconds, the 1.7 KiB fixtures.
func TestR_DEB_3980_TheScriptsOfDpkgDebAreRead(t *testing.T) {
	want := []scripttext.Script{
		{Name: "config", Kind: scripttext.Text, Size: 63, Lines: 4, Text: "#!/bin/sh\nset -e\n. /usr/share/debconf/confmodule\ndb_go || true\n"},
		{Name: "postinst", Kind: scripttext.Text, Size: 89, Lines: 6, Text: "#!/bin/sh\nset -e\n\nif [ \"$1\" = configure ]; then\n\techo \"quader-docs is ready: Grüße\"\nfi\n"},
		{Name: "prerm", Kind: scripttext.Text, Size: 24, Lines: 3, Text: "#!/bin/sh\nset -e\nexit 0\n"},
	}
	for _, how := range []string{"xz", "zstd", "gzip"} {
		c, err := contentsOf(t, readFixture(t, "quader-docs_1.2.0-1_all."+how+".deb"), "quader-docs")
		if err != nil {
			t.Fatalf("%s: %v", how, err)
		}
		wantScripts(t, how, c, want...)
	}
}

func wantScripts(t *testing.T, what string, c *Contents, want ...scripttext.Script) {
	t.Helper()
	if c == nil || !c.ScriptsRead || len(c.Scripts) != len(want) {
		t.Fatalf("%s: %+v, want %d scripts read", what, c, len(want))
	}
	for i, s := range c.Scripts {
		if s != want[i] {
			t.Errorf("%s: script %d is %+v, want %+v", what, i, s, want[i])
		}
	}
}

// TestR_DEB_3980_WhichMembersAreScripts: the five names below the archive's root are scripts, however the entry spells them, the last of a
// name wins, and a name below a directory is none; an entry that is no regular file is named without text, and a package without a script
// has none, which is read. What is kept of a script's text is the leaf's (internal/formats/scripttext). Unit, milliseconds, bytes of data.
func TestR_DEB_3980_WhichMembersAreScripts(t *testing.T) {
	for _, c := range []struct {
		what string
		in   []tarEntry
		want []scripttext.Script
	}{
		{"no script", []tarEntry{{name: "./md5sums", data: "x"}, {name: "./triggers", data: "x"}, {name: "./templates", data: "x"}}, nil},
		{
			"no regular file",
			[]tarEntry{{name: "./postrm", typeflag: tar.TypeSymlink, link: "prerm"}, {name: "prerm", data: "x\n"}},
			[]scripttext.Script{{Name: "prerm", Kind: scripttext.Text, Size: 2, Lines: 1, Text: "x\n"}, {Name: "postrm", Kind: scripttext.NotFile}},
		},
		{
			"the last of a name",
			[]tarEntry{{name: "./postinst", data: "one\n"}, {name: "postinst", data: "two\n"}},
			[]scripttext.Script{{Name: "postinst", Kind: scripttext.Text, Size: 4, Lines: 1, Text: "two\n"}},
		},
		{"the name below the root", []tarEntry{{name: "/config", data: ""}, {name: "./x/postinst", data: "x"}}, []scripttext.Script{{Name: "config", Kind: scripttext.Text}}},
	} {
		got, err := contentsOf(t, scriptsDeb(t, ".gz", emptyData(t), c.in...), "a")
		if err != nil {
			t.Fatalf("%s: %v", c.what, err)
		}
		wantScripts(t, c.what, got, c.want...)
	}
}

// TestR_DEB_3980_NeitherArchiveDecidesForTheOther: a control archive past a bound, damaged or in a compression that is not read tells
// nothing of its scripts, never that there are none, and the data archive's facts stay; a refused data archive keeps the scripts. Unit,
// milliseconds, bytes of data under a lowered bound.
func TestR_DEB_3980_NeitherArchiveDecidesForTheOther(t *testing.T) {
	data := compress(t, ".gz", tarOf(t, tarEntry{name: "./usr/bin/a", data: "x"}))
	post := tarEntry{name: "./postinst", data: "#!/bin/sh\n"}
	c, err := contentsOf(t, scriptsDeb(t, ".gz", []byte("no archive"), post), "a")
	wantRefusal(t, err, ReasonInvalidArchive)
	wantScripts(t, "a refused data archive", c, scripttext.Script{Name: "postinst", Kind: scripttext.Text, Size: 10, Lines: 1, Text: "#!/bin/sh\n"})

	unread := func(what string, deb []byte) {
		t.Helper()
		c, err := contentsOf(t, deb, "a")
		if err != nil || c.ScriptsRead || c.Scripts != nil || c.FileCount != 1 {
			t.Errorf("%s: %+v, %v; want the file list and unread scripts", what, c, err)
		}
	}
	unread("a compression that is not read", scriptsDeb(t, ".bz2", data, post))
	unread("a damaged archive", arOf(arMember{"debian-binary", "2.0\n"}, arMember{"control.tar.gz", "no archive"}, arMember{"data.tar.gz", string(data)}))
	unread("no control archive", arOf(arMember{"debian-binary", "2.0\n"}, arMember{"data.tar.gz", string(data)}))
	lower(t, func() { bounds.control.Entries = 2 })
	unread("more entries than the walk reads", scriptsDeb(t, ".gz", data, post, tarEntry{name: "./md5sums"}))
}
