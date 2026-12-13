package huggingface

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// cardUpstream is a lent upstream of the Hub: the model infos of the default branch and of v1.0, and the card of each commit with a
// status; it refuses every host but its own, as the catalogue's upstream does (nothing is sent), and records what it was asked.
type cardUpstream struct {
	status int
	card   string
	asked  []string
}

func (u *cardUpstream) Base() *url.URL            { b, _ := url.Parse(hubURL); return b }
func (u *cardUpstream) Settings() json.RawMessage { return nil }

func (u *cardUpstream) Get(_ context.Context, target *url.URL, _ string, _ int64) (*discover.Response, error) {
	if target.Hostname() != "huggingface.co" {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeForeignHostDenied, "the host "+target.Hostname()+" is none of the repository's")
	}
	u.asked = append(u.asked, target.String())
	return &discover.Response{Status: u.status, Header: http.Header{}, Body: []byte(u.card)}, nil
}

func (u *cardUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	u.asked = append(u.asked, path)
	switch path {
	case ModelInfoPath(testModel):
		return modelInfoDoc(testModel, refusedCommit), true, nil
	case RevisionInfoPath(testModel, "v1.0"):
		return modelInfoDoc(testModel, keptCommit), true, nil
	}
	return nil, false, nil
}

func (u *cardUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

// TestR_CUR_028_TheCardOfAModelTheRemoteDoesNotHoldIsReadAtItsCommit: the card is README.md at the commit the default branch, a named
// revision or the version itself names, one request beyond the model info, its front matter stripped; the README names the version as
// it was asked for. A model, a revision or a card the upstream does not have, and a card that is all front matter, are no README; any
// other answer fails the call. Unit tier, microseconds; a card of a few dozen bytes (R-HF-018).
func TestR_CUR_028_TheCardOfAModelTheRemoteDoesNotHoldIsReadAtItsCommit(t *testing.T) {
	ctx := context.Background()
	card := "---\nlicense: mit\n---\n# Tiny\n"
	at := func(commit string) string { return hubURL + testModel + "/resolve/" + commit + "/README.md" }
	for _, tc := range []struct {
		version string
		asked   []string
	}{
		{"", []string{ModelInfoPath(testModel), at(refusedCommit)}},
		{"v1.0", []string{RevisionInfoPath(testModel, "v1.0"), at(keptCommit)}},
		{keptCommit, []string{at(keptCommit)}},
	} {
		u := &cardUpstream{status: http.StatusOK, card: card}
		r, err := remoteAdapter{}.Readme(ctx, u, testModel, tc.version)
		if err != nil || !r.Found || r.Text != "# Tiny\n" || r.HTML || !r.RelativeImages || r.Version != tc.version || len(u.asked) != len(tc.asked) ||
			u.asked[0] != tc.asked[0] || u.asked[len(u.asked)-1] != tc.asked[len(tc.asked)-1] {
			t.Errorf("the card of %q: %+v %v, asked %v", tc.version, r, err, u.asked)
		}
	}
	for _, tc := range []struct {
		name, model, version string
		status               int
		card                 string
	}{
		{"a model the upstream does not have", "acme/absent", "", http.StatusOK, card},
		{"a revision the upstream does not have", testModel, "v9", http.StatusOK, card},
		{"no model ID", "../etc", "", http.StatusOK, card},
		{"a commit without a card", testModel, "", http.StatusNotFound, ""},
		{"a card that is all front matter", testModel, "", http.StatusOK, "---\nlicense: mit\n---\n"},
	} {
		u := &cardUpstream{status: tc.status, card: tc.card}
		if r, err := (remoteAdapter{}).Readme(ctx, u, tc.model, tc.version); err != nil || r.Found || r.Unreachable != "" {
			t.Errorf("%s: %+v %v", tc.name, r, err)
		}
	}
	u := &cardUpstream{status: http.StatusBadGateway}
	if _, err := (remoteAdapter{}).Readme(ctx, u, testModel, ""); !isCode(err, errs.CodeUpstreamError) {
		t.Errorf("an upstream that fails: %v", err)
	}
}

// isCode reports whether err is an error of the code.
func isCode(err error, code string) bool {
	e, ok := errs.As(err)
	return ok && e.Code == code
}
