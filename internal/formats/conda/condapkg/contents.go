package condapkg

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/conda/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// maxRecordDepth is how deep a local repository's record is nested at most (R-CONDA-005, Q-CONDA-109740): what a shard is read with, less
// the two levels of the shard above its records. run_exports.json is a member of the record, so it has one level less.
var maxRecordDepth = untrusted.DefaultLimits().JSONDepth - 2

// CheckStored holds a record in the form Stored to what a local repository lists: its depth, that it reads, and what its members hold
// (CheckContents). An upload and a copy into a local repository are held to it, a remote's fill is not: a remote lists its upstream's own
// record, whatever the file holds.
func CheckStored(data []byte) error {
	if err := untrusted.CheckJSON(data, untrusted.Limits{JSONDepth: maxRecordDepth}); untrusted.IsTooLarge(err) {
		return invalid("its record, info/index.json with info/run_exports.json as a member, is nested deeper than %d levels",
			maxRecordDepth) // no record within MaxRecordBytes holds more values than the bound
	}
	r, err := ParseRecord(data)
	if err != nil {
		return err
	}
	return r.Index.CheckContents()
}

// CheckContents holds depends, constrains, extra_depends, purls and noarch, whose kinds ParseIndex checked, to what they may hold
// (R-CONDA-005, Q-CONDA-60790). An entry is refused only when every reading of it fails; a form Quader does not read whole passes (H-4955).
func (ix Index) CheckContents() error {
	const spec = "match spec"
	if err := checkEntries("depends", spec, ix.Depends, specFault); err != nil {
		return err
	}
	if err := checkEntries("constrains", spec, ix.Constrains, specFault); err != nil {
		return err
	}
	var extras map[string][]string
	if err := ix.texts("extra_depends", &extras); err != nil {
		return err
	}
	for _, extra := range slices.Sorted(maps.Keys(extras)) {
		if err := checkEntries("extra_depends ("+quote(extra)+")", spec, extras[extra], specFault); err != nil {
			return err
		}
	}
	var purls []string
	if err := ix.texts("purls", &purls); err != nil {
		return err
	}
	if err := checkEntries("purls", "package URL (pkg:<type>/<name>)", purls, purlFault); err != nil {
		return err
	}
	// Quader reads noarch without regard to letter case; a record holds it as written, and not every client reads that.
	var written string
	if json.Unmarshal(ix.Members["noarch"], &written) == nil && written != ix.Noarch {
		return invalid("the noarch of info/index.json is %s, not %q", quote(written), ix.Noarch)
	}
	return nil
}

// texts reads a member whose kind ParseIndex checked into to; one the file does not have leaves it empty.
func (ix Index) texts(member string, to any) error {
	raw, ok := ix.Members[member]
	if ok && json.Unmarshal(raw, to) != nil {
		return invalid("the %s of info/index.json does not read", member)
	}
	return nil
}

// checkEntries refuses the first of a member's entries that has a fault.
func checkEntries(member, what string, entries []string, fault func(string) string) error {
	for _, e := range entries {
		if f := fault(e); f != "" {
			return invalid("%s in %s of info/index.json is no %s: %s", quote(e), member, what, f)
		}
	}
	return nil
}

// specFault says why s is no match spec, "[<channel>::]<name> [<version> [<build>]]", or "" for one. It does not look at what stands in or
// after brackets, at a condition after ";" or a comment after "#", at a name or a build that is a pattern, nor at a version with a
// character of a form ParseSpec does not read (H-4150). The name is what stands before white space or an operator, as conda reads it, whatever
// its characters.
func specFault(s string) string {
	const noName = "it names no package"
	if i := strings.IndexAny(s, "[;#"); i >= 0 {
		if s[i] == '[' && !strings.Contains(s[i:], "]") {
			return "its bracket is not closed"
		}
		if i == 0 && s[i] == '[' {
			return "" // the brackets may name it
		}
		s = s[:i]
	}
	if i := strings.LastIndex(s, "::"); i >= 0 {
		s = s[i+len("::"):]
	}
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return noName
	case s[0] == '*' || s[0] == '^':
		return ""
	}
	name, rest := splitName(s)
	if name == "" {
		return "it does not start with a package name"
	}
	if parts(rest) > 2 {
		return "it has more than a name, a version and a build"
	}
	v, _ := splitSpec(rest)
	if v == "" || len(v) > version.MaxSpecLen || strings.ContainsAny(v, `*-^$:/\`) {
		return ""
	}
	if _, err := version.ParseSpec(v); err != nil {
		return fmt.Sprintf("its version %s does not read", quote(v))
	}
	return ""
}

// parts counts the parts of an entry after its name: the words, those an operator, a "," or a "|" joins as one.
func parts(s string) int {
	n, before := 0, ""
	for _, w := range strings.Fields(s) {
		if before == "" || !joined(before, w) {
			n++
		}
		before = w
	}
	return n
}

// purlFault says why s is no package URL, or "" for one: "pkg:", a type of ASCII letters, digits, ".", "+" and "-" that starts with no
// digit, and a name (ECMA-427). The rest, the encoding and the rules of a type included, is not looked at.
func purlFault(s string) string {
	scheme, rest, ok := strings.Cut(s, ":")
	if !ok || !strings.EqualFold(scheme, "pkg") {
		return "it does not start with pkg:"
	}
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		rest = rest[:i]
	}
	typ, name, _ := strings.Cut(strings.TrimLeft(rest, "/"), "/")
	name = strings.Trim(name, "/")
	if name == "" || name[0] == '@' && !strings.Contains(name, "/") { // "@acme/b" is a namespace and a name
		return "it has no name"
	}
	if !purlType(typ) {
		return "its type " + quote(typ) + " is none"
	}
	return ""
}

func purlType(s string) bool {
	for i, c := range []byte(s) {
		letter := c|0x20 >= 'a' && c|0x20 <= 'z'
		digit := c >= '0' && c <= '9' && i > 0
		if !letter && !digit && c != '.' && c != '+' && c != '-' {
			return false
		}
	}
	return s != ""
}
