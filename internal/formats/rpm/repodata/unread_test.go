package repodata_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
)

// smallLimits are bounds a test passes with a few kilobytes.
func smallLimits() repodata.Limits {
	lim := repodata.DefaultLimits()
	lim.TokenBytes, lim.StringBytes, lim.ElementBytes, lim.Depth = 1<<10, 64, 4<<10, 8
	return lim
}

// attributes are n attributes of different names, a0 and on.
func attributes(n int) (out string) {
	for i := range n {
		out += ` a` + strconv.Itoa(i) + `=""`
	}
	return out
}

// readLeaving reads a primary as an upstream's: the rows, the names of the packages read and what was left out.
func readLeaving(r io.Reader, lim repodata.Limits) (rows []repodata.PackageRow, names string, left repodata.Unread, err error) {
	_, err = repodata.ReadPrimary(r, lim, left.Add, func(p repodata.PackageRow) error {
		p.Raw = bytes.Clone(p.Raw)
		rows = append(rows, p)
		names += p.Name
		return nil
	})
	return rows, names, left, err
}

// TestR_RPM_016_APackageThatDoesNotReadCostsOnlyItself: of three packages the one that breaks a rule or a bound of one package is left out
// and counted with its fault, and the others are read as they are without it; a reader that leaves nothing out refuses the file for the
// same fault. A token past its bound ends the package wherever the bound falls: inside a character, a reference, before a comment's end.
// Unit, milliseconds, documents of up to 6 KB.
func TestR_RPM_016_APackageThatDoesNotReadCostsOnlyItself(t *testing.T) {
	good := pkg("b", "")
	with := func(old, new string) string { return strings.Replace(good, old, new, 1) }
	long, tags := strings.Repeat("x", 3<<10), `<url a = "1" b='"'/><url`+attributes(20)+"\n/>"
	for label, c := range map[string]struct{ bad, fault string }{
		"no name":                 {with("<name>b</name>", "<name></name>"), "without a valid name"},
		"no version":              {with(` ver="1"`, ""), "without a valid name, arch or version"},
		"a location outside":      {with("a/b.rpm", "../b.rpm"), "not a path inside the root"},
		"MD5":                     {with("sha256", "md5"), "not SHA-1 or SHA-2"},
		"a size that is none":     {with(`package="1"`, `package="x"`), "size is no number"},
		"its name twice":          {with("<arch>", "<name>c</name><arch>"), "names its name twice"},
		"another namespace's too": {with("<arch>", `<name xmlns="urn:x">c</name><arch>`), "names its name twice"},
		"a long value":            {with("<name>b", "<name>"+strings.Repeat("b", 65)), "a value is longer than 64 bytes"},
		"a long version":          {with(`ver="1"`, `ver="`+strings.Repeat("1", 257)+`"`), "longer than 256 bytes"},
		"a large package":         {pkg("b", strings.Repeat("<file>/x</file>", 400)), "an element is larger than 4096 bytes"},
		"a long text":             {pkg("b", "<description>"+long+"</description>"), "a token is larger than 1024 bytes"},
		"a long CDATA section":    {pkg("b", "<description><![CDATA[<a>]]"+long+"]]]></description>"), "a token is larger"},
		"a long comment":          {pkg("b", "<!-- "+long+"--><url/>"), "a token is larger"},
		"a long instruction":      {pkg("b", "<?a "+long+"?><url/>"), "a token is larger"},
		"a long value of a tag":   {pkg("b", `<url a="1" b='`+long+`>"' c="`+long+`" d="2"/>`), "a token is larger"},
		"a long start":            {with(`<package type="rpm"`, `<package type="rpm" a="`+long+`"`), "a token is larger"},
		"an attribute twice":      {pkg("b", `<url a="1" a="2"/>`), "not well-formed"},
		"one twice of many":       {pkg("b", "<url"+attributes(20)+` a7=""/>`), "not well-formed"},
		"no space between them":   {pkg("b", `<url a="1"b="2"/>`), "not well-formed"},
		"a second declaration":    {pkg("b", `<?xml version="1.0"?>`), "not well-formed"},
		"rpm for another":         {pkg("b", `<format xmlns:rpm="urn:x"/>`), `declares the prefix "rpm" for another namespace`},
	} {
		doc := primaryOf(pkg("a", ""), c.bad, pkg("c", tags))
		rows, names, left, err := readLeaving(strings.NewReader(doc), smallLimits())
		if err != nil || names != "ac" || left.Count != 1 || !strings.Contains(left.First.Error(), c.fault) {
			t.Errorf("%s: read %q, left out %+v, %v; want a and c, and one for %q", label, names, left, err, c.fault)
			continue
		}
		if raw := string(rows[1].Raw); raw != pkg("c", tags) {
			t.Errorf("%s: the package after it reads as\n%s", label, raw)
		}
		if _, err := readRows(t, strings.NewReader(doc), smallLimits()); !errors.Is(err, repodata.ErrInvalid) || !strings.Contains(err.Error(), c.fault) {
			t.Errorf("%s, where nothing is left out: %v; want %q", label, err, c.fault)
		}
	}
	for _, unit := range []string{"é", "€", "😀", "&amp;", "&#x10FFFF;", "- ", "]"} {
		for pad := range len(unit) + 1 {
			text := strings.Repeat(" ", pad) + strings.Repeat(unit, 3<<10/len(unit))
			for _, extra := range []string{"<url>" + text + "</url>", `<url a="` + text + `"/>`, "<!--" + text + "-->", "<![CDATA[" + text + "]]>", "<?a " + text + "?>"} {
				if _, names, left, err := readLeaving(strings.NewReader(primaryOf(pkg("a", ""), pkg("b", extra), pkg("c", ""))), smallLimits()); err != nil || names != "ac" || left.Count != 1 {
					t.Errorf("%.12s… of %q after %d: read %q, left out %+v, %v", extra, unit, pad, names, left, err)
				}
			}
		}
	}
}

// TestR_RPM_018_APackageLeftOutKeepsItsName: a package left out is kept by every name it says for itself, before its fault or after it, as
// far as each is a whole name of a package; one that says none is counted alone. Unit, microseconds, documents of up to 7 KB.
func TestR_RPM_018_APackageLeftOutKeepsItsName(t *testing.T) {
	entry := func(body string) string {
		return `<package type="rpm">` + body + `</package>`
	}
	long := strings.Repeat("x", 3<<10)
	for label, c := range map[string]struct {
		bad  string
		want []string
	}{
		"a fault after the name":           {entry(`<name>b</name><size package="x"/>`), []string{"b"}},
		"a fault before the name":          {entry(`<size package="x"/><name>b</name>`), []string{"b"}},
		"a cut text before the name":       {entry("<description>" + long + "</description><name>b</name>"), []string{"b"}},
		"a cut comment inside the name":    {entry("<name>b<!--" + long + "-->c</name>"), []string{"bc"}},
		"a start tag of the name too long": {entry(`<name a="` + long + `">b</name>`), []string{"b"}},
		"a large package before the name":  {entry(strings.Repeat("<file>/x</file>", 400) + "<name>b</name>"), []string{"b"}},
		"two names":                        {entry("<name>b</name><name>d</name>"), []string{"b", "d"}},
		"a name of another namespace":      {entry(`<name xmlns="urn:x">b</name>`), []string{"b"}},
		"white space around the name":      {entry("<name>\n b </name>"), []string{"b"}},
		"no name":                          {entry(`<size package="x"/>`), nil},
		"no name of a package":             {entry("<name>../b</name>"), nil},
		"a name past the bound of a value": {entry("<name>" + strings.Repeat("b", 65) + "</name>"), nil},
		"a name cut":                       {entry("<name>" + long + "</name>"), nil},
		"a name deeper in the package":     {entry(`<format><name>b</name></format>`), nil},
	} {
		_, names, left, err := readLeaving(strings.NewReader(primaryOf(pkg("a", ""), c.bad, pkg("c", ""))), smallLimits())
		if err != nil || names != "ac" || left.Count != 1 || !slices.Equal(left.Names(), c.want) {
			t.Errorf("%s: read %q, %d left out, named %q, %v; want a and c, and one named %q", label, names, left.Count, left.Names(), err, c.want)
		}
	}
}

// TestR_RPM_018_TheNamesLeftOutAreKeptOnceAndBounded: a list keeps each name of a package left out once and at most MaxLeftOutNames of them,
// counts every package and says whether there are more names than it keeps. Unit, under a millisecond, no document.
func TestR_RPM_018_TheNamesLeftOutAreKeptOnceAndBounded(t *testing.T) {
	var u repodata.Unread
	for i := range repodata.MaxLeftOutNames + 5 {
		name := fmt.Sprintf("p%d", i)
		u.Add([]string{name}, errors.New(name))
		u.Add([]string{name}, errors.New("again"))
		if want := i >= repodata.MaxLeftOutNames; u.More() != want {
			t.Fatalf("after %d names and one that is no package's: more is %v, want %v", i+1, u.More(), want)
		}
		u.Add([]string{"not a name"}, errors.New("no name of a package"))
	}
	u.Add(nil, errors.New("without a name"))
	names := u.Names()
	if len(names) != repodata.MaxLeftOutNames || names[0] != "p0" || names[len(names)-1] != fmt.Sprintf("p%d", repodata.MaxLeftOutNames-1) {
		t.Errorf("%d names kept, from %q to %q; want the first %d, each once", len(names), names[0], names[len(names)-1], repodata.MaxLeftOutNames)
	}
	if want := 3*(repodata.MaxLeftOutNames+5) + 1; u.Count != want || u.First.Error() != "p0" {
		t.Errorf("%d counted, the first for %v; want %d, the first for p0", u.Count, u.First, want)
	}
}

// TestR_RPM_016_WhatIsNoPackagesFaultRefusesThePrimary: a bound of the whole file, an address of another server, a document whose packages
// cannot be told apart and one of which none reads refuse the file, though a package that does not read would be left out; a spent bound is
// no fault of the packages after it. Unit, microseconds, documents of up to 6 KB.
func TestR_RPM_016_WhatIsNoPackagesFaultRefusesThePrimary(t *testing.T) {
	bad := strings.Replace(pkg("b", ""), "a/b.rpm", "../b.rpm", 1)
	long := strings.Repeat("x", 3<<10)
	for label, c := range map[string]struct {
		doc  string
		lim  func(*repodata.Limits)
		want string
	}{
		"the sum of the rows":    {doc: primaryOf(pkg("a", ""), bad, pkg("c", "")), lim: func(l *repodata.Limits) { l.KeptBytes = 400 }, want: "hold more than 400 bytes"},
		"the number of elements": {doc: primaryOf(bad, bad, pkg("c", "")), lim: func(l *repodata.Limits) { l.Elements = 2 }, want: "more than 2 elements"},
		"a base":                 {doc: primaryOf(pkg("a", ""), strings.Replace(bad, "<location ", `<location xml:base="`+elsewhere+`" `, 1)), want: "names \"" + elsewhere},
		"an address":             {doc: primaryOf(pkg("a", ""), strings.Replace(bad, "../", elsewhere, 1)), want: "names \"" + elsewhere},
		"not well-formed":        {doc: primaryOf(pkg("a", ""), pkg("b", "<url>")), want: "not well-formed"},
		"nested too deep":        {doc: primaryOf(pkg("a", ""), pkg("b", strings.Repeat("<f>", 9)+strings.Repeat("</f>", 9))), want: "nest deeper"},
		"the end in a long text": {doc: primaryOf(pkg("a", ""), "<package type=\"rpm\"><url>"+long)[:3<<10], want: "not well-formed"},
		"names without an end":   {doc: primaryOf(pkg("a", ""), pkg("b", "<"+long+"/>")), want: "a token is larger"},
		"a text of the root":     {doc: primaryOf(pkg("a", ""), long, pkg("c", "")), want: "a token is larger"},
		"rpm for another":        {doc: strings.Replace(primaryOf(pkg("a", "")), repodata.NSRPM, "urn:x", 1), want: `declares the prefix "rpm" for "urn:x"`},
		"none that reads":        {doc: primaryOf(bad, bad), want: "none of its 2 entries reads; the first: the location"},
	} {
		lim := smallLimits()
		if c.lim != nil {
			c.lim(&lim)
		}
		if _, names, _, err := readLeaving(strings.NewReader(c.doc), lim); !errors.Is(err, repodata.ErrInvalid) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: read %q, %v; want a refusal for %q", label, names, err, c.want)
		}
	}
	if _, names, left, err := readLeaving(strings.NewReader(primaryOf()), smallLimits()); err != nil || names != "" || left.Count != 0 {
		t.Errorf("a list of no package: %q, %+v, %v", names, left, err)
	}
}

// TestR_RPM_016_ANamespaceIsKnownByItsNameNotItsPrefix: a primary of other prefixes gives the rows, and byte for byte the elements, of the
// same primary under those of createrepo_c, so that a merged file may copy them; a part of a namespace the list does not know is left out
// of the element, and what the root alone declares for others changes nothing. An element that passes a bound under its new names is left
// out. Unit, microseconds, createrepo_c's primary of 4 KB and documents of a few hundred bytes.
func TestR_RPM_016_ANamespaceIsKnownByItsNameNotItsPrefix(t *testing.T) {
	const entry = "<format>\n <rpm:license>MIT &amp; <!-- <r:x> --><![CDATA[<r:y>]]></rpm:license>\n <rpm:requires><rpm:entry  name='a>b' pre=\"1\"/></rpm:requires>\n</format>"
	plain := primaryOf(pkg("a", entry), pkg("b", ""))
	r := strings.NewReplacer("<rpm:", "<r:", "</rpm:", "</r:", "xmlns:rpm=", "xmlns:r=")
	common := func(doc string) string {
		for _, n := range []string{"metadata", "package", "name", "arch", "version", "checksum", "size", "location", "format"} {
			doc = strings.NewReplacer("<"+n+" ", "<c:"+n+" ", "<"+n+">", "<c:"+n+">", "</"+n+">", "</c:"+n+">").Replace(doc)
		}
		return strings.Replace(doc, "xmlns=", "xmlns:c=", 1)
	}
	golden := string(testdata(t, "createrepo", "primary.xml"))
	for label, c := range map[string]struct{ doc, want string }{
		"another prefix":                {r.Replace(plain), plain},
		"createrepo_c's under it":       {r.Replace(golden), golden},
		"a prefix for the list too":     {common(r.Replace(plain)), plain},
		"declared on the package":       {strings.NewReplacer(` xmlns:rpm="`+repodata.NSRPM+`"`, "", `<package `, `<package xmlns:rpm="`+repodata.NSRPM+`" `).Replace(plain), plain},
		"declared where it is used":     {strings.NewReplacer("<rpm:license>", `<license xmlns="`+repodata.NSRPM+`">`, "</rpm:license>", "</license>").Replace(plain), plain},
		"another vendor's parts":        {strings.NewReplacer(` xmlns:rpm=`, ` xmlns:v="urn:v" xmlns:rpm=`, "<format>", `<v:rating by="x">5<v:a/><name>z</name></v:rating><format v:b="1">`).Replace(plain), plain},
		"declared by the root alone":    {strings.Replace(plain, ` xmlns:rpm=`, ` xmlns:xsi="urn:xsi" xsi:schemaLocation="a b" xmlns:rpm=`, 1), plain},
		"a prefix without a meaning":    {strings.NewReplacer("<format>", `<format><q:a><name/><d xmlns:q="urn:q"/></q:a >`).Replace(plain), plain},
		"such a prefix of an attribute": {strings.Replace(plain, "<format>", `<format q:b="1">`, 1), plain},
		"rpm not declared":              {strings.Replace(common(plain), ` xmlns:rpm="`+repodata.NSRPM+`"`, "", 1), plain},
	} {
		got, _, left, err := readLeaving(strings.NewReader(c.doc), repodata.DefaultLimits())
		want, werr := readRows(t, strings.NewReader(c.want), repodata.DefaultLimits())
		if err := errors.Join(err, werr); err != nil || left.Count != 0 || len(got) != len(want) {
			t.Errorf("%s: %d of %d packages, left out %+v, %v", label, len(got), len(want), left, err)
			continue
		}
		for i := range got {
			if string(got[i].Raw) != string(want[i].Raw) || got[i].LocationSpan != want[i].LocationSpan || got[i].Location != want[i].Location {
				t.Errorf("%s: package %d reads\n%s\nwant\n%s", label, i, got[i].Raw, want[i].Raw)
			}
		}
	}

	twice := strings.Replace(pkg("b", `<format r:a="1" s:a="2"/>`), "<package ", `<package xmlns:s="`+repodata.NSRPM+`" `, 1)
	tag := pkg("b", `<r:a r:b="" `+strings.Repeat("c", 1005)+`=""/>`)
	many := pkg("b", strings.Repeat("<r:a/>", 550))
	for label, bad := range map[string]string{
		"an attribute twice": twice, "an attribute twice, once of a prefix without a meaning": pkg("b", `<format r:a="1" rpm:a="2"/>`),
		"a long tag": tag, "a large package": many,
	} {
		if _, names, left, err := readLeaving(strings.NewReader(r.Replace(primaryOf(pkg("a", ""), bad, pkg("c", "")))), smallLimits()); err != nil || names != "ac" || left.Count != 1 {
			t.Errorf("%s under the new names: read %q, left out %+v, %v", label, names, left, err)
		}
	}
}

// TestR_RPM_019_AnEntryOfTheOtherListsThatDoesNotReadIsNamed: filelists and other hand on their readable entries under the prefixes of a
// merged file and tell the pkgid of one they leave out, none where it names none. Unit, microseconds, documents of up to 6 KB.
func TestR_RPM_019_AnEntryOfTheOtherListsThatDoesNotReadIsNamed(t *testing.T) {
	id := func(c string) string { return strings.Repeat(c, 64) }
	for k, ns := range map[repodata.Kind][2]string{repodata.Filelists: {"filelists", repodata.NSFilelists}, repodata.Other: {"otherdata", repodata.NSOther}} {
		doc := `<l:` + ns[0] + ` xmlns:l="` + ns[1] + `" xmlns:rpm="` + repodata.NSRPM + `">` +
			`<l:package pkgid="` + id("A") + `"><l:file type="dir">/a</l:file></l:package>` +
			`<l:package pkgid="` + id("b") + `">` + strings.Repeat("<l:file>/b</l:file>", 300) + `</l:package>` +
			`<l:package pkgid="../x"/>` +
			`<l:package pkgid="` + id("d") + `"/></l:` + ns[0] + `>`
		var read, left []string
		n, err := repodata.ReadPackageIDs(strings.NewReader(doc), k, smallLimits(),
			func(id string, why error) { left = append(left, id+": "+why.Error()) },
			func(id string, raw []byte) error { read = append(read, id+string(raw)); return nil })
		if want := []string{id("a") + `<package pkgid="` + id("A") + `"><file type="dir">/a</file></package>`, id("d") + `<package pkgid="` + id("d") + `"/>`}; err != nil ||
			n != 2 || !slices.Equal(read, want) {
			t.Errorf("%s: %d, %q, %v; want %q", k.Type(), n, read, err, want)
		}
		if len(left) != 2 || !strings.HasPrefix(left[0], id("b")+": ") || !strings.HasPrefix(left[1], ": ") {
			t.Errorf("%s: left out %q", k.Type(), left)
		}
	}
}

// TestR_RPM_020_AnAdvisoryOrAGroupThatDoesNotReadCostsOnlyItself: of an updateinfo and a comps of other declarations the readable elements
// are merged, and an element past a bound is left out. Unit, microseconds, documents of 3 KB.
func TestR_RPM_020_AnAdvisoryOrAGroupThatDoesNotReadCostsOnlyItself(t *testing.T) {
	long := strings.Repeat("x", 3<<10)
	for _, c := range []struct {
		root, el string
		merge    func([]repodata.Document, repodata.Limits, func(error)) ([]byte, error)
	}{{"updates", "update", repodata.MergeUpdateinfo}, {"comps", "group", repodata.MergeComps}} {
		el := func(id, rest string) string { return "<" + c.el + "><id>" + id + "</id>" + rest + "</" + c.el + ">" }
		doc := "<" + c.root + ` xmlns:v="urn:v">` + el("a", "<v:x/>") + el("b", "<description>"+long+"</description>") + el(strings.Repeat("c", 65), "") + el("d", "") + "</" + c.root + ">"
		var left repodata.Unread
		out, err := c.merge(readers(doc), smallLimits(), func(why error) { left.Add(nil, why) })
		if want := "<" + c.root + ">\n" + el("a", "") + "\n" + el("d", "") + "\n</" + c.root + ">\n"; err != nil || !strings.HasSuffix(string(out), want) || left.Count != 2 {
			t.Errorf("%s: %q, left out %+v, %v; want the end %q", c.root, out, left, err, want)
		}
	}
}
