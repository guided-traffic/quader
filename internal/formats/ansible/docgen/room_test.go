package docgen_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/yamlscan"
	"github.com/guided-traffic/quader/internal/workmem"
)

// ledger is a request's ticket of the memory guard: it answers the first room charges and refuses every later one.
type ledger struct {
	room  int
	asked []int64
	// before is what was held at each charge.
	before []int64
	held   int64
}

func (l *ledger) ChargeWork(_ context.Context, n int64) (func(), error) {
	l.asked, l.before = append(l.asked, n), append(l.before, l.held)
	if len(l.asked) > l.room {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.")
	}
	l.held += n
	return func() { l.held -= n }, nil
}

func (l *ledger) in(t *testing.T) context.Context { return workmem.With(t.Context(), l) }

// feed hands the members to a tap in the order of their paths.
func feed(tap collection.Tap, members map[string]string) {
	paths := make([]string, 0, len(members))
	for p := range members {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		if _, ok := tap.Wants(p, int64(len(members[p]))); ok {
			tap.Take(p, []byte(members[p]))
		}
	}
}

func costOf(text string) int64 {
	return yamlscan.TreeCost(len(text), yamlscan.Indicators([]byte(text)))
}

// TestR_ANS_034_WhatTheGeneratorHoldsIsChargedUntilTheBuildEnds: the tree of each text is charged before it is built and given back when it
// is shaped, that of a fragment the entries merge stays charged until the build ends. What the build returns is charged before that and stays,
// since the request holds it until it is stored. Unit, below a millisecond;
// two fragments of 40 options.
func TestR_ANS_034_WhatTheGeneratorHoldsIsChargedUntilTheBuildEnds(t *testing.T) {
	options := "options:\n" + strings.Repeat("  o_: {}\n", 40)
	for i := range 40 {
		options = strings.Replace(options, "o_:", "o"+string(rune('a'+i%26))+string(rune('a'+i/26))+":", 1)
	}
	const doc = "module: m\nextends_documentation_fragment: [acme.tools.a, acme.tools.b]\n"
	members := map[string]string{
		"plugins/doc_fragments/a.py": fragmentFile("DOCUMENTATION", options), "plugins/doc_fragments/b.py": fragmentFile("DOCUMENTATION", options),
		"plugins/modules/m1.py": "DOCUMENTATION = r'''\n" + doc + "'''\n", "plugins/modules/m2.py": "DOCUMENTATION = r'''\n" + doc + "'''\n",
	}
	l := &ledger{room: 1000}
	g := docgen.NewGenerator(l.in(t), docgen.DefaultLimits())
	feed(g, members)
	set, err := g.Build("", testCollection)
	if err != nil || !strings.Contains(string(entry(t, set, "module", "m2").Doc), `"name":"oaa"`) {
		t.Fatalf("the build: %v, %s", err, entry(t, set, "module", "m2").Doc)
	}
	fragment, module := costOf("\n"+options+"\n"), costOf("\n"+doc)
	if !slices.Contains(l.asked, module) {
		t.Fatalf("charged %v, not the %d of the first module", l.asked, module)
	}
	trees := l.asked[slices.Index(l.asked, module):]
	want := []int64{module, fragment, fragment, module}
	if len(trees) != len(want)+1 || !slices.Equal(trees[:len(want)], want) {
		t.Fatalf("charged %v, want %v for the trees and once for the result", trees, want)
	}
	if last := l.before[len(l.before)-2]; last < 2*fragment || last >= 2*fragment+module+l.asked[0]+1 {
		t.Errorf("%d bytes were held when the second module was read, want the texts and the two fragments, %d", last, 2*fragment)
	}
	result := trees[len(want)]
	if text := set.TextBytes(); result < text || result > text+16<<10 {
		t.Errorf("%d bytes charged for a result of %d bytes of text", result, text)
	}
	if l.held != result {
		t.Errorf("%d bytes stay charged after the build, want the %d of its result", l.held, result)
	}
}

// TestR_ANS_034_AReplicaWithoutRoomIsNoDocumentationLeftOut: wherever a charge is refused, a pass ends with the guard's refusal and gives
// back what it was charged; documentation is never left out, and no warning blames a file. Unit, about a millisecond, texts of bytes.
func TestR_ANS_034_AReplicaWithoutRoomIsNoDocumentationLeftOut(t *testing.T) {
	members := map[string]string{
		"README.md": "# tools\n", "changelogs/changelog.yaml": "releases:\n  1.0.0: {changes: {minor_changes: [x]}}\n", "changelogs/config.yaml": "title: tools\n",
		"plugins/doc_fragments/a.py": fragmentFile("DOCUMENTATION", "options:\n  o: {type: str}", "TLS", "options:\n  cert: {type: path}"),
		"plugins/modules/m.py":       "DOCUMENTATION = '''\nmodule: m\nextends_documentation_fragment: acme.tools.a\n'''\nRETURN = '''\nx: {type: str}\n'''\n",
		"plugins/modules/n.yml":      "DOCUMENTATION:\n  module: n\n", "plugins/modules/n.py": "\n",
		"roles/web/meta/argument_specs.yml": "argument_specs: {main: {options: {port: {type: int}}}}\n",
	}
	role := map[string]string{"web/meta/main.yml": "galaxy_info: {license: MIT}\n", "web/meta/argument_specs.yml": members["roles/web/meta/argument_specs.yml"]}
	doc := extending(t, "acme.base.conn", "")
	base := &holder{t: t, held: map[string]map[string]string{"acme.base": {"plugins/doc_fragments/conn.py": members["plugins/doc_fragments/a.py"]}}}
	for what, pass := range map[string]struct {
		charges int
		run     func(ctx context.Context) (whole bool, err error)
	}{
		// The texts, the changelog and its configuration, the module's two strings and its fragment, the sidecar, the role's tree and its
		// copy, the fragment no entry names, the result.
		"a publish": {11, func(ctx context.Context) (bool, error) {
			g := docgen.NewGenerator(ctx, docgen.DefaultLimits())
			defer g.Release()
			feed(g, members)
			set, err := g.Build("README.md", testCollection)
			return set.Readme != nil && set.Changelog != nil && len(set.Fragments) == 2 && len(set.Warnings) == 0, err
		}},
		// The texts, the changelog and its configuration, the two attributes of the fragment, the role's tree and its copy, the result.
		"a remote's archive": {8, func(ctx context.Context) (bool, error) {
			r := docgen.NewArchiveTextsReader(ctx)
			defer r.Release()
			feed(r, members)
			got, err := r.Texts(testCollection)
			return got.Changelog != nil && len(got.Fragments) == 2 && len(got.Roles) == 1, err
		}},
		"a role's archive": {6, func(ctx context.Context) (bool, error) {
			r := docgen.NewRoleArchiveReader(ctx)
			defer r.Release()
			for _, p := range []string{"web/meta/argument_specs.yml", "web/meta/main.yml"} {
				if r.Wants(p, int64(len(role[p]))) {
					r.Take(p, []byte(role[p]))
				}
			}
			got, err := r.Facts()
			return len(got.Licenses) == 1 && got.EntryPoints != nil, err
		}},
		"an entry that takes a fragment over": {2, func(ctx context.Context) (bool, error) {
			m := docgen.NewForeign(ctx, testCollection, base.hold)
			defer m.Release()
			out, taken, err := m.Merge(doc)
			return len(taken) == 1 && strings.Contains(string(out), `"name":"o"`), err
		}},
	} {
		for room := range pass.charges + 1 {
			l := &ledger{room: room}
			whole, err := pass.run(l.in(t))
			if room == pass.charges {
				if err != nil || !whole || len(l.asked) != pass.charges {
					t.Errorf("%s with room for all: %v, whole %v, %d charges, want %d", what, err, whole, len(l.asked), pass.charges)
				}
			} else if !untrusted.NoRoom(err) || whole || len(l.asked) != room+1 {
				t.Errorf("%s with room for %d charges: %v, whole %v after %d, want the guard's refusal at once", what, room, err, whole, len(l.asked))
			}
			kept := int64(0) // what the pass returns, its last charge, but for an entry's answer
			if room == pass.charges && what != "an entry that takes a fragment over" {
				kept = l.asked[len(l.asked)-1]
			}
			if l.held != kept {
				t.Errorf("%s with room for %d charges: %d bytes stay charged, want %d", what, room, l.held, kept)
			}
		}
	}
}
