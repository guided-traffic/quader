package app

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	godata "github.com/guided-traffic/quader/internal/formatdata/go"
	hfdata "github.com/guided-traffic/quader/internal/formatdata/huggingface"
	vsxdata "github.com/guided-traffic/quader/internal/formatdata/vsx"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	"github.com/guided-traffic/quader/internal/vuln/report"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

type noEpochs struct{}

func (noEpochs) Applied(string) int64 { return 0 }

// budgetedCaches registers every cache of a replica that is bounded in bytes, as the replica's own constructors do. The two of the proxy
// engine and the one of the virtual engine, whose bounds are settings, are registered by their names.
func budgetedCaches(t *testing.T, c *config.Config) *cache.Registry {
	t.Helper()
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db := &postgres.DB{}
	must(hfdata.New(db, reg, nil))
	must(vsxdata.New(vsxdata.Options{DB: db, Caches: reg}))
	must(godata.New(godata.Options{DB: db, Caches: reg}))
	must(store.NewPages(reg, nil, noEpochs{}))
	must(report.New(report.Options{Store: &store.API{}, Repositories: &repository.SnapshotReader{}, Caches: reg, Epochs: noEpochs{}}))
	appFor(t, "web").markupWork(reg)
	must(formathost.NewRenditionCache(reg, int64(c.Cache.RenditionBytes)))
	must(formathost.NewReadingCache(reg, int64(c.Cache.ReadingBytes)))
	for name, bytes := range map[string]config.ByteSize{
		proxy.CacheMetadataBytes: c.Proxy.MetadataCacheBytes, proxy.CacheQueryResults: c.Proxy.QueryCacheBytes, virtual.CacheMerged: c.Proxy.MergedMetadataCacheBytes,
	} {
		cache.Register(reg, name, cache.Options[string, []byte]{MaxBytes: int64(bytes), Weigh: func(string, []byte) int64 { return 1 }, SafetyTTL: 1})
	}
	return reg
}

// TestR_HA_036_EveryCacheBoundedInBytesIsInTheBudget: the budgets of the start's check are the bounds of the registered caches, and the
// chart's check counts the ones without a setting as well. Where it fails for a new cache: the cache joins budgetedCaches, and
// $fixedCaches of _validate_roles.tpl and the pages that name the sum follow.
func TestR_HA_036_EveryCacheBoundedInBytesIsInTheBudget(t *testing.T) {
	stats := budgetedCaches(t, loadCfg(t, "web", baseEnv(t, nil)).Config).Stats()
	total, fixed := cacheBudgets(stats)
	if total != 1115684864 || fixed != 301989888 { // 776 MiB of the settings and 288 MiB
		t.Errorf("the default budgets are %d bytes, %d of them without a setting; want 1064 MiB and 288 MiB", total, fixed)
	}
	template, err := os.ReadFile("../../deploy/helm/quader/templates/_validate_roles.tpl")
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("{{- $fixedCaches := %d -}}", fixed); !strings.Contains(string(template), want) {
		t.Errorf("_validate_roles.tpl lacks %q", want)
	}

	bounded := 0
	for _, s := range stats {
		if s.MaxBytes > 0 {
			bounded++
		}
	}
	if places := boundedInBytes(t); len(places) != bounded {
		t.Errorf("%d caches are bounded in bytes, %d of them are in the budget; the places: %s", len(places), bounded, strings.Join(places, ", "))
	}
}

// boundedInBytes is the places of the module that register a cache with a bound in bytes, read from the source.
func boundedInBytes(t *testing.T) []string {
	t.Helper()
	var places []string
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path) //nolint:gosec // G304: a source file of the module
		if err != nil || !strings.Contains(string(src), "cache.Options[") {
			return err
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, src, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if ix, ok := lit.Type.(*ast.IndexListExpr); !ok || !isCacheOptions(ix.X) {
				return true
			}
			if slices.ContainsFunc(lit.Elts, func(e ast.Expr) bool {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					return false
				}
				key, ok := kv.Key.(*ast.Ident)
				return ok && key.Name == "MaxBytes"
			}) {
				places = append(places, set.Position(lit.Pos()).String())
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return places
}

func isCacheOptions(x ast.Expr) bool {
	sel, ok := x.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "cache" && sel.Sel.Name == "Options"
}
