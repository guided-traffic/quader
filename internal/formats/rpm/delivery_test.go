package rpm

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// registered registers the format once, as the product does: the decision of a file reads its capabilities there.
var registered = sync.OnceFunc(func() { formats.Register(New()) })

// TestR_RPM_016_AListedPackageIsDecidedByItsRowBeforeTheFetch: the delivery rules of a remote hold a package file against the name and the
// <EVR>, epoch included, of the parsed row of its path, under a version's rule, a package's and a range; the upstream is not asked for a
// file they refuse (R-CUR-003, R-CUR-026). Unit, milliseconds, two packages of a few hundred bytes.
func TestR_RPM_016_AListedPackageIsDecidedByItsRowBeforeTheFetch(t *testing.T) {
	usual, other := newRemotePkg("tool", "2.0", "1.el10", "x86_64"), newRemotePkg("tool", "2.0", "1.el10", "x86_64")
	usual.evr, other.evr = "1:2.0-1.el10", "1:2.0-1.el10"
	other.href = "Packages/extra-1.0-1.el10.x86_64.rpm"
	rule := func(mode rc.Mode, r rules.Rule) *formattest.DeliveryRules {
		return &formattest.DeliveryRules{Mode: mode, Rules: []rules.Rule{r}}
	}
	version := func(v string, e rc.Effect) rules.Rule {
		return rules.Rule{Kind: rc.KindVersion, Name: "tool", Version: v, Effect: e}
	}
	upTo := rules.Rule{Kind: rc.KindPackage, Name: "tool", Effect: rc.Allow, Range: rc.Range{To: "3.0-1.el10", ToInclusive: true}}
	for _, c := range []struct {
		name  string
		rules *formattest.DeliveryRules
		want  int
	}{
		{"a block of the version", rule(rc.AllExceptBlocked, version("1:2.0-1.el10", rc.Block)), http.StatusForbidden},
		{"a block of another epoch", rule(rc.AllExceptBlocked, version("2:2.0-1.el10", rc.Block)), http.StatusOK},
		{"a block of the package", rule(rc.AllExceptBlocked, rules.Rule{Kind: rc.KindPackage, Name: "tool", Effect: rc.Block}), http.StatusForbidden},
		{"a block of another package", rule(rc.AllExceptBlocked, rules.Rule{Kind: rc.KindPackage, Name: "extra", Effect: rc.Block}), http.StatusOK},
		{"an allow of the version", rule(rc.OnlyAllowed, version("1:2.0-1.el10", rc.Allow)), http.StatusOK},
		{"an allow of another epoch", rule(rc.OnlyAllowed, version("2.0-1.el10", rc.Allow)), http.StatusForbidden},
		{"a range the epoch lies above", rule(rc.OnlyAllowed, upTo), http.StatusForbidden},
	} {
		t.Run("R-RPM-016 "+c.name, func(t *testing.T) {
			for _, p := range []remotePkg{usual, other} {
				m := &formattest.MemRemote{Artifacts: map[string][]byte{p.path(): p.body}}
				o := hostOptions()
				o.Class, o.RemoteURL, o.Remote, o.Delivery = formats.Remote, remoteUpstream, m, c.rules
				h := formattest.NewHost(New(), o)
				listed(h, p)
				resp, err := h.Serve(context.Background(), http.MethodGet, p.path(), nil, false)
				if err != nil {
					t.Fatal(err)
				}
				if resp.Code != c.want || c.want != http.StatusOK && len(m.Asked()) != 0 {
					t.Errorf("%s: %d after %d upstream requests, want %d", p.href, resp.Code, len(m.Asked()), c.want)
				}
			}
		})
	}
}

// TestR_RPM_016_AnUnlistedPackageIsDecidedByWhatItsFileSays: a package file no parsed row lists is refused before the fetch only where
// the rules refuse the package its name says whole. Every other waits for its header: the core holds its fill, and the stored file is
// decided by the version its fill took from there; one whose header does not read is a 404 (R-CUR-003, Q-RPM-85330). Unit, microseconds,
// no bytes.
func TestR_RPM_016_AnUnlistedPackageIsDecidedByWhatItsFileSays(t *testing.T) {
	registered()
	p := newRemotePkg("tool", "2.0", "1.el10", "x86_64")
	version := &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindVersion, Name: "tool", Version: "1:2.0-1.el10", Effect: rc.Block}}}
	whole := &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "tool", Effect: rc.Block}}}
	only := &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "tool", Effect: rc.Allow}}}
	key := New().ServeFactsKey(formats.RepoRef{Class: formats.Remote}, formats.Path{Path: p.path()})
	none := formats.ServeFacts{Key: key}
	header := func(v string) formats.ServeFacts {
		return formats.ServeFacts{Key: key, RPMRemote: formats.ServeRPMRemoteFacts{Package: "tool", Version: v}}
	}
	const delivered, refused, unknown = "delivered", "refused", "unknown"
	for _, c := range []struct {
		name  string
		rules *formattest.DeliveryRules
		facts formats.ServeFacts
		final bool
		want  string
	}{
		{"before the rows were read", whole, formats.ServeFacts{}, false, delivered},
		{"its package is blocked whole", whole, none, true, refused},
		{"a version of its package is blocked", version, none, true, unknown},
		{"its package is allowed", only, none, true, unknown},
		{"the facts of another lookup", version, formats.ServeFacts{}, true, unknown},
		{"stored, of the blocked version", version, header("1:2.0-1.el10"), true, refused},
		{"stored, of another version", version, header("2.0-1.el10"), true, delivered},
	} {
		t.Run("R-RPM-016 "+c.name, func(t *testing.T) {
			o := hostOptions()
			o.Class, o.RemoteURL, o.Remote, o.Delivery = formats.Remote, remoteUpstream, &formattest.MemRemote{}, c.rules
			h := formattest.NewHost(New(), o)
			rq, err := h.NewRequest(context.Background(), http.MethodGet, p.path(), nil)
			if err != nil {
				t.Fatal(err)
			}
			err = formats.UndeliveredFile(rq, rq.Path, h.Format().Classify(rq.Path), c.facts, c.final, rules.KindArtifact)
			got := delivered
			switch {
			case errs.IsRuleRefusal(err):
				got = refused
			case rules.IsPackageUnknown(err):
				got = unknown
			case err != nil:
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("%s, want %s: %v", got, c.want, err)
			}
		})
	}
}

// TestR_CUR_004_ARefusedRPMPackageAnswersTheSameStoredOrNot: a caller who may not fill the cache is refused a file the remote does not hold
// by the row that lists it, as the stored one is (Q-REPO-2271); one the rules deliver is a miss, and a caller who may fill is answered by the
// fill. Unit, microseconds, one row.
func TestR_CUR_004_ARefusedRPMPackageAnswersTheSameStoredOrNot(t *testing.T) {
	registered()
	p := newRemotePkg("tool", "2.0", "1.el10", "x86_64")
	p.evr = "1:2.0-1.el10"
	for _, c := range []struct {
		name, blocked string
		mayFill, want bool
	}{
		{"the blocked version", p.evr, false, true},
		{"another version is blocked", "2.0-1.el10", false, false},
		{"a caller who may fill", p.evr, true, false},
	} {
		t.Run("R-RPM-016 "+c.name, func(t *testing.T) {
			o := hostOptions()
			o.Class, o.RemoteURL, o.Remote = formats.Remote, remoteUpstream, &formattest.MemRemote{MayNotFill: !c.mayFill}
			o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindVersion, Name: "tool", Version: c.blocked, Effect: rc.Block}}}
			h := formattest.NewHost(New(), o)
			listed(h, p)
			rq, err := h.NewRequest(context.Background(), http.MethodGet, p.path(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := formats.UndeliveredUnstored(context.Background(), rq, rq.Path, h.Format().Classify(rq.Path)); errs.IsRuleRefusal(err) != c.want || err != nil && !c.want {
				t.Errorf("%v, want refused %v", err, c.want)
			}
		})
	}
}
