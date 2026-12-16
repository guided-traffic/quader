//go:build integration

package importer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	imp "github.com/guided-traffic/quader/internal/importer"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/test/ansiblestub"
)

// ansibleSource is the counting stub Galaxy behind TLS with the factory that trusts it and reaches the target replica by its name.
type ansibleSource struct {
	stub    *ansiblestub.Server
	root    string
	factory *outbound.Factory
}

func (e *env) startAnsible() *ansibleSource {
	e.t.Helper()
	cert, err := ansiblestub.NewSelfSigned(ansiblestub.LoopbackHosts...)
	if err != nil {
		e.t.Fatal(err)
	}
	stub, err := ansiblestub.New(ansiblestub.Config{})
	if err != nil {
		e.t.Fatal(err)
	}
	run, err := stub.Start("127.0.0.1:0", cert.ServerConfig())
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = run.Close() })
	ca := filepath.Join(e.t.TempDir(), "ansible-ca.pem")
	if err := os.WriteFile(ca, cert.CAPEM, 0o600); err != nil {
		e.t.Fatal(err)
	}
	dial := run.DialOverride()
	dial[targetHost+":80"] = e.rep.Addr("default")
	f := outbound.New(config.Outbound{
		TLS:           config.OutboundTLS{CAFiles: []string{ca}, MinVersion: "1.2"},
		AddressPolicy: config.OutboundAddressPolicy{AllowCIDRs: []string{"127.0.0.1/32"}},
	}, outbound.WithDialOverride(dial))
	if err := f.Err(); err != nil {
		e.t.Fatal(err)
	}
	return &ansibleSource{stub: stub, root: run.APIRoot(), factory: f}
}

func ansibleTarget(repo string) string {
	return "http://" + targetHost + "/api/ansible/it/" + repo + "/"
}

func (e *env) ansibleOptions(a *ansibleSource, token string, names ...string) imp.Options {
	e.t.Helper()
	f, src, dst, err := imp.Build(a.factory, imp.Params{Format: "ansible", From: a.root, To: ansibleTarget(rAnsible), Token: token, ExtraHosts: []string{"*.localhost"}})
	if err != nil {
		e.t.Fatal(err)
	}
	src.Retry, dst.Retry = fast, fast
	return imp.Options{Format: f, Source: src, Target: dst, Names: names, Concurrency: 2, Dir: e.t.TempDir()}
}

func (e *env) ansibleVersions(name string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM ansible_collection_versions v JOIN repositories r ON r.id = v.repo_id WHERE r.key = $1 AND v.name = $2`, rAnsible, name)
}

// ansibleRow is Ansible Galaxy's row of the runner cases: two versions of a collection the stub publishes. The conflict is held by the
// importer's unit test (TestR_ANS_027_AVersionWithOtherContentInTheTargetIsAConflictAndNothingIsWritten).
func (e *env) ansibleRow(a *ansibleSource) importRow {
	return importRow{
		format: "ansible",
		opts:   func(token string, names ...string) imp.Options { return e.ansibleOptions(a, token, names...) },
		name:   func(what string) string { return "imp." + what },
		seed: func(t *testing.T, name string) int {
			t.Helper()
			for _, v := range []string{"1.0.0", "1.1.0"} {
				if err := a.stub.AddVersion(name, v); err != nil {
					t.Fatal(err)
				}
			}
			return 2
		},
		seedOne: func(t *testing.T, name, version string) {
			t.Helper()
			if err := a.stub.AddVersion(name, version); err != nil {
				t.Fatal(err)
			}
		},
		wrongDigest: func(t *testing.T, name string) {
			t.Helper()
			if err := a.stub.SetMode(ansiblestub.Mode{WrongDigest: []string{name}}); err != nil {
				t.Fatal(err)
			}
		},
		stored: e.ansibleVersions,
		// The roles of the source are named, once, and not imported.
		imported: func(t *testing.T, rep *imp.Report, name string) {
			t.Helper()
			var roles bool
			for _, n := range pkgOf(t, rep, name).NotKept {
				roles = roles || strings.Contains(n, "roles of the source")
			}
			if !roles {
				t.Errorf("notKept %v names no roles", pkgOf(t, rep, name).NotKept)
			}
		},
		own: func(t *testing.T) { e.ansibleCases(t, a) },
	}
}

// ansibleCases are the cases of the importer that Ansible Galaxy alone shows: a search of the stub's index with a dry run, and the
// preflight that refuses a repository of another format.
func (e *env) ansibleCases(t *testing.T, a *ansibleSource) {
	t.Run("R-ANS-027 a search copies every collection it finds and the dry run writes nothing", func(t *testing.T) {
		e := e.at(t)
		search := "other."
		o := e.ansibleOptions(a, e.writer)
		o.Search = &search
		o.DryRun = true
		rep, err := imp.Run(context.Background(), o)
		if err != nil || !rep.OK() {
			t.Fatalf("dry run: %v %+v", err, rep.Packages)
		}
		if len(rep.Packages) == 0 || e.ansibleVersions("other.stuff") != 0 {
			t.Fatalf("packages %+v, stored %d", rep.Packages, e.ansibleVersions("other.stuff"))
		}
		for _, v := range pkgOf(t, rep, "other.stuff").Versions {
			if v.Outcome != imp.OutcomeWouldAdd {
				t.Errorf("%s: %+v", v.Version, v)
			}
		}
		o = e.ansibleOptions(a, e.writer)
		o.Search = &search
		if rep, err = imp.Run(context.Background(), o); err != nil || !rep.OK() {
			t.Fatalf("run: %v %+v", err, rep.Packages)
		}
		if e.ansibleVersions("other.stuff") == 0 {
			t.Error("the search copied nothing")
		}
	})
	t.Run("R-ANS-027 the preflight refuses a repository of another format", func(t *testing.T) {
		// The discovery document of an npm repository is not a Galaxy one.
		f, _, dst, err := imp.Build(a.factory, imp.Params{Format: "ansible", From: a.root, To: npmTarget(rNPM), Token: e.writer})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Preflight(context.Background(), dst); err == nil {
			t.Error("an npm repository passed the preflight of the Galaxy import")
		}
	})
}
