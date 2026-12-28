package cran

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// factOf is the value of a verdict's fact, "" where it has none.
func factOf(v formats.ProbeVerdict, name string) string {
	for _, f := range v.Facts {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// TestR_CRAN_019_TheHintsNameAMistypedAddress: the connection test's answer of a web page, with 200 or 404, says the address is no R
// repository; a 404 or 410 of both index files names the root the probe asked below; an index gives no hint, and neither does a refusal
// or a server's failure (R-CRAN-019, Q-CRAN-24). Microseconds; bodies of a few hundred bytes.
func TestR_CRAN_019_TheHintsNameAMistypedAddress(t *testing.T) {
	const root = "https://cloud.r-project.org/bin/"
	addr := root + dirSources + "/" + FilePackages
	page := []byte(`<!DOCTYPE html><html><head><title>CRAN</title></head><body><a href="/web/packages/">Packages</a></body></html>`)
	s := crantest.Source(kitPackage, kitKept)
	index := crantest.Index(crantest.Entry(s, crantest.Build(s), ""))
	for _, c := range []struct {
		name   string
		a      formats.ProbeAnswer
		code   string
		naming string
	}{
		{"a page with 200", formats.ProbeAnswer{Address: addr, Status: http.StatusOK, ContentType: "text/html", Body: page}, HintWebPage, addr},
		{"a page with 404", formats.ProbeAnswer{Address: addr, Status: http.StatusNotFound, Body: page}, HintWebPage, addr},
		{"404 of both files", formats.ProbeAnswer{Address: addr, Status: http.StatusNotFound, Body: []byte("Not Found")}, HintNoIndex, root},
		{"410", formats.ProbeAnswer{Address: addr, Status: http.StatusGone}, HintNoIndex, root},
		{"an index", formats.ProbeAnswer{Address: addr, Status: http.StatusOK, ContentType: "text/plain", Body: index}, "", ""},
		{"a refusal", formats.ProbeAnswer{Address: addr, Status: http.StatusForbidden, ContentType: "text/html", Body: page}, "", ""},
		{"a failure", formats.ProbeAnswer{Address: addr, Status: http.StatusBadGateway}, "", ""},
	} {
		h, ok := remoteAdapter{}.ProbeHint(c.a)
		if h.Code != c.code || ok != (c.code != "") {
			t.Errorf("%s: hint %q (%v), want %q", c.name, h.Code, ok, c.code)
			continue
		}
		if ok && !containsWord(h.Message, c.naming) {
			t.Errorf("%s: %q does not name %s", c.name, h.Message, c.naming)
		}
	}
}

// containsWord reports whether s names w as a word ending in a space or the end.
func containsWord(s, w string) bool {
	for i := 0; i+len(w) <= len(s); i++ {
		if s[i:i+len(w)] == w && (i+len(w) == len(s) || s[i+len(w)] == ' ') {
			return true
		}
	}
	return false
}

// TestR_CRAN_019_TheIndexStageCountsTheEntries: the stage index reads the whole index, gzip-compressed or plain, counts its entries, names
// the first and carries its file and sum to the stage file; an answer that is no index fails it with cran_index_unreadable (R-CRAN-019,
// Q-CRAN-76), a replica without room for it with the replica's own refusal (Q-REPO-69060). Microseconds; indexes of a few hundred bytes.
func TestR_CRAN_019_TheIndexStageCountsTheEntries(t *testing.T) {
	ctx := context.Background()
	a, b := crantest.Source("alpha", "1.0"), crantest.Source("beta", "2.1-3")
	plain := crantest.Index(crantest.Entry(a, crantest.Build(a), ""), crantest.Entry(b, crantest.Build(b), "alpha"))
	for name, ans := range map[string]formats.ProbeAnswer{
		"PACKAGES.gz": {Address: kitUpstream + dirSources + "/" + FilePackagesGz, Status: http.StatusOK, Body: crantest.Gzip(plain)},
		"PACKAGES":    {Address: kitUpstream + dirSources + "/" + FilePackages, Status: http.StatusOK, Body: plain},
	} {
		v := remoteAdapter{}.ProbeStage(ctx, StageIndex, formats.ProbeRun{Answer: ans})
		if v.Code != "" || factOf(v, factPackages) != "2" || factOf(v, factFirstPackage) != "alpha 1.0" {
			t.Errorf("%s: %+v, want two packages and alpha 1.0 first", name, v)
		}
		if f, ok := v.Carry.(*probeFile); !ok || f.rel != dirSources+"/"+crantest.SourceFile(a) || len(f.md5) != 16 {
			t.Errorf("%s: carry %+v, want alpha's file and its MD5sum", name, v.Carry)
		}
	}
	bad := formats.ProbeAnswer{Address: kitUpstream + dirSources + "/" + FilePackagesGz, Status: http.StatusOK, Body: []byte("not gzip")}
	full := formattest.WorkLedger{Refuse: true}
	good := formats.ProbeAnswer{Address: kitUpstream + dirSources + "/" + FilePackages, Status: http.StatusOK, Body: plain}
	v := remoteAdapter{}.ProbeStage(full.In(ctx), StageIndex, formats.ProbeRun{Answer: good})
	if e, ok := errs.As(v.Err); !ok || e.Code != errs.CodeServerBusy || v.Code != "" {
		t.Errorf("a replica without room: %+v, want its own refusal", v)
	}
	if v := (remoteAdapter{}).ProbeStage(ctx, StageIndex, formats.ProbeRun{Answer: bad}); v.Code != ReasonIndexUnreadable {
		t.Errorf("a body that is no index: %+v, want %s", v, ReasonIndexUnreadable)
	}
	empty := formats.ProbeAnswer{Address: kitUpstream + dirSources + "/" + FilePackages, Status: http.StatusOK}
	if v := (remoteAdapter{}).ProbeStage(ctx, StageIndex, formats.ProbeRun{Answer: empty}); v.Code != "" || factOf(v, factPackages) != "0" || v.Carry != nil {
		t.Errorf("an empty index: %+v, want zero packages and nothing carried", v)
	}
}

// TestR_CRAN_019_TheFileStageHoldsTheFileToItsSum: the stage file fetches the carried file and holds it to its SHA256, else its MD5sum:
// the same bytes pass with their size and the sum named, other bytes fail cran_file_mismatch, a 404 fails cran_file_absent, a redirect to
// another host names that host, a failed request is the run's error, a file past 64 MiB passes with its sum not checked, and an index
// without an entry passes with no file (R-CRAN-019, Q-CRAN-76). About 30 ms: files of a few hundred bytes, and 64 MiB of zeros hashed in
// chunks of 1 MiB, where the bound is what is tested.
func TestR_CRAN_019_TheFileStageHoldsTheFileToItsSum(t *testing.T) {
	ctx := context.Background()
	s := crantest.Source(kitPackage, kitKept)
	body := crantest.Build(s)
	sum := sha256.Sum256(body)
	rel := dirSources + "/" + crantest.SourceFile(s)
	byMD5 := crantest.Index(crantest.Entry(s, body, ""))
	bySHA := crantest.Index(crantest.Entry(s, body, "", fmt.Sprintf("SHA256: %x", sum)))
	carry := func(index []byte) any {
		v := remoteAdapter{}.ProbeStage(ctx, StageIndex, formats.ProbeRun{Answer: formats.ProbeAnswer{Address: kitUpstream + dirSources + "/" + FilePackages, Status: http.StatusOK, Body: index}})
		return v.Carry
	}
	serve := func(status int, b []byte, reached string, err error) func(context.Context, string, io.Writer) (formats.ProbeAnswer, error) {
		return func(_ context.Context, p string, w io.Writer) (formats.ProbeAnswer, error) {
			if p != rel {
				t.Errorf("the stage fetched %s, want %s", p, rel)
			}
			if err != nil {
				return formats.ProbeAnswer{}, err
			}
			_, _ = w.Write(b)
			return formats.ProbeAnswer{Address: kitUpstream + p, Status: status, Reached: reached}, nil
		}
	}
	other := append(slices.Clone(body), '!')
	broken := errors.New("connection reset")
	for _, c := range []struct {
		name      string
		index     []byte
		fetch     func(context.Context, string, io.Writer) (formats.ProbeAnswer, error)
		code, sum string
		host      string
		wantErr   error
	}{
		{"the file by its MD5sum", byMD5, serve(http.StatusOK, body, "", nil), "", fieldMD5, "", nil},
		{"the file by its SHA256", bySHA, serve(http.StatusOK, body, "", nil), "", fieldSHA256, "", nil},
		{"other bytes", bySHA, serve(http.StatusOK, other, "", nil), ReasonFileMismatch, fieldSHA256, "", nil},
		{"other bytes by MD5sum", byMD5, serve(http.StatusOK, other, "", nil), ReasonFileMismatch, fieldMD5, "", nil},
		{"a 404", byMD5, serve(http.StatusNotFound, nil, "", nil), ReasonFileAbsent, "", "", nil},
		{"a 500", byMD5, serve(http.StatusInternalServerError, nil, "", nil), ReasonFileAbsent, "", "", nil},
		{"a file host", bySHA, serve(http.StatusOK, body, "https://Files.Example/"+rel, nil), "", fieldSHA256, "files.example", nil},
		{"a failed request", byMD5, serve(0, nil, "", broken), "", "", "", broken},
	} {
		v := remoteAdapter{}.ProbeStage(ctx, StageFile, formats.ProbeRun{Carry: carry(c.index), Fetch: c.fetch})
		if v.Code != c.code || factOf(v, factCheckedAgainst) != c.sum || factOf(v, factFileHost) != c.host || !errors.Is(v.Err, c.wantErr) {
			t.Errorf("%s: %+v, want code %q, checked against %q, host %q, error %v", c.name, v, c.code, c.sum, c.host, c.wantErr)
		}
		if factOf(v, factPackageFile) != rel {
			t.Errorf("%s: names the file %q, want %s", c.name, factOf(v, factPackageFile), rel)
		}
		if c.code == "" && c.wantErr == nil && factOf(v, factSize) != fmt.Sprint(len(body)) {
			t.Errorf("%s: size %q, want %d", c.name, factOf(v, factSize), len(body))
		}
	}
	var refused error
	large := func(_ context.Context, p string, w io.Writer) (formats.ProbeAnswer, error) {
		chunk := make([]byte, 1<<20)
		for {
			if _, err := w.Write(chunk); err != nil {
				refused = err
				return formats.ProbeAnswer{Address: kitUpstream + p, Status: http.StatusOK}, err
			}
		}
	}
	if v := (remoteAdapter{}).ProbeStage(ctx, StageFile, formats.ProbeRun{Carry: carry(bySHA), Fetch: large}); v.Code != "" || v.Err != nil ||
		factOf(v, factCheckedAgainst) != valueNotChecked {
		t.Errorf("a file past the stage's bound: %+v, want a pass with its sum not checked", v)
	}
	// The read past the bound is Quader's refusal, marked with the bound, the count and its name (R-CUR-034).
	if b, ok := errs.BoundOf(refused); !ok || b.Key != errs.BoundTestedFileBytes || b.Limit != probeFileBytes || b.Value != probeFileBytes+1<<20 {
		t.Errorf("the read past the stage's bound ended with %v (bound %+v, %v), want the mark of %d bytes at %d", refused, b, ok,
			probeFileBytes, probeFileBytes+1<<20)
	}
	if v := (remoteAdapter{}).ProbeStage(ctx, StageFile, formats.ProbeRun{}); v.Code != "" || factOf(v, factPackageFile) != "none" {
		t.Errorf("no entry: %+v, want a pass with no file", v)
	}
}

// TestR_CRAN_019_TheRegistrationCarriesThePresetsAndTheTest: the catalog's entry of cran has the four presets with CRAN's the default,
// the probe path PACKAGES.gz with PACKAGES after it, and the stages index and file bounded as the remote reads an index (R-CRAN-019,
// Q-CRAN-23, Q-CRAN-76). Microseconds.
func TestR_CRAN_019_TheRegistrationCarriesThePresetsAndTheTest(t *testing.T) {
	if err := formats.Validate(New()); err != nil {
		t.Fatalf("the format does not validate: %v", err)
	}
	reg := catalog.NewRegistry()
	reg.Register(formats.CatalogEntry(New())) // panics on a preset or a stage the catalog refuses
	e, ok := reg.Lookup(string(ID))
	if !ok {
		t.Fatal("cran is not registered")
	}
	var ids []string
	def := ""
	for _, p := range e.UpstreamPresets {
		ids = append(ids, p.ID)
		if p.Default {
			def = p.ID
		}
	}
	if !slices.Equal(ids, []string{"cran", "bioconductor", "bioconductor-annotation", "bioconductor-experiment"}) || def != "cran" {
		t.Errorf("presets %v with the default %q, want CRAN's and Bioconductor's three, CRAN the default", ids, def)
	}
	if e.ProbePath != dirSources+"/"+FilePackagesGz || e.ProbeFallbackPath != dirSources+"/"+FilePackages {
		t.Errorf("probe %q then %q, want PACKAGES.gz then PACKAGES", e.ProbePath, e.ProbeFallbackPath)
	}
	if !slices.Equal(e.Stages, []string{StageIndex, StageFile}) || e.StageBodyBytes != MaxDocumentBytes || e.Stage == nil || e.Hint == nil {
		t.Errorf("stages %v bounded at %d (stage %v, hint %v), want index and file at %d", e.Stages, e.StageBodyBytes, e.Stage != nil, e.Hint != nil, MaxDocumentBytes)
	}
}
