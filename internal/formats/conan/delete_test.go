package conan

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// lifecycle is the version the tests of this file start from: two recipe revisions, the older with two binaries, one of them built twice.
type lifecycle struct {
	old, newer              conantest.Revision
	linux, rebuilt, windows conantest.Revision
}

func newLifecycle(ref string) lifecycle {
	l := lifecycle{old: conantest.Recipe(ref, "one"), newer: conantest.Recipe(ref, "two")}
	l.linux, l.rebuilt = conantest.Binary(l.old, "Linux", "one"), conantest.Binary(l.old, "Linux", "two")
	l.windows = conantest.Binary(l.old, "Windows", "one")
	return l
}

func (l lifecycle) upload() func(h *formattest.Host) error {
	return uploaded(l.old, l.linux, l.rebuilt, l.windows, l.newer)
}

// holds checks which revisions the repository serves: their files are stored, and every other revision's are not.
func holds(t *testing.T, h *formattest.Host, what string, want ...conantest.Revision) {
	t.Helper()
	var paths []string
	for _, r := range want {
		for _, f := range r.Files {
			paths = append(paths, r.Stored(f.Name))
		}
	}
	slices.Sort(paths)
	if got := slices.Sorted(maps.Keys(h.LiveItems(""))); !slices.Equal(got, paths) {
		t.Errorf("%s: the repository holds\n%s\nwant\n%s", what, strings.Join(got, "\n"), strings.Join(paths, "\n"))
	}
}

// leads checks the version's lead file; "" says that the version is gone.
func leads(t *testing.T, h *formattest.Host, what string, r *conantest.Revision) {
	t.Helper()
	got, want := "", ""
	for _, v := range h.StoredVersions() {
		got = v.LeadPath
	}
	if r != nil {
		want = r.Stored("conanfile.py")
	}
	if got != want {
		t.Errorf("%s: the version leads with %q, want %q", what, got, want)
	}
}

func remove(t *testing.T, h *formattest.Host, reason string, paths ...string) {
	t.Helper()
	if err := h.Remove(t.Context(), nil, reason, paths...); err != nil {
		t.Fatal(err)
	}
}

func refuses(t *testing.T, what string, err error, want string) {
	t.Helper()
	if errs.KindOf(err) != errs.Conflict || !strings.Contains(err.Error(), want) {
		t.Errorf("%s: %v, want a conflict that says %q", what, err, want)
	}
}

// TestR_CONAN_015_TheThreeDeletes: what each route of conan remove takes, its empty 200, the 404 of what is not held, and that a caller
// without delete removes nothing. Files of about 200 bytes.
func TestR_CONAN_015_TheThreeDeletes(t *testing.T) {
	l := newLifecycle("acme-core/1.0.0")
	o := hostOptions()
	allowed := true
	o.Allow = func(x formats.Target) error {
		if slices.Contains(x.Actions, formats.ActionDelete) && !allowed {
			return errs.E(errs.Forbidden, errs.CodeForbidden, "no delete")
		}
		return nil
	}
	h, st := newHost(t, o, l.upload())
	del := func(p string) (int, string) {
		t.Helper()
		res, err := send(h, http.MethodDelete, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		return res.Code, res.Body.String()
	}
	allowed = false
	for _, p := range []string{l.old.Dir(), l.old.Dir() + "/packages", l.linux.Dir()} {
		if code, body := del(p); code != http.StatusForbidden {
			t.Errorf("DELETE %s without delete: %d %s", p, code, body)
		}
	}
	allowed = true
	holds(t, h, "after the refusals", l.old, l.linux, l.rebuilt, l.windows, l.newer)
	for _, c := range []struct {
		what, path string
		left       []conantest.Revision
		lead       *conantest.Revision
	}{
		{"a package revision", l.rebuilt.Dir(), []conantest.Revision{l.old, l.linux, l.windows, l.newer}, &l.newer},
		{"a binary's last package revision", l.linux.Dir(), []conantest.Revision{l.old, l.windows, l.newer}, &l.newer},
		{"the newest recipe revision", l.newer.Dir(), []conantest.Revision{l.old, l.windows}, &l.old},
		{"every binary", l.old.Dir() + "/packages", []conantest.Revision{l.old}, &l.old},
		{"the last recipe revision", l.old.Dir(), nil, nil},
	} {
		if code, body := del(c.path); code != http.StatusOK || body != "" {
			t.Errorf("%s: %d %q", c.what, code, body)
		}
		holds(t, h, c.what, c.left...)
		leads(t, h, c.what, c.lead)
		if c.path != l.old.Dir()+"/packages" { // a recipe revision without binaries keeps its own answer
			if code, body := del(c.path); code != http.StatusNotFound {
				t.Errorf("%s again: %d %s", c.what, code, body)
			}
		}
	}
	notHeld(t, h, "v2/conans/acme-core/1.0.0/_/_/latest")
	if len(st.revisions) != 0 {
		t.Errorf("%d revisions keep their row with no file left", len(st.revisions))
	}
}

// TestR_CONAN_015_ARevisionGoesWhole: one file of a complete revision, removed by its path, takes the revision and the binaries of a recipe
// revision, those of an unfinished upload included (Q-CONAN-54); a metadata file and a file of an unfinished upload go alone.
func TestR_CONAN_015_ARevisionGoesWhole(t *testing.T) {
	l := newLifecycle("acme-core/1.0.0")
	building := conantest.Binary(l.old, "Macos", "one")
	log := l.newer.Just("metadata/build.log", []byte("ok\n"))
	h, _ := newHost(t, hostOptions(), l.upload(), uploaded(log), started(building))
	half := building.Without("conanmanifest.txt")

	remove(t, h, "trash", log.Stored("metadata/build.log"))
	holds(t, h, "a metadata file", l.old, l.linux, l.rebuilt, l.windows, l.newer, half)
	remove(t, h, "delete", l.rebuilt.Stored("conan_package.tgz"))
	holds(t, h, "a file of a package revision", l.old, l.linux, l.windows, l.newer, half)
	remove(t, h, "delete", building.Stored("conaninfo.txt"))
	holds(t, h, "a file of an unfinished upload", l.old, l.linux, l.windows, l.newer, half.Without("conaninfo.txt"))
	remove(t, h, "trash", l.old.Stored("conan_sources.tgz"))
	holds(t, h, "a file of a recipe revision", l.newer)
	leads(t, h, "a file of a recipe revision", &l.newer)
}

// TestR_CONAN_015_ARestoreBringsTheRevisionBack: a recipe revision comes back with its binaries under its time, and is not the newest
// again (Q-CONAN-53).
func TestR_CONAN_015_ARestoreBringsTheRevisionBack(t *testing.T) {
	l := newLifecycle("acme-core/1.0.0")
	h, st := newHost(t, hostOptions(), l.upload())
	before := row(t, st, l.old)
	remove(t, h, "trash", l.old.Stored("conanmanifest.txt"))
	if got := row(t, st, l.old); got.Held || !got.Complete {
		t.Errorf("in the trash: %+v", got)
	}
	if err := h.Restore(t.Context(), nil, l.old.Stored("conanmanifest.txt")); err != nil {
		t.Fatal(err)
	}
	holds(t, h, "restored", l.old, l.linux, l.rebuilt, l.windows, l.newer)
	leads(t, h, "restored", &l.newer)
	if got := row(t, st, l.old); got != before {
		t.Errorf("the restored revision is %+v, it was %+v", got, before)
	}
}

// TestR_CONAN_015_ARestoreRefusesHalfARevision: each restore that would leave a revision no read can serve stays in the trash, and says
// what to do.
func TestR_CONAN_015_ARestoreRefusesHalfARevision(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	binary := conantest.Binary(recipe, "Linux", "one")
	log := recipe.Just("metadata/build.log", []byte("ok\n"))
	for _, c := range []struct {
		name          string
		first, second []string // two removals; the first is restored
		meanwhile     func(h *formattest.Host) error
		want          string
	}{
		{
			name: "a binary without its recipe revision", first: []string{binary.Stored("conanmanifest.txt")}, second: []string{recipe.Stored("conanmanifest.txt")},
			want: "restore the recipe revision first",
		},
		{
			name: "a metadata file without its revision", first: []string{log.Stored("metadata/build.log")}, second: []string{recipe.Stored("conanmanifest.txt")},
			want: "restore the revision first",
		},
		{
			name: "a revision beside an unfinished upload of it", first: []string{recipe.Stored("conanmanifest.txt")},
			meanwhile: uploaded(only(recipe, "conan_sources.tgz")), want: "An unfinished upload",
		},
	} {
		h, st := newHost(t, hostOptions(), uploaded(recipe, log, binary))
		remove(t, h, "trash", c.first...)
		if c.second != nil {
			remove(t, h, "trash", c.second...)
		}
		if c.meanwhile != nil {
			if err := c.meanwhile(h); err != nil {
				t.Fatal(err)
			}
		}
		left := len(h.LiveItems(""))
		refuses(t, c.name, h.Restore(t.Context(), nil, c.first[0]), c.want)
		if n := len(h.LiveItems("")); n != left {
			t.Errorf("%s: the refused restore changed the repository from %d files to %d", c.name, left, n)
		}
		if row(t, st, recipe).Held {
			t.Errorf("%s: the recipe revision is held", c.name)
		}
	}
}

// TestR_CONAN_013_AnUploadAfterTheRemoval: a revision in the trash may be uploaded again and takes a new time (R-CONAN-013).
func TestR_CONAN_013_AnUploadAfterTheRemoval(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	h, st := newHost(t, hostOptions(), uploaded(recipe))
	before := row(t, st, recipe)
	remove(t, h, "trash", recipe.Stored("conanmanifest.txt"))
	if err := uploaded(recipe)(h); err != nil {
		t.Fatal(err)
	}
	if got := row(t, st, recipe); !got.Held || !got.RevisedAt.After(before.RevisedAt) {
		t.Errorf("uploaded again: %+v, before %+v", got, before)
	}
	leads(t, h, "uploaded again", &recipe)
}

// TestR_CONAN_015_AMoveDeletesNothingItDidNotTake: the source's removal of a moved recipe revision is refused while a binary of it stays
// behind.
func TestR_CONAN_015_AMoveDeletesNothingItDidNotTake(t *testing.T) {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	binary := conantest.Binary(recipe, "Linux", "one")
	h, st := newHost(t, hostOptions(), uploaded(recipe, binary))
	errScope := errors.New("the scope")
	for _, c := range []struct {
		what  string
		scope func(context.Context, string) (bool, error)
		check func(error)
	}{
		{"left behind", func(context.Context, string) (bool, error) { return false, nil }, func(err error) { refuses(t, "left behind", err, "which it does not take along") }},
		{"taken along", func(context.Context, string) (bool, error) { return true, nil }, func(err error) {
			if err != nil {
				t.Error(err)
			}
		}},
		{"unknown", func(context.Context, string) (bool, error) { return false, errScope }, func(err error) {
			if !errors.Is(err, errScope) {
				t.Error(err)
			}
		}},
	} {
		err := h.Write(t.Context(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return New().OnItemsRemoved(t.Context(), tx, formats.ItemsEvent{
				Repo: h.Ref(), Reason: "move", Packages: w, Data: st, InScope: c.scope, Cascade: func(context.Context, ...string) error { return nil },
				Items: []formats.RemovedItem{{Item: formats.ItemRef{Path: recipe.Stored("conanfile.py")}}},
			})
		})
		c.check(err)
	}
}
