package composer

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// walkedTwin counts the rows a walk hands over.
type walkedTwin struct {
	*twin
	rows int
}

func (w *walkedTwin) Entries(ctx context.Context, repoID int64, name string, begin func(), visit func(*rows.Version) error) error {
	return w.twin.Entries(ctx, repoID, name, begin, func(v *rows.Version) error { w.rows++; return visit(v) })
}

// threeVersions are a local repository's rows of the kit's package: 3.0.0, 2.0.0 and 1.0.0, each with a description of size bytes.
func threeVersions(t *testing.T, repoID int64, size int) *walkedTwin {
	t.Helper()
	st := newTwin()
	for _, v := range []string{"1.0.0", "2.0.0", "3.0.0"} {
		if err := st.PutVersion(t.Context(), nil, *localRow(repoID, v, strings.Repeat(v[:1], size))); err != nil {
			t.Fatal(err)
		}
	}
	return &walkedTwin{twin: st}
}

// rendered is the document of a package of repository 1 that lists want, its charge given back.
func rendered(ctx context.Context, f *Format, st Store, name string, want []string) ([]byte, error) {
	mem := newRowsMeter(ctx)
	defer mem.Release()
	return renderDocument(ctx, f.text(mem.Add), mem, st, 1, name, want, testRepo, f.limits())
}

// boundSentence is the refusal of a document past the bound.
func boundSentence(of string) string {
	return "The document of " + of + " is larger than the bound of a rendered document (64 MiB)."
}

// TestR_COMPOSER_019_ALocalMembersPartHasTheBoundOfADocument: the entries of a local member past the bound of a rendered document refuse
// the virtual repository's document with a sentence that names the member, and the rows are read no further; the member is not left out,
// whose versions another member's would stand for. Unit, three versions of 1 KB, milliseconds.
func TestR_COMPOSER_019_ALocalMembersPartHasTheBoundOfADocument(t *testing.T) {
	st := threeVersions(t, vLocal.ID, 1000)
	f := New()
	f.documentBytes = 2000
	rq := &formats.Request{Host: formattest.NewHost(f, formattest.HostOptions{Data: st})}
	_, _, _, err := f.Virtual().LocalDocument(t.Context(), rq, vLocal, formats.Path{Path: documentPath(kitPackage, false)}, "")
	e, ok := errs.As(err)
	if want := boundSentence(kitPackage + " in the member " + vLocal.Name.String()); !ok || e.Kind != errs.Internal || e.Detail != want {
		t.Errorf("the member's part gave %v, want %q", err, want)
	}
	if st.rows != 2 {
		t.Errorf("the walk handed over %d rows, want it ended by the second", st.rows)
	}
}

// writers are the three that write a package's document, each of three versions whose descriptions are of size bytes, and a local member's
// part of a virtual repository's.
func writers(t *testing.T, size int) map[string]func(ctx context.Context, f *Format) error {
	path := documentPath(kitPackage, false)
	part := func(ctx context.Context, f *Format) ([]byte, error) {
		rq := &formats.Request{Host: formattest.NewHost(f, formattest.HostOptions{Data: threeVersions(t, vLocal.ID, size)})}
		b, _, _, err := f.Virtual().LocalDocument(ctx, rq, vLocal, formats.Path{Path: path}, "")
		return b, err
	}
	return map[string]func(ctx context.Context, f *Format) error{
		"a local's document": func(ctx context.Context, f *Format) error {
			_, err := rendered(ctx, f, threeVersions(t, 1, size), kitPackage, []string{"1.0.0", "2.0.0", "3.0.0"})
			return err
		},
		"a local member's part": func(ctx context.Context, f *Format) error {
			_, err := part(ctx, f)
			return err
		},
		"a remote's document": func(ctx context.Context, f *Format) error {
			doc, err := rendered(t.Context(), New(), threeVersions(t, 1, size), kitPackage, []string{"1.0.0", "2.0.0", "3.0.0"})
			if err != nil {
				return err
			}
			up, err := readDocument(t.Context(), newMeter(t.Context()), doc, kitPackage, false, f.limits())
			if err != nil {
				return err
			}
			mem := newMeter(ctx)
			defer mem.Release()
			_, err = renderRemote(f.text(mem.Add), kitPackage, up.entries, up.filter, testRepo, nil)
			return err
		},
		"a virtual's document": func(ctx context.Context, f *Format) error {
			b, err := part(t.Context(), New())
			if err != nil {
				return err
			}
			var x vdoc
			if err := json.Unmarshal(b, &x); err != nil {
				return err
			}
			mem := newMeter(ctx)
			defer mem.Release()
			_, err = renderVirtual(f.text(mem.Add), kitPackage, x, []bool{true, true, true}, testRepo, f.limits())
			return err
		},
	}
}

// TestR_COMPOSER_005_ADocumentPastItsBoundSaysSo: each of the three that write a document refuses one past the bound with the same
// sentence, which names the package and the bound; a remote's is the upstream's. Unit, three versions of 1 KB, milliseconds.
func TestR_COMPOSER_005_ADocumentPastItsBoundSaysSo(t *testing.T) {
	all := writers(t, 1000)
	delete(all, "a local member's part")
	for name, write := range all {
		f, kind := New(), errs.Internal
		f.documentBytes = 2000
		if name == "a remote's document" {
			kind = errs.UpstreamFailed
		}
		err := write(t.Context(), f)
		if e, ok := errs.As(err); !ok || e.Kind != kind || e.Detail != boundSentence(kitPackage) {
			t.Errorf("%s: %v, want %q", name, err, boundSentence(kitPackage))
		}
	}
}

// TestR_COMPOSER_005_WhatADocumentIsWrittenOfIsCharged (R-ARCH-005 step 4): what a document and a local member's part are written of is
// charged as it grows, and a replica without room answers 503 server_busy, also in the middle. Unit, three versions of 100 KB,
// milliseconds.
func TestR_COMPOSER_005_WhatADocumentIsWrittenOfIsCharged(t *testing.T) {
	for name, write := range writers(t, 100_000) {
		var l formattest.WorkLedger
		if err := write(l.In(t.Context()), New()); err != nil || l.Charged < 300_000 || l.Held != 0 {
			t.Errorf("%s: %v, charged %d and left %d, want its 300 KB or more and none", name, err, l.Charged, l.Held)
		}
		for grants := range 2 {
			l := formattest.WorkLedger{Refuse: true, Grants: grants}
			err := write(l.In(t.Context()), New())
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy || l.Held != 0 {
				t.Errorf("%s without room after %d charges: %v, %d held, want server_busy and none", name, grants, err, l.Held)
			}
		}
	}
}
