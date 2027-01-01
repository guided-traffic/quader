package rpmfile

import (
	"bytes"
	"cmp"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// The tags of the scripts a package runs (rpmtag.h of rpm 4.19, asked of the library with rpmTagGetValue). Those that end in Change hold
// the flags that say how rpm changes a script before it runs it.
const (
	tagPreIn             = 1023 // PREIN
	tagPostIn            = 1024 // POSTIN
	tagPreUn             = 1025 // PREUN
	tagPostUn            = 1026 // POSTUN
	tagTriggerScripts    = 1065 // TRIGGERSCRIPTS
	tagTriggerName       = 1066 // TRIGGERNAME
	tagTriggerVersion    = 1067 // TRIGGERVERSION
	tagTriggerFlags      = 1068 // TRIGGERFLAGS
	tagTriggerIndex      = 1069 // TRIGGERINDEX
	tagVerifyScript      = 1079 // VERIFYSCRIPT
	tagPreInProg         = 1085 // PREINPROG
	tagPostInProg        = 1086 // POSTINPROG
	tagPreUnProg         = 1087 // PREUNPROG
	tagPostUnProg        = 1088 // POSTUNPROG
	tagVerifyProg        = 1091 // VERIFYSCRIPTPROG
	tagTriggerProg       = 1092 // TRIGGERSCRIPTPROG
	tagPreTrans          = 1151 // PRETRANS
	tagPostTrans         = 1152 // POSTTRANS
	tagPreTransProg      = 1153 // PRETRANSPROG
	tagPostTransProg     = 1154 // POSTTRANSPROG
	tagPreInChange       = 5020 // PREINFLAGS
	tagPostInChange      = 5021 // POSTINFLAGS
	tagPreUnChange       = 5022 // PREUNFLAGS
	tagPostUnChange      = 5023 // POSTUNFLAGS
	tagPreTransChange    = 5024 // PRETRANSFLAGS
	tagPostTransChange   = 5025 // POSTTRANSFLAGS
	tagVerifyChange      = 5026 // VERIFYSCRIPTFLAGS
	tagTriggerChange     = 5027 // TRIGGERSCRIPTFLAGS
	tagFileTrigger       = 5066 // FILETRIGGERSCRIPTS
	tagFileTrigProg      = 5067 // FILETRIGGERSCRIPTPROG
	tagFileTrigChange    = 5068 // FILETRIGGERSCRIPTFLAGS
	tagFileTrigName      = 5069 // FILETRIGGERNAME
	tagFileTrigIndex     = 5070 // FILETRIGGERINDEX
	tagFileTrigVersion   = 5071 // FILETRIGGERVERSION
	tagFileTrigFlags     = 5072 // FILETRIGGERFLAGS
	tagTransTrigger      = 5076 // TRANSFILETRIGGERSCRIPTS
	tagTransTrigProg     = 5077 // TRANSFILETRIGGERSCRIPTPROG
	tagTransTrigChange   = 5078 // TRANSFILETRIGGERSCRIPTFLAGS
	tagTransTrigName     = 5079 // TRANSFILETRIGGERNAME
	tagTransTrigIndex    = 5080 // TRANSFILETRIGGERINDEX
	tagTransTrigVer      = 5081 // TRANSFILETRIGGERVERSION
	tagTransTrigFlags    = 5082 // TRANSFILETRIGGERFLAGS
	tagPreUnTrans        = 5103 // PREUNTRANS
	tagPostUnTrans       = 5104 // POSTUNTRANS
	tagPreUnTransProg    = 5105 // PREUNTRANSPROG
	tagPostUnTransProg   = 5106 // POSTUNTRANSPROG
	tagPreUnTransChange  = 5107 // PREUNTRANSFLAGS
	tagPostUnTransChange = 5108 // POSTUNTRANSFLAGS
)

// The flags that say when a trigger runs (rpmds.h).
const (
	senseTriggerIn     = 1 << 16
	senseTriggerUn     = 1 << 17
	senseTriggerPostUn = 1 << 18
	senseTriggerPreIn  = 1 << 25
)

// changesText are the flags of a script whose text rpm changes before it runs it (rpmscript.h of rpm 4.19): it expands the macros in it
// (RPMSCRIPT_FLAG_EXPAND), or formats it with the package's own fields (RPMSCRIPT_FLAG_QFORMAT).
const changesText = 1<<0 | 1<<1

// scriptlets are the scripts of a package that run by themselves, in the order they are shown: the name of the spec file, the tag of the
// text, the tag of the program that runs it and the tag of its flags.
var scriptlets = [...]struct {
	name               string
	body, prog, change uint32
}{
	{"%pretrans", tagPreTrans, tagPreTransProg, tagPreTransChange},
	{"%pre", tagPreIn, tagPreInProg, tagPreInChange},
	{"%post", tagPostIn, tagPostInProg, tagPostInChange},
	{"%posttrans", tagPostTrans, tagPostTransProg, tagPostTransChange},
	{"%preuntrans", tagPreUnTrans, tagPreUnTransProg, tagPreUnTransChange},
	{"%preun", tagPreUn, tagPreUnProg, tagPreUnChange},
	{"%postun", tagPostUn, tagPostUnProg, tagPostUnChange},
	{"%postuntrans", tagPostUnTrans, tagPostUnTransProg, tagPostUnTransChange},
	{"%verifyscript", tagVerifyScript, tagVerifyProg, tagVerifyChange},
}

// triggers are the scripts that run for another package or for the files below a folder: the start of their names and the tags of the texts,
// of the programs, of their flags and of the list of what they watch, whose entries name their script by its index. first is the first of
// the moments a trigger of the kind has: rpm runs none for files before they are installed.
var triggers = [...]trigger{
	{"%trigger", tagTriggerScripts, tagTriggerProg, tagTriggerChange, tagTriggerName, tagTriggerIndex, tagTriggerVersion, tagTriggerFlags, 0},
	{"%filetrigger", tagFileTrigger, tagFileTrigProg, tagFileTrigChange, tagFileTrigName, tagFileTrigIndex, tagFileTrigVersion, tagFileTrigFlags, 1},
	{"%transfiletrigger", tagTransTrigger, tagTransTrigProg, tagTransTrigChange, tagTransTrigName, tagTransTrigIndex, tagTransTrigVer, tagTransTrigFlags, 1},
}

type trigger struct {
	prefix                                          string
	body, prog, change, name, index, version, flags uint32
	first                                           int
}

// moment is when a trigger runs: the flag that says so and the end of the trigger's name.
type moment struct {
	flag uint64
	name string
}

// moments are the moments of a trigger in the order they are shown.
var moments = [...]moment{{senseTriggerPreIn, "prein"}, {senseTriggerIn, "in"}, {senseTriggerUn, "un"}, {senseTriggerPostUn, "postun"}}

// isScriptText reports whether tag holds texts of scripts. No list of the metadata takes one and scripttext bounds what is kept of it, so
// the header's own size is the bound of its length (Q-RPM-60580).
func isScriptText(tag uint32) bool {
	for _, s := range scriptlets {
		if s.body == tag {
			return true
		}
	}
	for _, t := range triggers {
		if t.body == tag {
			return true
		}
	}
	return false
}

// ScriptOrder is the first words of the names of a package's scripts, in the order they are shown.
func ScriptOrder() []string {
	var out []string
	for _, s := range scriptlets {
		out = append(out, s.name)
	}
	for _, t := range triggers {
		for _, m := range moments[t.first:] {
			out = append(out, t.prefix+m.name)
		}
	}
	return out
}

// WithoutVersions is the name of a script without the versions of the packages it watches: "%triggerin -- glibc < 2.3, bash" is
// "%triggerin -- glibc, bash".
func WithoutVersions(name string) string {
	kind, list, found := strings.Cut(name, scripttext.Watches)
	if !found || strings.HasPrefix(list, "/") {
		return name
	}
	watched := strings.Split(list, ", ")
	for i := range watched {
		watched[i], _, _ = strings.Cut(watched[i], " ")
	}
	return kind + scripttext.Watches + strings.Join(watched, ", ")
}

// readScripts keeps the scripts the package runs when it is installed, upgraded, removed or verified, and those it runs for other packages
// and files (R-RPM-8530). A script is there when the header names its text or the program that runs it, in whatever kind of package: a
// header marked as a source package is read like any other, so "none" is said only of a header that holds none. Tags that do not fit
// together leave the package's scripts unread and refuse nothing: no part of them is kept, since it would read as if it were all. A text
// is read where it lies in the header, so one that is not kept is not copied; the scripts are counted and their kept texts summed as they
// are added, and nothing is kept past a bound.
func readScripts(p *Package, h, _ *header) error {
	r := scriptReader{h: h}
	if r.scriptlets() && r.triggers() {
		p.Scripts, p.ScriptsRead = r.out, true
	}
	return nil
}

// scriptReader reads the scripts of one header; each of its steps reports whether what the header says fits together and in the bounds.
type scriptReader struct {
	h     *header
	out   []scripttext.Script
	texts int
}

func (r *scriptReader) scriptlets() bool {
	for _, s := range scriptlets {
		text, held, err := r.h.typed(s.body, typeString)
		if err != nil {
			return false
		}
		prog, ok, err := r.h.typed(s.prog, typeString, typeStringArray)
		if err != nil || (ok && prog.count > scripttext.MaxInterpreter) {
			return false
		}
		if !ok && !held {
			continue
		}
		var interpreter string
		if ok {
			interpreter = strings.Join(r.h.strs(prog), " ")
		}
		var body []byte
		if held {
			body = r.h.store[text.offset : text.end-1]
		}
		rewritten, ok := r.rewritten(s.change)
		if !ok || !r.add(s.name, interpreter, body, rewritten(0)) {
			return false
		}
	}
	return true
}

// rewritten reports of the script at an index whether rpm changes its text before it runs it, by the flags of the tag: rpm takes the flag at
// the script's index and none past the list's end. ok is false for flags of another type than rpm's.
func (r *scriptReader) rewritten(tag uint32) (at func(script int) bool, ok bool) {
	flags, err := r.h.ints(tag, typeInt32)
	return func(script int) bool { return script < len(flags) && flags[script]&changesText != 0 }, err == nil
}

// add keeps one script by the rules every format's scripts have.
func (r *scriptReader) add(name, interpreter string, body []byte, rewritten bool) bool {
	if len(r.out) == scripttext.MaxScripts {
		return false
	}
	s, err := scripttext.Of(name, true, int64(len(body)), bytes.NewReader(body))
	if r.texts += len(s.Text); err != nil || r.texts > scripttext.MaxTexts {
		return false
	}
	s.Interpreter, s.Rewritten = interpreter, rewritten
	r.out = append(r.out, s)
	return true
}

func (r *scriptReader) triggers() bool {
	for _, t := range triggers {
		if !r.h.has(t.body) && !r.h.has(t.name) {
			continue
		}
		texts, ok, err := r.h.typed(t.body, typeStringArray)
		if !ok || err != nil || texts.count > scripttext.MaxScripts {
			return false
		}
		bodies := slices.Collect(r.h.views(texts))
		progs, err := r.h.strArray(t.prog)
		if err != nil || (progs != nil && len(progs) != len(bodies)) {
			return false
		}
		rewritten, ok := r.rewritten(t.change)
		if !ok {
			return false
		}
		list, ok := r.watched(t, len(bodies))
		if !ok {
			return false
		}
		for _, w := range list {
			var interpreter string
			if progs != nil {
				interpreter = progs[w.script]
			}
			if !r.add(t.prefix+moments[w.moment].name+scripttext.Watches+w.names, interpreter, bodies[w.script], rewritten(w.script)) {
				return false
			}
		}
	}
	return true
}

// watch is one trigger: its script, the index of its moment and what it watches.
type watch struct {
	script, moment int
	names          string
}

// watched are the triggers of one list by their moment, those of one moment in the header's order: every script with the packages (and the
// versions of them) or the folders the entries with its index name. It reports false when the lists differ in length, an entry names no
// script or not exactly one moment of its kind, two entries of one script name different moments, or a script has no entry.
func (r *scriptReader) watched(t trigger, scripts int) ([]watch, bool) {
	names, err1 := r.h.strArray(t.name)
	of, err2 := r.h.ints(t.index, typeInt32)
	flags, err3 := r.h.ints(t.flags, typeInt32)
	versions, err4 := r.h.strArray(t.version)
	if cmp.Or(err1, err2, err3, err4) != nil || len(of) != len(names) || len(flags) != len(names) || (versions != nil && len(versions) != len(names)) {
		return nil, false
	}
	out := make([]watch, scripts)
	for i := range out {
		out[i] = watch{script: i, moment: -1}
	}
	for i, n := range names {
		when := momentOf(flags[i])
		if of[i] >= uint64(scripts) || when < t.first { //nolint:gosec // G115: at most scripttext.MaxScripts
			return nil, false
		}
		w := &out[of[i]]
		if w.moment >= 0 && w.moment != when {
			return nil, false
		}
		w.moment = when
		if versions != nil {
			n += condition(flags[i], versions[i])
		}
		w.names = scripttext.Watch(w.names, n, maxWatched)
	}
	if slices.ContainsFunc(out, func(w watch) bool { return w.moment < 0 }) {
		return nil, false
	}
	slices.SortStableFunc(out, func(a, b watch) int { return cmp.Compare(a.moment, b.moment) })
	return out, true
}

// momentOf is the index of the one moment an entry's flags name, -1 for none or several.
func momentOf(flags uint64) int {
	when := -1
	for i, m := range moments {
		switch {
		case flags&m.flag == 0:
		case when >= 0:
			return -1
		default:
			when = i
		}
	}
	return when
}

// condition is the version an entry watches as a spec file writes it: " < 256", or nothing for any version.
func condition(flags uint64, version string) string {
	var op string
	for _, f := range []struct {
		flag uint64
		sign string
	}{{SenseLess, "<"}, {SenseGreater, ">"}, {SenseEqual, "="}} {
		if flags&f.flag != 0 {
			op += f.sign
		}
	}
	if op == "" || version == "" {
		return ""
	}
	return " " + op + " " + version
}

// maxWatched is what a trigger's name leaves for what it watches.
const maxWatched = scripttext.MaxName - len("%transfiletriggerpostun"+scripttext.Watches)
