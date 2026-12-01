package bastionmark

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// TestR_BAS_139_TheMarkingNamesALinkByItsID: on the link route the marking's subject is the link by its ID, which a token entry of
// the feed names when the link is revoked or its file deleted, and its 200 is an artifact of the link's repository; a link that opens
// nothing, a throttled address and an outage are invalid, which the Bastion keeps only from the route's 404.
func TestR_BAS_139_TheMarkingNamesALinkByItsID(t *testing.T) {
	const id = "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12"
	link := func(refusal string) httpserver.Principal {
		p := httpserver.Principal{Kind: httpserver.KindLink, Name: "qdr_lnk_0000", Credential: httpserver.Credential{
			Method: httpserver.MethodLink, TokenType: httpserver.TokenLNK,
			Link: &httpserver.LinkReach{Repo: qr("generic-local"), Path: "a/x.msi", Refusal: refusal},
		}}
		if refusal == "" {
			p.Credential.TokenID, p.Credential.Link.ItemID = id, 42
		}
		return p
	}
	newState := func() *state {
		ctx, a := bastionmain.WithAbsence(context.Background())
		return &state{m: New(Options{}), rec: bastionmain.Recognition{Bastion: "dmz"}, subject: iface.Subject{Kind: iface.SubjectInvalid}, ctx: ctx, absence: a}
	}
	st := newState()
	st.noteCaller(link(""))
	st.setRoute(bastionmain.RouteMatch{Format: bastionmain.FormatFiles, Repo: qr("generic-local"), Method: http.MethodGet, Name: "files.link", Kind: bastionmain.KindDownload})
	m := st.marking(http.StatusOK, http.Header{})
	h := http.Header{}
	m.Set(h)
	got, ok, err := iface.ParseMarking(h)
	if err != nil || !ok || got.Subject.Kind != iface.SubjectLink || got.Subject.TokenID != id || got.Class != iface.ClassArtifact ||
		got.Repository != "web/generic-local" || h.Get(iface.HeaderSubject) != "link="+id {
		t.Fatalf("the marking %+v (%v, %v): %v", got, ok, err, h)
	}
	for _, refusal := range []string{"unknown", "malformed", "throttled", "unavailable"} {
		st := newState()
		st.noteCaller(link(refusal))
		if m := st.marking(http.StatusNotFound, http.Header{}); m.Subject.Kind != iface.SubjectInvalid {
			t.Fatalf("%s: the subject %+v", refusal, m.Subject)
		}
	}
}
