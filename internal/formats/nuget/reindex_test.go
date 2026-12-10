package nuget

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// TestR_NUGET_025_TheReparseRewritesWhatTheReaderReadsDifferently (Q-NUGET-182): a stored package is read as a push reads it, and the
// re-parse names exactly the columns its row holds differently. A row written by the same reader differs in nothing, however
// PostgreSQL orders its jsonb and whatever deprecation it carries; a row an older reader wrote differs in what that reader got wrong; a
// package that reads as another version, or that the reader refuses, is refused and left alone.
func TestR_NUGET_025_TheReparseRewritesWhatTheReaderReadsDifferently(t *testing.T) {
	reader := StoredPackages(defaultReplica().cfg)
	read := func(t *testing.T, pkg []byte) (rows.PackageFacts, error) {
		t.Helper()
		return reader.ReadPackage(context.Background(), bytes.NewReader(pkg), int64(len(pkg)))
	}
	pkg := buildNupkg(t, "Acme.Widgets", "1.0.0", withDescription("Widgets"), withDep("Acme.Core", "[1.0.0-beta.1, )"))
	facts, err := read(t, pkg)
	if err != nil {
		t.Fatal(err)
	}
	if !facts.IsSemver2 || facts.DeclaredID != "Acme.Widgets" || facts.LowerVersion != "1.0.0" {
		t.Fatalf("facts = %+v, want a SemVer 2.0.0 package Acme.Widgets 1.0.0 (its dependency range has a dotted pre-release)", facts)
	}
	// stored is the row the same reader wrote, as PostgreSQL gives it back: the keys of its jsonb in another order and a deprecation the
	// .nuspec does not hold.
	stored := func(edit func(*rows.StoredVersion, map[string]any)) rows.StoredVersion {
		var m map[string]any
		if err := json.Unmarshal(facts.Metadata, &m); err != nil {
			t.Fatal(err)
		}
		m["deprecation"] = map[string]any{"reasons": []string{"Legacy"}}
		s := rows.StoredVersion{
			LowerID: facts.LowerID, LowerVersion: facts.LowerVersion, DeclaredID: facts.DeclaredID, OriginalVersion: facts.OriginalVersion,
			SortKey: facts.SortKey, IsPrerelease: facts.IsPrerelease, IsSemver2: facts.IsSemver2, PackageTypes: facts.PackageTypes,
		}
		if edit != nil {
			edit(&s, m)
		}
		raw, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		s.Metadata = raw
		return s
	}
	for _, c := range []struct {
		name string
		edit func(*rows.StoredVersion, map[string]any)
		want []string
	}{
		{"a row of the same reader", nil, nil},
		{"a row whose reader dropped the dependency groups", func(_ *rows.StoredVersion, m map[string]any) { delete(m, "dependencyGroups") }, []string{"metadata"}},
		{"a row whose reader read the description short", func(_ *rows.StoredVersion, m map[string]any) { m["description"] = "Widg" }, []string{"metadata"}},
		{"a row whose reader classified the ranges wrong", func(s *rows.StoredVersion, _ map[string]any) { s.IsSemver2 = false }, []string{"is_semver2"}},
		{"a row with the casing of another push", func(s *rows.StoredVersion, _ map[string]any) { s.DeclaredID = "acme.widgets" }, []string{"declared_id"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, changed, err := rows.Reparse(stored(c.edit), facts)
			if err != nil {
				t.Fatal(err)
			}
			if changed != (len(c.want) > 0) || !slices.Equal(w.Changed, c.want) {
				t.Fatalf("changed %v %q, want %q", changed, w.Changed, c.want)
			}
		})
	}
	t.Run("a package that reads as another version is refused", func(t *testing.T) {
		other, err := read(t, buildNupkg(t, "Acme.Widgets", "1.0.1"))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := rows.Reparse(stored(nil), other); !errors.Is(err, rows.ErrRefused) {
			t.Fatalf("err = %v, want ErrRefused", err)
		}
	})
	t.Run("a package the reader refuses today is refused", func(t *testing.T) {
		if _, err := read(t, buildNupkg(t, "Acme.Widgets", "1.0.0", withType("SymbolsPackage"))); !errors.Is(err, rows.ErrRefused) {
			t.Fatalf("err = %v, want ErrRefused", err)
		}
	})
}
