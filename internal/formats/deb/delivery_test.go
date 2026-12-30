package deb

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_DEB_036_ARefusedPackageFileOfARemoteAnswers403: the .deb of a version the remote's rules refuse answers 403
// not_allowed_in_repository with Cache-Control: no-store as a problem (apt shows the status line), and another version's file is served
// (R-DEB-036, R-CUR-004). The remote's indexes are its upstream's signed bytes, which no rule changes (Q-CUR-9).
func TestR_DEB_036_ARefusedPackageFileOfARemoteAnswers403(t *testing.T) {
	kept, refused := "pool/main/h/hello/hello_1.0_amd64.deb", "pool/main/h/hello/hello_2.0_amd64.deb"
	m := &formattest.MemRemote{Artifacts: map[string][]byte{kept: []byte("deb 1"), refused: []byte("deb 2")}}
	tw := newTwin()
	tw.listed(rows.Entry{Package: "hello", Version: "1.0", Architecture: "amd64", Path: kept})
	tw.listed(rows.Entry{Package: "hello", Version: "2.0", Architecture: "amd64", Path: refused})
	h := formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Remote, Data: twinPort{twinStore: tw}, Resolver: noShadow{}, Remote: m,
		Delivery: &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindVersion, Name: "hello", Version: "2.0", Effect: rc.Block}}},
	})
	resp, err := h.Serve(context.Background(), http.MethodGet, kept, nil, false)
	if err != nil || resp.Code != http.StatusOK {
		t.Fatalf("the delivered version: %v %d %s", err, resp.Code, resp.Body.String())
	}
	resp, err = h.Serve(context.Background(), http.MethodGet, refused, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	var body struct{ Code string }
	_ = json.Unmarshal(resp.Body.Bytes(), &body)
	if resp.Code != http.StatusForbidden || body.Code != "not_allowed_in_repository" || resp.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("the refused version: %d %q %s, want 403 not_allowed_in_repository with no-store", resp.Code, resp.Header().Get("Cache-Control"), resp.Body.String())
	}
}

// TestR_DEB_036_TheMergeLeavesOutWhatARemoteMembersRulesRefuse: a paragraph of a remote member whose binary package and version its
// rules refuse is not in the merged Packages, and a later member that holds the same version still supplies it (R-DEB-036, Q-CUR-9).
func TestR_DEB_036_TheMergeLeavesOutWhatARemoteMembersRulesRefuse(t *testing.T) {
	para := func(ver string) string {
		return "Package: hello\nVersion: " + ver + "\nArchitecture: amd64\nFilename: pool/main/h/hello/hello_" + ver + "_amd64.deb\nSize: 1\nSHA256: " +
			strings.Repeat("a", 64) + "\n"
	}
	curated := repository.Repository{ID: "2", Name: qname.Repo{Project: "it", Key: "curated"}, Class: repository.Remote, Format: string(ID)}
	curated, err := repository.WithRules(curated, rc.AllExceptBlocked,
		[]rules.Rule{{Kind: rc.KindVersion, Name: "hello", Version: "2.0", Effect: rc.Block}}, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	plain := repository.Repository{ID: "3", Name: qname.Repo{Project: "it", Key: "plain"}, Class: repository.Remote, Format: string(ID)}
	virt := repository.Assemble(repository.Repository{ID: "1", Name: qname.Repo{Project: "it", Key: "virt"}, Class: repository.Virtual, Format: string(ID)},
		[]repository.Repository{curated, plain}, nil, 60)
	rq := &formats.Request{Repo: &virt}
	part := func(r repository.Repository, pos int, doc string) formats.MemberDocument {
		return formats.MemberDocument{Member: formats.RepoRef{ID: r.NumericID(), Name: r.Name, Class: formats.Remote}, Tier: formats.TierRemote, Position: pos, Doc: []byte(doc)}
	}

	out, err := virtualAdapter{}.Merge(context.Background(), rq, formats.Path{}, []formats.MemberDocument{part(curated, 0, para("1.0")+"\n"+para("2.0"))})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out.Doc); !strings.Contains(s, "Version: 1.0") || strings.Contains(s, "Version: 2.0") {
		t.Fatalf("the merge of the curated member alone:\n%s", s)
	}
	out, err = virtualAdapter{}.Merge(context.Background(), rq, formats.Path{}, []formats.MemberDocument{
		part(curated, 0, para("1.0")+"\n"+para("2.0")), part(plain, 1, para("2.0")),
	})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out.Doc); !strings.Contains(s, "members/"+formats.MemberTag(3)+"/pool/main/h/hello/hello_2.0_amd64.deb") {
		t.Fatalf("2.0 is not supplied by the member that delivers it:\n%s", s)
	}
}

// TestR_DEB_036_APoolFileIsDecidedByTheVersionItsIndexListsWithTheEpoch: a pool file's name has no epoch (`hello_2.0_amd64.deb` is the
// file of `1:2.0`), and the rules, the catalogue and the index rows hold the version with it. The remote decides the file by the version
// its parsed index lists: a block of 1:2.0 refuses that file, a range up to 1:2.0 refuses the file of 1:5.0, an allow of 1:2.0 delivers
// its file in onlyAllowed. A file no parsed index lists is refused with a 404 while the package's decision depends on its version, and
// served by the package's decision while it does not (R-DEB-036, R-CUR-003, R-CUR-026).
func TestR_DEB_036_APoolFileIsDecidedByTheVersionItsIndexListsWithTheEpoch(t *testing.T) {
	const (
		two     = "pool/main/h/hello/hello_2.0_amd64.deb"
		five    = "pool/main/h/hello/hello_5.0_amd64.deb"
		unknown = "pool/main/h/hello/hello_3.0_amd64.deb"
		world   = "pool/main/w/world/world_1.0_amd64.deb"
	)
	get := func(t *testing.T, d *formattest.DeliveryRules, path string) *formattest.Response {
		t.Helper()
		tw := newTwin()
		tw.listed(rows.Entry{Package: "hello", Version: "1:2.0", Architecture: "amd64", Path: two})
		tw.listed(rows.Entry{Package: "hello", Version: "1:5.0", Architecture: "amd64", Path: five})
		m := &formattest.MemRemote{Artifacts: map[string][]byte{two: []byte("2"), five: []byte("5"), unknown: []byte("3"), world: []byte("w")}}
		h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: twinPort{twinStore: tw}, Resolver: noShadow{}, Remote: m, Delivery: d})
		resp, err := h.Serve(context.Background(), http.MethodGet, path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	block := &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindVersion, Name: "hello", Version: "1:2.0", Effect: rc.Block}}}
	upTo := &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "hello", Effect: rc.Allow, Range: rc.Range{To: "1:2.0", ToInclusive: true}}}}
	allow := &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{
		{Kind: rc.KindVersion, Name: "hello", Version: "1:2.0", Effect: rc.Allow}, {Kind: rc.KindPackage, Name: "world", Effect: rc.Allow},
	}}
	for _, tc := range []struct {
		name  string
		rules *formattest.DeliveryRules
		path  string
		want  int
	}{
		{"a block of 1:2.0 refuses its file", block, two, http.StatusForbidden},
		{"a block of 1:2.0 serves the file of 1:5.0", block, five, http.StatusOK},
		{"a range up to 1:2.0 refuses the file of 1:5.0", upTo, five, http.StatusForbidden},
		{"a range up to 1:2.0 serves the file of 1:2.0", upTo, two, http.StatusOK},
		{"an allow of 1:2.0 serves its file in onlyAllowed", allow, two, http.StatusOK},
		{"an allow of 1:2.0 refuses the file of 1:5.0 in onlyAllowed", allow, five, http.StatusForbidden},
		{"a file no index lists, of a package decided by version", block, unknown, http.StatusNotFound},
		{"a file no index lists, of a package decided whole", allow, world, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := get(t, tc.rules, tc.path)
			if resp.Code != tc.want || (tc.want != http.StatusOK && resp.Header().Get("Cache-Control") != "no-store") {
				t.Errorf("%s: %d %q %s, want %d", tc.path, resp.Code, resp.Header().Get("Cache-Control"), resp.Body.String(), tc.want)
			}
		})
	}
}

// TestR_DEB_036_ASpellingThatDiffersByCaseAloneIsHeldToTheSameRules: an upstream that ignores case answers hello_1.0_amd64.DEB with the
// file of hello 1.0. The remote decides such a name as the package's, reads its control data at the fill as any package file's, and
// leaves the files of a source package, whose names have another form, to no rule, as `apt-get source` needs them (R-DEB-003, R-DEB-036).
func TestR_DEB_036_ASpellingThatDiffersByCaseAloneIsHeldToTheSameRules(t *testing.T) {
	const (
		dir    = "pool/main/h/hello/"
		source = dir + "hello_1.0.orig.tar.xz"
	)
	spellings := []string{dir + "hello_1.0_amd64.DEB", dir + "hello_1.0_AMD64.deb", dir + "hello_1.0_amd64.uDeb"}
	block := &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "hello", Effect: rc.Block}}}
	version := &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindVersion, Name: "hello", Version: "1:1.0", Effect: rc.Block}}}
	only := &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "world", Effect: rc.Allow}}}
	get := func(d *formattest.DeliveryRules, path string) int {
		t.Helper()
		m := &formattest.MemRemote{Artifacts: map[string][]byte{path: []byte("x")}}
		h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: twinPort{twinStore: newTwin()}, Resolver: noShadow{}, Remote: m, Delivery: d})
		resp, err := h.Serve(context.Background(), http.MethodGet, path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return resp.Code
	}
	for _, p := range spellings {
		if b, v, o := get(block, p), get(version, p), get(only, p); b != http.StatusForbidden || v != http.StatusNotFound || o != http.StatusForbidden {
			t.Errorf("%s: %d under a block, %d under a version's block, %d in onlyAllowed; want 403, 404, 403", p, b, v, o)
		}
		if !(remoteAdapter{}).InspectsFill(formats.Path{Path: p}) {
			t.Errorf("%s: its control data is not read at the fill", p)
		}
		if _, ok := fileScopeOf(1, p); !ok {
			t.Errorf("%s names no index that could list it", p)
		}
	}
	if code := get(only, source); code != http.StatusOK {
		t.Errorf("a source package's file in onlyAllowed: %d, want 200", code)
	}
}

// TestR_DEB_036_AFileOfAnotherNameIsDecidedByThePackageItsIndexLists: a package file whose name is not
// <package>_<version>_<architecture>.deb is decided by the package and the version its index row names, under a block, a version's block
// and in onlyAllowed. One no index lists is refused in onlyAllowed, and a source package's file is decided by no rule (R-DEB-036,
// Q-DEB-17210).
func TestR_DEB_036_AFileOfAnotherNameIsDecidedByThePackageItsIndexLists(t *testing.T) {
	const (
		listed   = "pool/main/h/hello/hello-1.0-amd64.deb"
		flat     = "binary/hello.deb"
		unlisted = "pool/main/h/hello/hello-0.9-amd64.deb"
		source   = "pool/main/h/hello/hello-1.0.tar.xz"
	)
	rule := func(kind rc.RuleKind, name, version string, effect rc.Effect) rules.Rule {
		return rules.Rule{Kind: kind, Name: name, Version: version, Effect: effect}
	}
	except := func(r rules.Rule) *formattest.DeliveryRules {
		return &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{r}}
	}
	only := func(r rules.Rule) *formattest.DeliveryRules {
		return &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{r}}
	}
	block, blockVersion := except(rule(rc.KindPackage, "hello", "", rc.Block)), except(rule(rc.KindVersion, "hello", "1:1.0", rc.Block))
	allow, allowOther := only(rule(rc.KindPackage, "hello", "", rc.Allow)), only(rule(rc.KindPackage, "world", "", rc.Allow))
	for _, tc := range []struct {
		name  string
		rules *formattest.DeliveryRules
		path  string
		want  int
	}{
		{"a block of the package", block, listed, http.StatusForbidden},
		{"a block of the package, flat", block, flat, http.StatusForbidden},
		{"a block of the version", blockVersion, listed, http.StatusForbidden},
		{"a block of another version", except(rule(rc.KindVersion, "hello", "1:2.0", rc.Block)), listed, http.StatusOK},
		{"the package is allowed", allow, listed, http.StatusOK},
		{"another package is allowed", allowOther, listed, http.StatusForbidden},
		{"no index lists it, onlyAllowed", allow, unlisted, http.StatusForbidden},
		{"a source package's file, onlyAllowed", allowOther, source, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tw := newTwin()
			tw.listed(rows.Entry{Package: "hello", Version: "1:1.0", Architecture: "amd64", Path: listed})
			tw.listed(rows.Entry{Package: "hello", Version: "1:1.0", Architecture: "all", Path: flat})
			tw.listed(rows.Entry{Package: "hello", Version: "1:1.0", Architecture: "source", Path: source})
			m := &formattest.MemRemote{Artifacts: map[string][]byte{listed: []byte("1"), flat: []byte("f"), unlisted: []byte("0"), source: []byte("s")}}
			h := formattest.NewHost(New(), formattest.HostOptions{
				Class: formats.Remote, Data: twinPort{twinStore: tw}, Resolver: noShadow{}, Remote: m, Delivery: tc.rules,
			})
			resp, err := h.Serve(context.Background(), http.MethodGet, tc.path, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			if resp.Code != tc.want || (tc.want != http.StatusOK && resp.Header().Get("Cache-Control") != "no-store") {
				t.Errorf("%s: %d %q %s, want %d", tc.path, resp.Code, resp.Header().Get("Cache-Control"), resp.Body.String(), tc.want)
			}
		})
	}
}
