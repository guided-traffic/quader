package repository

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_REPO_036_CustomHeaders is the unit test of remote.headers: what is refused, what a sensitive value stores, and where its
// row is kept.
func TestR_REPO_036_CustomHeaders(t *testing.T) {
	t.Run("the refused names, a name twice, a bad token and a value with a line break are refused at the member", func(t *testing.T) {
		for _, name := range []string{
			"Host", "content-length", "Transfer-Encoding", "Connection", "Upgrade", "TE", "Trailer",
			"Keep-Alive", "Proxy-Authorization", "Proxy-Connection", "Cookie", "X Bad", "", "X-Ä",
		} {
			want := errs.ReasonReserved.String()
			if name == "X Bad" || name == "" || name == "X-Ä" {
				want = errs.ReasonHeaderName.String()
			}
			_, v := validateRemoteDoc(t, `{"headers":[{"name":`+quoteJSON(name)+`,"value":"v"}]}`)
			if got := fieldsOf(v.err())["/remote/headers/0/name"]; got != want {
				t.Errorf("%q: code = %q, want %s", name, got, want)
			}
		}
		_, v := validateRemoteDoc(t, `{"headers":[{"name":"X-Org","value":"a"},{"name":"x-org","value":"b"}]}`)
		if got := fieldsOf(v.err())["/remote/headers/1/name"]; got != errs.FieldDuplicate.String() {
			t.Errorf("a name twice: code = %q", got)
		}
		_, v = validateRemoteDoc(t, `{"headers":[{"name":"X-Org","value":"a\r\nX-Evil: 1"}]}`)
		if got := fieldsOf(v.err())["/remote/headers/0/value"]; got != errs.ReasonHeaderValue.String() {
			t.Errorf("a line break: code = %q", got)
		}
		_, v = validateRemoteDoc(t, `{"headers":[{"name":"X-Org","value":`+quoteJSON(strings.Repeat("a", 8<<10+1))+`}]}`)
		if got := fieldsOf(v.err())["/remote/headers/0/value"]; got != errs.ReasonHeaderValue.String() {
			t.Errorf("more than 8 KiB: code = %q", got)
		}
		var many []string
		for i := range MaxHeaders + 1 {
			many = append(many, `{"name":"X-H`+string(rune('a'+i%26))+strings.Repeat("x", i)+`","value":"v"}`)
		}
		_, v = validateRemoteDoc(t, `{"headers":[`+strings.Join(many, ",")+`]}`)
		if got := fieldsOf(v.err())["/remote/headers"]; got != errs.FieldOutOfRange.String() {
			t.Errorf("33 headers: code = %q", got)
		}
	})
	t.Run("Authorization only with authMode none, and only sensitive", func(t *testing.T) {
		_, v := validateRemoteDoc(t, `{"authMode":"bearer","password":{"value":"t"},"headers":[{"name":"Authorization","value":{"value":"x"},"sensitive":true}]}`)
		if got := fieldsOf(v.err())["/remote/headers/0/name"]; got != errs.ReasonNeedsOther.String() {
			t.Errorf("with bearer: code = %q", got)
		}
		_, v = validateRemoteDoc(t, `{"headers":[{"name":"Authorization","value":"Token x"}]}`)
		if got := fieldsOf(v.err())["/remote/headers/0/name"]; got != errs.ReasonNeedsOther.String() {
			t.Errorf("not sensitive: code = %q", got)
		}
		d, v := validateRemoteDoc(t, `{"headers":[{"name":"Authorization","value":{"value":"Token x"},"sensitive":true}]}`)
		if err := v.err(); err != nil {
			t.Fatalf("authMode none and sensitive: %v", err)
		}
		if len(d.pending) != 1 || d.pending[0].field != "/remote/headers/authorization/value" {
			t.Fatalf("pending = %+v", d.pending)
		}
	})
	t.Run("a sensitive value is sealed and read as set; a plain one is stored as it is", func(t *testing.T) {
		d, v := validateRemoteDoc(t, `{"headers":[{"name":"X-Api-Key","value":{"value":"k-123"},"sensitive":true},{"name":"X-Org","value":"acme"}]}`)
		if err := v.err(); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(d.Remote), "k-123") {
			t.Fatalf("the stored section holds the value: %s", d.Remote)
		}
		var read struct {
			Headers []map[string]any `json:"headers"`
		}
		if err := json.Unmarshal(d.Remote, &read); err != nil {
			t.Fatal(err)
		}
		if got, _ := json.Marshal(read.Headers); string(got) != `[{"name":"X-Api-Key","sensitive":true,"value":{"set":true}},{"name":"X-Org","sensitive":false,"value":"acme"}]` {
			t.Fatalf("headers read as %s", got)
		}
		if len(d.pending) != 1 || d.pending[0].op != secretSeal || d.pending[0].value.Reveal() != "k-123" || d.pending[0].at() != "/remote/headers/0/value" {
			t.Fatalf("pending = %+v", d.pending)
		}
		s := settingsOf(t, d)
		if len(s.Headers) != 2 || !s.Headers[0].Sensitive || s.Headers[0].Secret == nil || !s.Headers[0].Secret.Set || s.Headers[1].Value != "acme" {
			t.Fatalf("settings = %+v", s.Headers)
		}
	})
	t.Run("the row follows the name: a reordered list keeps each value with its header", func(t *testing.T) {
		d, v := validateRemoteDoc(t, `{"headers":[{"name":"X-B","value":{"set":true},"sensitive":true},{"name":"X-A","value":{"set":true},"sensitive":true}]}`)
		if err := v.err(); err != nil {
			t.Fatal(err)
		}
		if d.pending[0].field != "/remote/headers/x-b/value" || d.pending[1].field != "/remote/headers/x-a/value" {
			t.Fatalf("fields = %q, %q", d.pending[0].field, d.pending[1].field)
		}
		if got := HeaderField("X~Odd"); got != "/remote/headers/x~0odd/value" {
			t.Fatalf("HeaderField = %q", got)
		}
	})
	t.Run("a value of the wrong shape answers by its sensitivity", func(t *testing.T) {
		_, v := validateRemoteDoc(t, `{"headers":[{"name":"X-Api-Key","value":"plain","sensitive":true}]}`)
		if got := fieldsOf(v.err())["/remote/headers/0/value"]; got != errs.ReasonSecret.String() {
			t.Errorf("a string for a sensitive header: code = %q", got)
		}
		_, v = validateRemoteDoc(t, `{"headers":[{"name":"X-Org","value":{"value":"x"}}]}`)
		if got := fieldsOf(v.err())["/remote/headers/0/value"]; got != errs.ReasonHeaderValue.String() {
			t.Errorf("an object for a plain header: code = %q", got)
		}
	})
}

// TestR_REPO_034_AClientCertificateIsANameAndAnAdministratorsChoice is the unit test of remote.clientCertificate in the document:
// a name of the certificates' grammar, and a credential of the installation that an Owner neither picks nor moves.
func TestR_REPO_034_AClientCertificateIsANameAndAnAdministratorsChoice(t *testing.T) {
	d, v := validateRemoteDoc(t, `{"clientCertificate":"partner-mtls"}`)
	if err := v.err(); err != nil {
		t.Fatal(err)
	}
	if s := settingsOf(t, d); s.ClientCertificate == nil || *s.ClientCertificate != "partner-mtls" {
		t.Fatalf("clientCertificate = %v", s.ClientCertificate)
	}
	_, v = validateRemoteDoc(t, `{"clientCertificate":"Not A Name"}`)
	if got := fieldsOf(v.err())["/remote/clientCertificate"]; got != errs.ReasonUnknown.String() {
		t.Fatalf("a name outside the grammar: code = %q", got)
	}

	owner := Caller{Restricted: true}
	stored, _ := validateRemoteDoc(t, `{"url":"https://partner.example/","clientCertificate":"partner-mtls"}`)
	for name, c := range map[string]struct {
		cur    *Document
		remote string
		want   string
	}{
		"an Owner's create names none":           {nil, `{"url":"https://partner.example/","clientCertificate":"partner-mtls"}`, errs.ReasonAdminOnly.String()},
		"an Owner keeps the administrator's one": {&stored, `{"url":"https://partner.example/","clientCertificate":"partner-mtls"}`, ""},
		"an Owner does not move it":              {&stored, `{"url":"https://elsewhere.example/","clientCertificate":"partner-mtls"}`, errs.ReasonAdminOnly.String()},
		"an Owner does not exchange it":          {&stored, `{"url":"https://partner.example/","clientCertificate":"other"}`, errs.ReasonAdminOnly.String()},
	} {
		t.Run(name, func(t *testing.T) {
			nd, v := validateRemoteDoc(t, c.remote)
			remoteWriteRules(v, owner, c.cur, &nd)
			if got := fieldsOf(v.err())["/remote/clientCertificate"]; got != c.want {
				t.Fatalf("code = %q, want %q", got, c.want)
			}
		})
	}
}

func quoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
