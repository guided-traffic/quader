package rpmfile

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// scriptLines are the scripts a package has, each as "name|interpreter|kind|text", and whether they are known.
func scriptLines(t *testing.T, file []byte) (lines []string, read bool) {
	t.Helper()
	p, err := Read(t.Context(), bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range p.Scripts {
		lines = append(lines, strings.Join([]string{s.Name, s.Interpreter, s.Kind, s.Text}, "|"))
	}
	return lines, p.ScriptsRead
}

func sh(names ...string) (out []rpmtest.Scriptlet) {
	for _, n := range names {
		out = append(out, rpmtest.Scriptlet{Name: n, Program: []string{"/bin/sh"}, Body: "echo " + n + "\n"})
	}
	return out
}

// TestR_RPM_8530_TheScriptsOfAPackage: every scriptlet, trigger and file trigger of a header is named as its spec file names it, a trigger
// with the packages and versions or the folders it watches, in one order, with its interpreter and its text; a program without a text is
// one; a package without any has none; and a header marked as a source package is read like any other. Unit, milliseconds, packages of a
// kilobyte built in memory.
func TestR_RPM_8530_TheScriptsOfAPackage(t *testing.T) {
	all := rpmtest.Spec{
		Scriptlets: append(sh("%verifyscript", "%postuntrans", "%postun", "%preun", "%preuntrans", "%posttrans", "%pre", "%pretrans"),
			rpmtest.Scriptlet{Name: "%post", Program: []string{"/usr/bin/python3", "-I"}, Body: "print()\n"}),
		Triggers: []rpmtest.Trigger{
			{Name: "%triggerpostun", Program: "/bin/sh", Body: "a\n", Watches: []rpmtest.Dependency{{Name: "bash", Flags: SenseLess, Version: "5.2"}}},
			{Name: "%triggerin", Program: "/bin/sh", Body: "b\n", Watches: []rpmtest.Dependency{{Name: "glibc"}, {Name: "zlib", Flags: SenseGreater | SenseEqual, Version: "1:1.3-1"}}},
			{Name: "%triggerprein", Program: "/bin/sh", Body: "c\n", Watches: []rpmtest.Dependency{{Name: "glibc"}}},
			{Name: "%triggerun", Program: "/bin/sh", Body: "d\n", Watches: []rpmtest.Dependency{{Name: "glibc"}}},
			{Name: "%transfiletriggerin", Program: "/bin/sh", Body: "e\n", Watches: []rpmtest.Dependency{{Name: "/usr/lib"}, {Name: "/lib"}}},
			{Name: "%filetriggerun", Program: "<lua>", Body: "f\n", Watches: []rpmtest.Dependency{{Name: "/usr/share/icons"}}},
		},
	}
	source := all
	source.Source = true
	every := []string{
		"%pretrans|/bin/sh|text|echo %pretrans\n",
		"%pre|/bin/sh|text|echo %pre\n",
		"%post|/usr/bin/python3 -I|text|print()\n",
		"%posttrans|/bin/sh|text|echo %posttrans\n",
		"%preuntrans|/bin/sh|text|echo %preuntrans\n",
		"%preun|/bin/sh|text|echo %preun\n",
		"%postun|/bin/sh|text|echo %postun\n",
		"%postuntrans|/bin/sh|text|echo %postuntrans\n",
		"%verifyscript|/bin/sh|text|echo %verifyscript\n",
		"%triggerprein -- glibc|/bin/sh|text|c\n",
		"%triggerin -- glibc, zlib >= 1:1.3-1|/bin/sh|text|b\n",
		"%triggerun -- glibc|/bin/sh|text|d\n",
		"%triggerpostun -- bash < 5.2|/bin/sh|text|a\n",
		"%filetriggerun -- /usr/share/icons|<lua>|text|f\n",
		"%transfiletriggerin -- /usr/lib, /lib|/bin/sh|text|e\n",
	}
	for _, c := range []struct {
		what string
		spec rpmtest.Spec
		want []string
	}{
		{"every kind", all, every},
		{"a program alone", rpmtest.Spec{Scriptlets: []rpmtest.Scriptlet{{Name: "%post", Program: []string{"/sbin/ldconfig"}}}}, []string{"%post|/sbin/ldconfig|text|"}},
		{"a text alone", rpmtest.Spec{Scriptlets: []rpmtest.Scriptlet{{Name: "%post", Body: "x\n"}}}, []string{"%post||text|x\n"}},
		{"none", rpmtest.Spec{}, nil},
		{"a source package", rpmtest.Spec{Source: true}, nil},
		{"a source package that holds scripts", source, every},
	} {
		if got, read := scriptLines(t, rpmtest.Build(c.spec)); !read || !slices.Equal(got, c.want) {
			t.Errorf("%s: read %t\n%s\nwant\n%s", c.what, read, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}

	names := make([]string, 0, 15)
	for _, line := range func() []string { l, _ := scriptLines(t, rpmtest.Build(all)); return l }() {
		name, _, _ := strings.Cut(line, "|")
		names = append(names, name)
	}
	if got := scripttext.Names(ScriptOrder(), names); !slices.Equal(got, names) {
		t.Errorf("the order of a version's names is not that of the reader:\n%q\nwant\n%q", got, names)
	}
}

// TestR_RPM_8530_AScriptRpmChangesBeforeItRunsSaysSo: a script whose flags ask rpm to expand macros in it or to format it with the package's
// fields is rewritten, whichever kind of script it is; another flag, a script without one and a script the list of a trigger's flags does
// not reach are not, and flags of another type than rpm's leave the scripts unread. Unit, milliseconds, packages of a kilobyte built in
// memory.
func TestR_RPM_8530_AScriptRpmChangesBeforeItRunsSaysSo(t *testing.T) {
	const expand, format, critical = 1, 2, 4
	watches := []rpmtest.Dependency{{Name: "bash"}}
	every := rpmtest.Spec{Scriptlets: sh("%pretrans", "%pre", "%post", "%posttrans", "%preuntrans", "%preun", "%postun", "%postuntrans", "%verifyscript")}
	for i := range every.Scriptlets {
		every.Scriptlets[i].Flags = expand
	}
	for _, c := range []struct {
		what string
		spec rpmtest.Spec
		want []string
	}{
		{"every scriptlet", every, []string{"%pretrans", "%pre", "%post", "%posttrans", "%preuntrans", "%preun", "%postun", "%postuntrans", "%verifyscript"}},
		{"one scriptlet and the second of two triggers", rpmtest.Spec{
			Scriptlets: append(sh("%pre"), rpmtest.Scriptlet{Name: "%post", Body: "x\n", Flags: format}),
			Triggers: []rpmtest.Trigger{
				{Name: "%triggerin", Body: "a\n", Watches: watches}, {Name: "%triggerun", Body: "b\n", Watches: watches, Flags: expand | critical},
			},
		}, []string{"%post", "%triggerun -- bash"}},
		{"the triggers for files", rpmtest.Spec{Triggers: []rpmtest.Trigger{
			{Name: "%filetriggerin", Body: "a\n", Watches: watches, Flags: format},
			{Name: "%filetriggerun", Body: "b\n", Watches: watches},
			{Name: "%transfiletriggerin", Body: "c\n", Watches: watches},
			{Name: "%transfiletriggerun", Body: "d\n", Watches: watches, Flags: expand},
		}}, []string{"%filetriggerin -- bash", "%transfiletriggerun -- bash"}},
		{"another flag", rpmtest.Spec{Scriptlets: []rpmtest.Scriptlet{{Name: "%post", Body: "x\n", Flags: critical}}}, nil},
	} {
		if got, read := rewritten(t, rpmtest.Build(c.spec)); !read || !slices.Equal(got, c.want) {
			t.Errorf("%s: rewritten are %q, read %t; want %q", c.what, got, read, c.want)
		}
	}
	two := []rpmtest.Entry{
		rpmtest.Strings(1065, "a", "b"), rpmtest.Strings(1066, "x", "y"), rpmtest.Int32(1068, 1<<16, 1<<16), rpmtest.Int32(1069, 0, 1),
	}
	for _, c := range []struct {
		what  string
		flags rpmtest.Entry
		want  []string
		read  bool
	}{
		{"flags for the first of two triggers alone", rpmtest.Int32(5027, expand), []string{"%triggerin -- x"}, true},
		{"flags of another type", rpmtest.Strings(5027, "1", "1"), nil, false},
	} {
		hdr := rpmtest.Header(63, append([]rpmtest.Entry{
			rpmtest.String(1000, "x"), rpmtest.String(1001, "1"), rpmtest.String(1002, "1"), rpmtest.String(1022, "noarch"), rpmtest.String(1044, "x.src.rpm"),
			c.flags,
		}, two...))
		if got, read := rewritten(t, rpmtest.FileOf(rpmtest.Lead("x", false), rpmtest.Signature(hdr, nil), hdr, nil)); read != c.read || !slices.Equal(got, c.want) {
			t.Errorf("%s: rewritten are %q, read %t; want %q, %t", c.what, got, read, c.want, c.read)
		}
	}
}

// rewritten are the names of a package's scripts that rpm changes before it runs them, and whether its scripts are known.
func rewritten(t *testing.T, file []byte) (names []string, read bool) {
	t.Helper()
	p, err := Read(t.Context(), bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range p.Scripts {
		if s.Rewritten {
			names = append(names, s.Name)
		}
	}
	return names, p.ScriptsRead
}

// TestR_RPM_8530_TheScriptsOfAPackageRpmbuildMade: the package of the image fixture has the two scriptlets its spec file writes, and the
// source package of the same build holds none. Unit, milliseconds, packages of 9 KiB.
func TestR_RPM_8530_TheScriptsOfAPackageRpmbuildMade(t *testing.T) {
	for name, want := range map[string][]string{
		"quader-hello-1.0-1.noarch.rpm": {"%pre|/bin/sh|text|getent passwd quader >/dev/null || useradd -r quader || :", "%post|/bin/sh|text|true"},
		"quader-hello-1.0-1.src.rpm":    nil,
	} {
		file, err := os.ReadFile("../testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if got, read := scriptLines(t, file); !read || !slices.Equal(got, want) {
			t.Errorf("the scripts of %s are %q, read %t; want %q", name, got, read, want)
		}
	}
}

// TestR_RPM_8530_ScriptsThatDoNotFitTogether: a header whose lists of triggers do not fit together, with a script of another type than
// rpm's, with more scripts than are kept or with longer texts than are kept leaves the scripts unread, and the package is read as before.
// The texts are summed as they are kept: a line that is not UTF-8 is longer then. Unit, milliseconds, half a megabyte at the bound of the
// texts.
func TestR_RPM_8530_ScriptsThatDoNotFitTogether(t *testing.T) {
	const in = 1 << 16
	trigger := func(change func(e map[string]rpmtest.Entry)) []rpmtest.Entry {
		e := map[string]rpmtest.Entry{
			"bodies": rpmtest.Strings(1065, "a", "b"), "names": rpmtest.Strings(1066, "x", "y"), "versions": rpmtest.Strings(1067, "", ""),
			"flags": rpmtest.Int32(1068, in, in), "index": rpmtest.Int32(1069, 0, 1), "programs": rpmtest.Strings(1092, "/bin/sh", "/bin/sh"),
		}
		change(e)
		var out []rpmtest.Entry
		for _, x := range e {
			if x.Tag != 0 {
				out = append(out, x)
			}
		}
		return out
	}
	set := func(name string, x rpmtest.Entry) []rpmtest.Entry {
		return trigger(func(e map[string]rpmtest.Entry) { e[name] = x })
	}
	many := make([]string, scripttext.MaxScripts+1)
	index, flags := make([]uint32, len(many)), make([]uint32, len(many))
	for i := range many {
		many[i], index[i], flags[i] = "x", uint32(i), in //nolint:gosec // G115: a small count
	}
	long := strings.Repeat("a", MaxStringBytes)
	texts := []rpmtest.Entry{rpmtest.String(1023, long), rpmtest.String(1024, "a")}
	for _, tag := range []uint32{1025, 1026, 1079, 1151, 1152, 5103, 5104} {
		texts = append(texts, rpmtest.String(tag, long))
	}
	latin := strings.Repeat("\xe9", MaxStringBytes)
	fileTrigger := func(moment uint32) []rpmtest.Entry {
		return []rpmtest.Entry{rpmtest.Strings(5066, "a"), rpmtest.Strings(5069, "/x"), rpmtest.Int32(5070, 0), rpmtest.Int32(5072, moment)}
	}
	for what, c := range map[string]struct {
		entries []rpmtest.Entry
		read    bool
	}{
		"lists that fit":                          {trigger(func(map[string]rpmtest.Entry) {}), true},
		"no versions":                             {set("versions", rpmtest.Entry{}), true},
		"no programs":                             {set("programs", rpmtest.Entry{}), true},
		"no texts":                                {set("bodies", rpmtest.Entry{}), false},
		"nothing watched":                         {set("names", rpmtest.Entry{}), false},
		"fewer programs":                          {set("programs", rpmtest.Strings(1092, "/bin/sh")), false},
		"fewer versions":                          {set("versions", rpmtest.Strings(1067, "")), false},
		"fewer flags":                             {set("flags", rpmtest.Int32(1068, in)), false},
		"fewer indexes":                           {set("index", rpmtest.Int32(1069, 0)), false},
		"an index of no script":                   {set("index", rpmtest.Int32(1069, 0, 2)), false},
		"a script nothing names":                  {set("index", rpmtest.Int32(1069, 0, 0)), false},
		"a trigger without its moment":            {set("flags", rpmtest.Int32(1068, in, 0)), false},
		"an entry of two moments":                 {set("flags", rpmtest.Int32(1068, in, in|in<<1)), false},
		"a trigger before installation":           {set("flags", rpmtest.Int32(1068, in, 1<<25)), true},
		"a file trigger":                          {fileTrigger(in), true},
		"a file trigger with a moment it has not": {fileTrigger(1 << 25), false},
		"a script of two moments": {trigger(func(e map[string]rpmtest.Entry) {
			e["index"], e["flags"] = rpmtest.Int32(1069, 0, 0), rpmtest.Int32(1068, in, in<<1)
			e["bodies"], e["programs"] = rpmtest.Strings(1065, "a"), rpmtest.Entry{}
		}), false},
		"a text of another type":        {[]rpmtest.Entry{rpmtest.Bin(1024, []byte("x"))}, false},
		"a program of another type":     {[]rpmtest.Entry{rpmtest.Int32(1086, 1)}, false},
		"texts of another type":         {set("bodies", rpmtest.Bin(1065, []byte("x"))), false},
		"more scripts than are kept":    {[]rpmtest.Entry{rpmtest.Strings(1065, many...), rpmtest.Strings(1066, many...), rpmtest.Int32(1068, flags...), rpmtest.Int32(1069, index...)}, false},
		"texts at the bound of them":    {append(slices.Delete(slices.Clone(texts), 1, 2), rpmtest.Int32(1006, 1)), true},
		"longer texts than are kept":    {texts, false},
		"texts longer as they are kept": {[]rpmtest.Entry{rpmtest.String(1023, latin), rpmtest.String(1024, latin), rpmtest.String(1025, latin), rpmtest.String(1026, latin), rpmtest.String(1079, latin)}, false},
		"such texts under the bound":    {[]rpmtest.Entry{rpmtest.String(1023, latin), rpmtest.String(1024, latin), rpmtest.String(1025, latin)}, true},
		"an interpreter over its bound": {[]rpmtest.Entry{rpmtest.Strings(1086, make([]string, scripttext.MaxInterpreter+1)...)}, false},
	} {
		hdr := rpmtest.Header(63, append([]rpmtest.Entry{
			rpmtest.String(1000, "x"), rpmtest.String(1001, "1"), rpmtest.String(1002, "1"), rpmtest.String(1022, "noarch"), rpmtest.String(1044, "x.src.rpm"),
		}, c.entries...))
		got, read := scriptLines(t, rpmtest.FileOf(rpmtest.Lead("x", false), rpmtest.Signature(hdr, nil), hdr, nil))
		if read != c.read || (len(got) > 0) != c.read {
			t.Errorf("%s: %d scripts, read %t, want %t", what, len(got), read, c.read)
		}
	}
}

// TestR_RPM_8530_AScriptOfAnyLengthIsNamed: the length of a script refuses no package. One above the bound of a string of the header is
// kept as text, one above the bound of a kept text is named with its size, and the package's other scripts are kept; the same for the
// text of a trigger. Unit, milliseconds, at most 400 KiB, since the size is what is tested.
func TestR_RPM_8530_AScriptOfAnyLengthIsNamed(t *testing.T) {
	script := func(n int) string { return strings.Repeat("a", n) }
	for _, c := range []struct {
		size int
		kind string
	}{{MaxStringBytes + 1, scripttext.Text}, {scripttext.Max, scripttext.Text}, {scripttext.Max + 1, scripttext.TooLarge}} {
		spec := rpmtest.Spec{
			Scriptlets: append(sh("%pre"), rpmtest.Scriptlet{Name: "%post", Program: []string{"/bin/sh"}, Body: script(c.size)}),
			Triggers: []rpmtest.Trigger{
				{Name: "%triggerin", Program: "/bin/sh", Body: "b\n", Watches: []rpmtest.Dependency{{Name: "bash"}}},
				{Name: "%triggerun", Program: "/bin/sh", Body: script(c.size), Watches: []rpmtest.Dependency{{Name: "bash"}}},
			},
		}
		p, err := Read(t.Context(), bytes.NewReader(rpmtest.Build(spec)))
		if err != nil || !p.ScriptsRead || len(p.Scripts) != 4 {
			t.Errorf("scripts of %d bytes: %v", c.size, err)
			continue
		}
		for i, s := range p.Scripts {
			if i%2 == 0 {
				if s.Kind != scripttext.Text || s.Text == "" {
					t.Errorf("beside a script of %d bytes: %s is %s", c.size, s.Name, s.Kind)
				}
				continue
			}
			if s.Kind != c.kind || s.Size != int64(c.size) || (len(s.Text) == c.size) != (c.kind == scripttext.Text) {
				t.Errorf("%s of %d bytes is %s of %d with %d bytes of text; want %s", s.Name, c.size, s.Kind, s.Size, len(s.Text), c.kind)
			}
		}
	}
}

// TestR_RPM_8530_ALongScriptIsNotCopied: the reader of the scripts allocates nothing of a text it does not keep. Unit, milliseconds, a
// header of 1 MiB. What is bounded is the allocations of the scripts' step alone, thousands of times below the text.
func TestR_RPM_8530_ALongScriptIsNotCopied(t *testing.T) {
	const size = 1 << 20
	hdr := rpmtest.Header(63, []rpmtest.Entry{rpmtest.String(1024, strings.Repeat("a", size)), rpmtest.String(1086, "/bin/sh")})
	h, _, err := readHeader(bytes.NewReader(hdr), "header", MaxHeaderBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	var p Package
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err = readScripts(&p, h, nil)
	runtime.ReadMemStats(&after)
	if err != nil || len(p.Scripts) != 1 || p.Scripts[0].Kind != scripttext.TooLarge || p.Scripts[0].Size != size {
		t.Fatalf("the script is %+v, %v", p.Scripts, err)
	}
	if n := after.TotalAlloc - before.TotalAlloc; n > size/4 {
		t.Errorf("a script of %d bytes that is not kept allocates %d bytes", size, n)
	}
}

// TestR_RPM_8530_ATriggersNameFitsTheFacility: a trigger that watches more than its name can say is cut where a reader sees it, never in a
// character, and its name without versions says the packages alone. Unit, microseconds.
func TestR_RPM_8530_ATriggersNameFitsTheFacility(t *testing.T) {
	var watches []rpmtest.Dependency
	for i := range 40 {
		watches = append(watches, rpmtest.Dependency{Name: fmt.Sprintf("/usr/lib/größe%d", i)})
	}
	for n := range 4 {
		watches[0].Name = "/" + strings.Repeat("x", n)
		p, err := Read(t.Context(), bytes.NewReader(rpmtest.Build(rpmtest.Spec{Triggers: []rpmtest.Trigger{{Name: "%transfiletriggerpostun", Program: "/bin/sh", Watches: watches}}})))
		if err != nil {
			t.Fatal(err)
		}
		if _, fits := scripttext.Kept(p.Scripts); !fits || len(p.Scripts) != 1 || !strings.HasSuffix(p.Scripts[0].Name, "…") || !utf8.ValidString(p.Scripts[0].Name) {
			t.Errorf("the trigger is %+v", p.Scripts)
		}
	}
	for in, want := range map[string]string{
		"%post":                              "%post",
		"%triggerin -- glibc < 2.3, bash":    "%triggerin -- glibc, bash",
		"%filetriggerin -- /opt/a b, /opt/c": "%filetriggerin -- /opt/a b, /opt/c",
	} {
		if got := WithoutVersions(in); got != want {
			t.Errorf("%q without versions is %q, want %q", in, got, want)
		}
	}
}
