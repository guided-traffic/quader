package items

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_ARCH_005_TheStoreWritesNoPathARequestCouldNotName: a format builds a file's path from a body, so the store holds every path it
// writes to the rules of a request's own path before it writes an object or a row (Q-ARCH-1960): the lead of a commit, a linked commit and
// a link in a fill's transaction, a companion, a published file and a folder. A removal is not held to them, so that a file under such a
// path can go. Unit, a store without a database, microseconds, paths of up to 2 KiB.
func TestR_ARCH_005_TheStoreWritesNoPathARequestCouldNotName(t *testing.T) {
	ctx, s := context.Background(), &Store{}
	body := &Spooled{}
	at := func(p string) repository.Cleaned { return repository.Cleaned{Path: p} }
	commit := func(p string) CommitSpec {
		return CommitSpec{Path: at(p), Spooled: body, Origin: OriginUpload, BeginCommit: func() { t.Errorf("a commit at %.40q began", p) }}
	}
	writes := map[string]func(p string) error{
		"a commit":        func(p string) error { _, err := s.Commit(ctx, commit(p)); return err },
		"a linked commit": func(p string) error { _, err := s.CommitLinked(ctx, commit(p), blob.Digests{}); return err },
		"a link":          func(p string) error { _, err := s.LinkIn(ctx, nil, commit(p), blob.Digests{}); return err },
		"a companion": func(p string) error {
			spec := commit("pkg/a.tgz")
			spec.Companions = []Companion{{Path: at(p), Spooled: body}}
			_, err := s.Commit(ctx, spec)
			return err
		},
		"a published file": func(p string) error { return checkPublication([]GeneratedFile{{Path: at(p), Spooled: body}}, nil) },
		"a folder":         func(p string) error { _, err := s.CreateFolder(ctx, FolderSpec{Path: p}); return err },
	}
	for name, p := range map[string]string{
		"no path":                 "",
		"a bidirectional control": "pkg/a\u202egpj.exe",
		"a control character":     "pkg/a\nb",
		"no UTF-8":                "pkg/a\xff",
		"an empty segment":        "pkg//a",
		"a trailing slash":        "pkg/a/",
		"a parent segment":        "pkg/../a",
		"a backslash":             `pkg\a`,
		"a segment of 256 bytes":  "pkg/" + strings.Repeat("a", 256),
		"a path over the bound":   strings.Repeat("a/", repository.MaxPathBytes/2) + "a",
	} {
		for what, write := range writes {
			if e, ok := errs.As(write(p)); !ok || e.Kind != errs.Invalid || e.Code != errs.CodeInvalidPath {
				t.Errorf("%s under %s: %v, want invalid_path", what, name, e)
			}
		}
		if err := checkPublication(nil, []repository.Cleaned{at(p)}); p != "" && err != nil {
			t.Errorf("the removal of %s: %v, want it taken", name, err)
		}
	}
	if err := checkPublication([]GeneratedFile{{Path: at("pkg/" + strings.Repeat("a", 255)), Spooled: body}}, nil); err != nil {
		t.Errorf("a segment of 255 bytes: %v", err)
	}
}
