package rubygems

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/marshal"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// darwin20 is a gem whose platform ends in a number, which a version could be: its file name has one reading (R-GEMS-002).
var darwin20 = gemtest.Spec{Name: "sorbet-static", Version: "0.5.1", Platform: "universal-darwin-20"}

// misread is a gem whose own full name reads as another gem's: foo 1.0 on the platform universal-darwin-20.
var misread = gemtest.Spec{Name: "foo-1.0-universal-darwin", Version: "20"}

// TestR_GEMS_002_TheCoreReadsAFileAsItsGem: the gem and the version of a file whose platform ends in a number are the ones its gem has,
// in what the core decides on (Classify) and in what the route names.
func TestR_GEMS_002_TheCoreReadsAFileAsItsGem(t *testing.T) {
	f := New()
	p := gemtest.Path(darwin20)
	rz := "quick/Marshal.4.8/" + gemtest.Full(darwin20) + ".gemspec.rz"
	for _, path := range []string{p, rz, p + attestationsSuffix} {
		if got := f.Classify(formats.Path{Path: path}); got.Package != darwin20.Name || got.Version != darwin20.Version {
			t.Errorf("%s is of the gem %q, version %q", path, got.Package, got.Version)
		}
	}
	for _, path := range []string{p, rz} {
		if _, params, err := f.Match(http.MethodGet, "/"+path); err != nil || params.Get(paramName) != darwin20.Name {
			t.Errorf("%s matches %v, %v", path, params, err)
		}
	}
}

// TestR_GEMS_002_ARuleOnAGemHoldsForEveryPlatformsFile: a delivery rule that blocks a gem refuses its file for a platform that ends in a
// number on the first fetch, before the remote holds anything of the gem, and the upstream is not asked for the file.
func TestR_GEMS_002_ARuleOnAGemHoldsForEveryPlatformsFile(t *testing.T) {
	p := gemtest.Path(darwin20)
	up := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{p: gemtest.Gem(darwin20)}, NegativeMisses: true}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: darwin20.Name, Effect: rc.Block}}}
	h := formattest.NewHost(New(), o)
	r, err := send(h, http.MethodGet, p, nil)
	if err != nil || r.Code == http.StatusOK {
		t.Fatalf("a blocked gem's file: %d %v", r.Code, err)
	}
	if asked := up.Asked(); slices.Contains(asked, "artifact "+p) {
		t.Errorf("the upstream was asked %v", asked)
	}
}

// TestR_GEMS_003_AGemWhoseFileReadsAsAnotherIsRefused: a gem whose full name reads as another gem's is stored on no way in: a push and a
// deploy answer 422 naming how the file reads, the inspection 422 content_refused, a remote's fill 502 before a row is written.
func TestR_GEMS_003_AGemWhoseFileReadsAsAnotherIsRefused(t *testing.T) {
	ctx, gem, p := context.Background(), gemtest.Gem(misread), gemtest.Path(misread)
	h := formattest.NewHost(New(), hostOptions())
	r, err := send(h, http.MethodPost, pathPush, gem, octets)
	if err != nil || r.Code != http.StatusUnprocessableEntity || !strings.Contains(r.Body.String(), "universal-darwin-20") {
		t.Errorf("push: %d %v, %v", r.Code, r.Body, err)
	}
	rq, err := h.NewRequest(ctx, http.MethodGet, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	rq.Body, rq.ContentLength = io.NopCloser(bytes.NewReader(gem)), int64(len(gem))
	if _, err := New().RawDeploy(ctx, rq, formats.Digests{}); codeOf(err) != errs.CodeRubyGemsInvalidName {
		t.Errorf("deploy: %v", err)
	}
	if files, _ := h.FormatData(ID).(*twin).Files(ctx, nil, h.Ref().ID, misread.Name); len(files) != 0 {
		t.Errorf("stored %+v", files)
	}
	in := formats.InspectInput{Path: formats.Path{Path: p}, Body: formattest.Spool(gem), Limits: untrusted.DefaultLimits()}
	if _, err := New().Inspect(ctx, in); codeOf(err) != errs.CodeContentRefused {
		t.Errorf("inspect: %v", err)
	}
	a := remoteAdapter{f: New()}
	if ins, err := a.InspectFill(ctx, h.FillContext(), formats.Path{Path: p}, formattest.Spool(gem)); codeOf(err) != errs.CodeUpstreamPackageMismatch {
		t.Errorf("fill: %+v %v", ins, err)
	} else if _, refused := errs.RefusalOf(err); refused {
		t.Errorf("fill: another gem is read as a refusal of Quader's reader (R-CUR-034): %v", err)
	}
}

// TestR_GEMS_006_ASpecsFileNamesTheServedFile: a gem built for a platform RubyGems writes otherwise since (i686-linux) is listed under the
// platform its file is served at, so the .rz a client asks from the tuple answers.
func TestR_GEMS_006_ASpecsFileNamesTheServedFile(t *testing.T) {
	s := gemtest.Spec{Name: "legacy", Version: "1.0", Platform: "i686-linux"}
	h := formattest.NewHost(New(), hostOptions())
	if err := pushed(s)(h); err != nil {
		t.Fatal(err)
	}
	want := marshal.Tuple{Name: "legacy", Version: gemver.MustParse("1.0"), Platform: "x86-linux"}
	if got := served(t, h, fileSpecs); !bytes.Equal(got, marshal.SpecsGz([]marshal.Tuple{want})) {
		t.Errorf("%s does not list %+v", fileSpecs, want)
	}
	served(t, h, names.SpecPath(names.Full(want)))
	served(t, h, names.GemPath(names.Full(want)))
	if info := string(served(t, h, "info/legacy")); !strings.HasPrefix(info, index.Separator+"\n1.0-x86-linux ") {
		t.Errorf("info %q", info)
	}
}
