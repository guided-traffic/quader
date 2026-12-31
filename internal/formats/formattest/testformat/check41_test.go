package testformat_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// naming is the test format that says which members of a virtual repository an answer came from, spelled by its name: in the merged
// document (document), and on a GET of the route in a header (route, header).
type naming struct {
	testformat.Format
	name          func(formats.RepoRef) string
	document      bool
	route, header string
}

func (n naming) Virtual() formats.VirtualAdapter { return namingMerge{n.Format.Virtual(), n} }

func (n naming) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	rt, ps, err := n.Format.Match(method, escapedPath)
	if err != nil || rt.Name != n.route || method != http.MethodGet {
		return rt, ps, err
	}
	named, handle := *rt, rt.Handler
	named.Handler = func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		members := rq.Repo.Members()
		for i := range members {
			m, err := rq.Member(&members[i])
			if err != nil {
				return err
			}
			w.Header().Add(n.header, n.name(m.RepoRef()))
		}
		return handle(ctx, rq, w)
	}
	return &named, ps, nil
}

// Exposure lets rules name packages, so that the format is served on endpoints with rules as well.
func (naming) Exposure() formats.ExposureAdapter { return byPackage{} }

type byPackage struct{ majorRange }

func (byPackage) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true}
}

type namingMerge struct {
	formats.VirtualAdapter
	n naming
}

func (m namingMerge) Merge(ctx context.Context, rq *formats.Request, p formats.Path, parts []formats.MemberDocument) (formats.MergeResult, error) {
	res, err := m.VirtualAdapter.Merge(ctx, rq, p, parts)
	if err != nil || !m.n.document {
		return res, err
	}
	var doc map[string]any
	if err := json.Unmarshal(res.Doc, &doc); err != nil {
		return res, err
	}
	var from []string
	for _, part := range parts {
		from = append(from, m.n.name(part.Member))
	}
	doc["from"] = from
	res.Doc, err = json.Marshal(doc)
	return res, err
}

// TestR_EP_018_KitCheck41: a virtual repository's answers that name no member, name it by its tag, or name it in Quader-Resolved-From
// (which formats.ServeRoute takes off under rules) pass check 41; a member's key in the merged document, in another header of it or in a
// header of a file fails it, and so does a virtual case without members, as it would hold nothing. Unit, in process, bytes.
func TestR_EP_018_KitCheck41(t *testing.T) {
	check := func(f formats.Format, fx formattest.Fixture) formattest.Result {
		return formattest.EvaluateChecks(f, fx, formattest.CheckMemberNames).Result(formattest.CheckMemberNames)
	}
	key := func(m formats.RepoRef) string { return m.Name.Key }
	tag := func(m formats.RepoRef) string { return formats.MemberTag(m.ID) }
	const doc, file = "tf.doc.get", "tf.tarball.get"
	noMembers := sharedFixture()
	noMembers.Exposure = &formattest.ExposureFixture{Virtual: &formattest.ExposedVirtual{Documents: []string{"left-pad"}}}
	for _, c := range []struct {
		name string
		f    formats.Format
		fx   formattest.Fixture
		want []string // what the failures say; none for a format that passes
		not  string   // what they do not say
	}{
		{"no member named", testformat.New(), sharedFixture(), nil, ""},
		{"tags", naming{Format: testformat.New(), name: tag, document: true, route: file, header: "Tf-Member"}, sharedFixture(), nil, ""},
		{"a key in the merged document", naming{Format: testformat.New(), name: key, document: true}, sharedFixture(), []string{
			"on an endpoint without rules names the member kitmember-0;", "on an endpoint with rules names the member kitmember-1;",
		}, "in the header"},
		{
			"a key in a header of the document",
			naming{Format: testformat.New(), name: key, route: doc, header: "Tf-Member"},
			sharedFixture(),
			[]string{"without rules names the member kitmember-0 in the header Tf-Member", "with rules names the member kitmember-0 in the header Tf-Member"},
			"",
		},
		{
			"a key in a header of a file",
			naming{Format: testformat.New(), name: key, route: file, header: "Tf-Member"},
			sharedFixture(),
			[]string{`content case "tarball" on an endpoint without rules names the member kitmember-0 in the header Tf-Member`},
			"",
		},
		{"the header that names the member", naming{Format: testformat.New(), name: key, route: doc, header: "Quader-Resolved-From"}, sharedFixture(), nil, ""},
		{"a virtual case without members", testformat.New(), noMembers, []string{"has no members"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			res := check(c.f, c.fx)
			got := strings.Join(res.Failures, "\n")
			if len(c.want) == 0 && !res.Passed() || res.Skipped != "" {
				t.Fatalf("%+v, want it judged and passed", res)
			}
			if i := slices.IndexFunc(c.want, func(w string) bool { return !strings.Contains(got, w) }); i >= 0 {
				t.Errorf("no failure says %q:\n%s", c.want[i], got)
			}
			if c.not != "" && strings.Contains(got, c.not) {
				t.Errorf("a failure says %q:\n%s", c.not, got)
			}
		})
	}
}
