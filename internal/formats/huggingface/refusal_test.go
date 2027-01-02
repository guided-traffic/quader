package huggingface

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/test/hfstub"
)

// TestR_HF_010_AnUpstreamRefusalIsReadAsTheHubsAnswer: the Hub's 401 or 403 with GatedRepo is the format's own 403 GatedRepo, rendered in
// the Hub's shape with the format's message and none of the upstream's; its 401 with RepoNotFound, or with the Hub's message and no code
// (its answer to an anonymous request for an unknown model), is missing (the engine's 404 with a negative entry); every other 401 or
// 403, a 403 with RepoNotFound, the 401 of a refused credential and a 401 without the Hub's headers included, reads nothing and stays the
// engine's 502 (R-HF-010, repositories-and-proxy.md R-REPO-078 rule 3). Unit tier, microseconds, no data.
func TestR_HF_010_AnUpstreamRefusalIsReadAsTheHubsAnswer(t *testing.T) {
	file := formats.Path{Path: FilePath("acme/tiny", keptCommit, "model.safetensors")}
	info := formats.Path{Path: InfoPath("acme/tiny")}
	hub := func(code string) http.Header {
		h := http.Header{}
		switch code {
		case "":
		case "login": // the Hub's 401 to an anonymous request for an unknown model, without X-Error-Code
			h.Set(headerErrorMessage, "Invalid username or password.")
		case msgBadCredential: // its 401 to a credential it does not know
			h.Set(headerErrorMessage, msgBadCredential)
		default:
			h.Set(headerErrorCode, code)
			h.Set(headerErrorMessage, "Access to model acme/tiny is restricted. <script>")
		}
		return h
	}
	for _, tc := range []struct {
		name    string
		p       formats.Path
		status  int
		code    string
		missing bool
		gated   bool
	}{
		{"gated 401 of a file", file, http.StatusUnauthorized, codeGatedRepo, false, true},
		{"gated 403 of the model info", info, http.StatusForbidden, codeGatedRepo, false, true},
		{"gated without a path", formats.Path{}, http.StatusForbidden, codeGatedRepo, false, true},
		{"anonymous 401 of a private model", info, http.StatusUnauthorized, codeRepoNotFound, true, false},
		{"anonymous 401 of an unknown model, without a code", info, http.StatusUnauthorized, "login", true, false},
		{"401 of a credential the Hub does not know", file, http.StatusUnauthorized, msgBadCredential, false, false},
		{"403 with RepoNotFound", info, http.StatusForbidden, codeRepoNotFound, false, false},
		{"refused credential", file, http.StatusUnauthorized, "", false, false},
		{"another code", file, http.StatusForbidden, "EgressLimitReached", false, false},
	} {
		got := remoteAdapter{}.ReadRefusal(tc.p, tc.status, hub(tc.code))
		if got.Missing != tc.missing || (got.Err != nil) != tc.gated {
			t.Errorf("%s: %+v", tc.name, got)
			continue
		}
		if !tc.gated {
			continue
		}
		w := httptest.NewRecorder()
		Format{}.WriteError(w, httptest.NewRequest(http.MethodGet, "/api/huggingface/it/main/api/models/acme/tiny", nil), got.Err)
		var body errorBody
		if w.Code != http.StatusForbidden || w.Header().Get(headerErrorCode) != codeGatedRepo || json.Unmarshal(w.Body.Bytes(), &body) != nil ||
			!strings.Contains(body.Error, "must accept its conditions") || strings.Contains(body.Error, "<script>") {
			t.Errorf("%s: %d %v %s", tc.name, w.Code, w.Header(), w.Body.String())
		}
		if tc.p.Path != "" && !strings.Contains(body.Error, `"acme/tiny"`) {
			t.Errorf("%s: the message names no model: %q", tc.name, body.Error)
		}
	}
}

// TestR_HF_011_AFileOfACommitIsAddressedByItsDigest: a stored file names its commit, whose listing fixes its SHA-256, so its tail
// leaves at verification (R-REPO-078 rule 2); a document of a revision, a listing and a path of no layout are not addressed by a digest.
// Unit tier, microseconds, no data.
func TestR_HF_011_AFileOfACommitIsAddressedByItsDigest(t *testing.T) {
	for p, want := range map[string]bool{
		FilePath("acme/tiny", keptCommit, "model.safetensors"): true,
		FilePath("gpt2", keptCommit, "onnx/model.onnx"):        true,
		InfoPath("acme/tiny"):                                  false,
		ListingPath("acme/tiny", keptCommit):                   false,
		RefsPath("acme/tiny"):                                  false,
		"models/acme/tiny/main/model.safetensors":              false,
	} {
		if got := (remoteAdapter{}).AddressedByDigest(formats.Path{Path: p}); got != want {
			t.Errorf("AddressedByDigest(%q) = %v", p, got)
		}
	}
	ra := Format{}.Remote()
	if _, ok := ra.(formats.DigestAddressed); !ok {
		t.Error("the remote adapter names no digest-addressed path")
	}
	if _, ok := ra.(formats.RefusalReader); !ok {
		t.Error("the remote adapter reads no refusal")
	}
}

// TestR_HF_010_AMaskedListingIsARefusalOfAccess: the Hub lists a gated model or dataset to an account without access with 64 asterisks for
// each lfs.oid; such a page is the format's 403 GatedRepo naming the package, no page is written of it, and the same page with its
// digests is taken. Only the exact mask is read so: any other oid that is no SHA-256 stays the 502 of R-HF-016. Unit tier, milliseconds,
// the test upstream's listings of a few entries.
func TestR_HF_010_AMaskedListingIsARefusalOfAccess(t *testing.T) {
	stub, err := hfstub.New(hfstub.Config{})
	if err != nil {
		t.Fatal(err)
	}
	read := func(pkg, commit string, body []byte) (string, error) {
		rq := httptest.NewRequest(http.MethodGet, "https://hub.localhost/"+ListingPath(pkg, commit), nil)
		resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body)), Request: rq}
		if err := (remoteAdapter{}).AcceptResponse(formats.Path{Path: ListingPath(pkg, commit)}, resp); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		page, err := io.ReadAll(resp.Body)
		return string(page), err
	}
	for pkg, name := range map[string]string{hfstub.ModelGated: `the model "t/gated"`, hfstub.DatasetGated: `the dataset "t/gated-tickets"`} {
		c, err := stub.Commit(pkg, hfstub.DefaultBranch)
		if err != nil {
			t.Fatal(err)
		}
		u, err := upstreamURL(mustURL(t, "https://hub.localhost/"), formats.Path{Path: ListingPath(pkg, c.SHA)}, "")
		if err != nil {
			t.Fatal(err)
		}
		listed := func(hdr ...string) []byte {
			t.Helper()
			rq := httptest.NewRequest(http.MethodGet, u.String(), nil)
			for i := 0; i+1 < len(hdr); i += 2 {
				rq.Header.Set(hdr[i], hdr[i+1])
			}
			w := httptest.NewRecorder()
			stub.ServeHTTP(w, rq)
			if w.Code != http.StatusOK {
				t.Fatalf("the upstream's page of %s: %d %s", pkg, w.Code, w.Body)
			}
			return w.Body.Bytes()
		}
		masked := listed()
		page, err := read(pkg, c.SHA, masked)
		var e *errs.Error
		if !isGated(err) || page != "" || !errors.As(err, &e) || !strings.Contains(e.Detail, name) {
			t.Errorf("the masked listing of %s: %q, %v", pkg, page, err)
		}
		if page, err := read(pkg, c.SHA, listed("Authorization", "Bearer "+hfstub.DefaultToken)); err != nil || strings.Contains(page, "*") {
			t.Errorf("the listing of %s with access: %q, %v", pkg, page, err)
		}
		for what, oid := range map[string]string{
			"63 asterisks": hfstub.Masked[1:], "65 asterisks": hfstub.Masked + "*", "a mask with a digit": hfstub.Masked[1:] + "0", "none": "",
		} {
			bad := bytes.ReplaceAll(masked, []byte(`"oid":"`+hfstub.Masked+`"`), []byte(`"oid":"`+oid+`"`))
			if page, err := read(pkg, c.SHA, bad); errs.KindOf(err) != errs.UpstreamFailed || page != "" {
				t.Errorf("%s, %s: %q, %v; want the 502", pkg, what, page, err)
			}
		}
	}
}
