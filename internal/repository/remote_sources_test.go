package repository

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// sourcesCatalog is remoteCatalog with tflike, a remote format whose upstream names sources on other hosts (SourceAccess).
func sourcesCatalog() *catalog.Registry {
	r := remoteCatalog()
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "tflike", Classes: []Class{Local, Remote, Virtual}, Layout: "tflike", ProtocolBasePath: "/api/tflike/{project}/{key}/",
		PatternSubject: SubjectName, PackageNames: true, SourceAccess: true,
	}, Names: lower{}})
	return r
}

func sourcesDoc(t *testing.T, format, sources string) (Document, *validation) {
	t.Helper()
	d, err := DecodeDocument([]byte(`{"key":"tf-remote","class":"remote","format":"` + format +
		`","remote":{"url":"https://registry.example.org/","sources":` + sources + `}}`))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	_, v := validate(sourcesCatalog(), &d, true)
	return d, v
}

// sourceKeys are an SSH key without and with a passphrase, its known_hosts line for git.example.org:2222, an SSH key of RSA with 2048
// and one with 1024 bits, and a service account's JSON key with an RSA and with an Ed25519 key, all generated per run.
type sourceKeys struct{ ssh, sshLocked, knownHost, sshRSA, sshWeak, account, accountEd string }

func newSourceKeys(t *testing.T) sourceKeys {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	locked, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte("pass"))
	if err != nil {
		t.Fatal(err)
	}
	sp, _ := ssh.NewPublicKey(pub)
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	weak, err := rsa.GenerateKey(rand.Reader, 1024) //nolint:gosec // the short key the rule refuses
	if err != nil {
		t.Fatal(err)
	}
	rsaPEM := func(k *rsa.PrivateKey) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
	}
	account := func(key any) string {
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string]string{
			"type": "service_account", "client_email": "reader@acme.iam.gserviceaccount.com", "private_key_id": "k1",
			"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": GoogleTokenURI,
		})
		return string(b)
	}
	return sourceKeys{
		ssh: string(pem.EncodeToMemory(plain)), sshLocked: string(pem.EncodeToMemory(locked)),
		knownHost: "[git.example.org]:2222 " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))),
		sshRSA:    rsaPEM(rk), sshWeak: rsaPEM(weak),
		account: account(rk), accountEd: account(priv),
	}
}

func value(s string) string { return `{"value":` + strconv.Quote(s) + `}` }

// TestR_TF_017_TheSourcesOfARemote: remote.sources of a format with SourceAccess (formats/terraform.md Q-TF-105 to Q-TF-107): each
// credential is a value, checked and sealed; an RSA key of the SSH sign-in has 2048 bits or more (Q-TF-790); an SSH key needs the host keys it is used for, which are named in plain; an access key ID and
// its secret come together; a service account's key is Google's JSON key with an RSA key and Google's token endpoint. Another format has
// no remote.sources.
func TestR_TF_017_TheSourcesOfARemote(t *testing.T) {
	k := newSourceKeys(t)
	_, hostKey, _ := strings.Cut(k.knownHost, " ")
	badEndpoint := strings.Replace(k.account, GoogleTokenURI, "https://token.example.org/", 1)
	for _, tc := range []struct {
		name, format, sources string
		want                  map[string]string // pointer → code
	}{
		{"every member", "tflike", `{"ssh":{"privateKey":` + value(k.ssh) + `,"knownHosts":` + strconv.Quote("# pinned\n"+k.knownHost+"\n") + `},` +
			`"s3":{"accessKeyId":"AKID` + `EXAMPLE","secretAccessKey":` + value("c2VjcmV0") + `},"gcs":{"serviceAccountKey":` + value(k.account) + `}}`, nil},
		{"pinned host keys without a key", "tflike", `{"ssh":{"knownHosts":` + strconv.Quote(k.knownHost) + `}}`, nil},
		{
			"an SSH key without host keys", "tflike", `{"ssh":{"privateKey":` + value(k.ssh) + `}}`,
			map[string]string{"/remote/sources/ssh/knownHosts": errs.FieldRequired.String()},
		},
		{
			"an SSH key with a passphrase", "tflike", `{"ssh":{"privateKey":` + value(k.sshLocked) + `,"knownHosts":` + strconv.Quote(k.knownHost) + `}}`,
			map[string]string{FieldSourcesSSHKey + "/value": errs.ReasonSecret.String()},
		},
		{"an RSA key of 2048 bits", "tflike", `{"ssh":{"privateKey":` + value(k.sshRSA) + `,"knownHosts":` + strconv.Quote(k.knownHost) + `}}`, nil},
		{
			"an RSA key of 1024 bits", "tflike", `{"ssh":{"privateKey":` + value(k.sshWeak) + `,"knownHosts":` + strconv.Quote(k.knownHost) + `}}`,
			map[string]string{FieldSourcesSSHKey + "/value": errs.ReasonWeakKey.String()},
		},
		{
			"a secretRef", "tflike", `{"ssh":{"privateKey":{"secretRef":{"file":"example.org/ssh-key"}},"knownHosts":` + strconv.Quote(k.knownHost) + `}}`,
			map[string]string{FieldSourcesSSHKey + "/secretRef": errs.ReasonValueNeeded.String()},
		},
		{
			"a hashed host", "tflike", `{"ssh":{"knownHosts":"|1|c2FsdA==|aGFzaA== ` + hostKey + `"}}`,
			map[string]string{"/remote/sources/ssh/knownHosts": errs.ReasonSyntax.String()},
		},
		{
			"a wildcard host", "tflike", `{"ssh":{"knownHosts":"*.example.org ` + hostKey + `"}}`,
			map[string]string{"/remote/sources/ssh/knownHosts": errs.ReasonSyntax.String()},
		},
		{
			"a certificate authority", "tflike", `{"ssh":{"knownHosts":"@cert-authority git.example.org ` + hostKey + `"}}`,
			map[string]string{"/remote/sources/ssh/knownHosts": errs.ReasonSyntax.String()},
		},
		{
			"a secret access key without its ID", "tflike", `{"s3":{"secretAccessKey":` + value("c2VjcmV0") + `}}`,
			map[string]string{"/remote/sources/s3/accessKeyId": errs.FieldRequired.String()},
		},
		{
			"an access key ID without its secret", "tflike", `{"s3":{"accessKeyId":"AKID` + `EXAMPLE"}}`,
			map[string]string{FieldSourcesS3Secret: errs.ReasonNeedsOther.String()},
		},
		{
			"a service account of another token endpoint", "tflike", `{"gcs":{"serviceAccountKey":` + value(badEndpoint) + `}}`,
			map[string]string{FieldSourcesGCSKey + "/value": errs.ReasonSecret.String()},
		},
		{
			"a service account without an RSA key", "tflike", `{"gcs":{"serviceAccountKey":` + value(k.accountEd) + `}}`,
			map[string]string{FieldSourcesGCSKey + "/value": errs.ReasonSecret.String()},
		},
		{"a format without sources", "npmlike", `{}`, map[string]string{"/remote/sources": errs.ReasonNotForKind.String()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, v := sourcesDoc(t, tc.format, tc.sources)
			got := fieldCodes(v)
			if len(got) != len(tc.want) {
				t.Fatalf("fields %v, want %v", got, tc.want)
			}
			for p, c := range tc.want {
				if got[p] != c {
					t.Fatalf("fields %v, want %v", got, tc.want)
				}
			}
			if tc.want != nil {
				return
			}
			s := settingsOf(t, d)
			if s.Sources == nil || s.Sources.SSH.KnownHosts != k.knownHost {
				t.Fatalf("sources %+v, want the known hosts without their comment", s.Sources)
			}
			for _, p := range d.pending {
				if !IsSourceSecret(p.field) || p.op != secretSeal {
					t.Errorf("pending %s %v, want a sealed source secret", p.field, p.op)
				}
			}
		})
	}
}

// TestR_TF_017_AKeptSourceKeyThatWouldGoElsewhereIsGivenAgain: a write that keeps a stored source key ({"set": true}) is refused when it
// changes the upstream, whose answers name what the key fetches, or adds a host the key can reach (Q-REPO-503, Q-REPO-740, Q-TF-120):
// a pinned host for the SSH key, a sendCredentials host or one that can be Amazon S3 for the S3 key, Google's storage hosts for the
// service account's. A host none of the keys goes to, and a host removed, ask for nothing. The rule is one for every writer.
func TestR_TF_017_AKeptSourceKeyThatWouldGoElsewhereIsGivenAgain(t *testing.T) {
	k := newSourceKeys(t)
	_, hostKey, _ := strings.Cut(k.knownHost, " ")
	const (
		home     = "https://registry.example.org/tf/"
		password = "/remote/password"
		ssh      = FieldSourcesSSHKey
		s3       = FieldSourcesS3Secret
		gcs      = FieldSourcesGCSKey
	)
	base := []ExtraHost{{Pattern: "s3.example.org", SendCredentials: true}, {Pattern: "cdn.example.org"}}
	plus := func(pattern string, send bool) []ExtraHost {
		return append(slices.Clone(base), ExtraHost{Pattern: pattern, SendCredentials: send})
	}
	doc := func(t *testing.T, url, knownHosts string, hosts []ExtraHost, more string) (Document, *validation) {
		t.Helper()
		h, err := json.Marshal(hosts)
		if err != nil {
			t.Fatal(err)
		}
		d, err := DecodeDocument([]byte(`{"key":"tf-remote","class":"remote","format":"tflike","remote":{"url":"` + url + `","authMode":"bearer",` +
			`"password":{"set":true},"extraHosts":` + string(h) + more + `,"sources":{"ssh":{"privateKey":{"set":true},"knownHosts":` +
			strconv.Quote(knownHosts) + `},"s3":{"accessKeyId":"AKID` + `EXAMPLE","secretAccessKey":{"set":true}},"gcs":{"serviceAccountKey":{"set":true}}}}}`))
		if err != nil {
			t.Fatal(err)
		}
		_, v := validate(sourcesCatalog(), &d, true)
		if err := v.err(); err != nil {
			t.Fatal(err)
		}
		return d, v
	}
	type settings struct {
		url, knownHosts, more string
		hosts                 []ExtraHost
	}
	refused := func(t *testing.T, c Caller, cur *Document, next settings) []string {
		t.Helper()
		nd, v := doc(t, next.url, next.knownHosts, next.hosts, next.more)
		remoteWriteRules(v, c, cur, &nd)
		var out []string
		for _, f := range v.fields {
			if f.Rule() != "value_needed" {
				t.Errorf("%s: %s", f.Pointer, f.Rule())
			}
			out = append(out, f.Pointer)
		}
		slices.Sort(out)
		return out
	}
	stored := settings{url: home, knownHosts: k.knownHost, hosts: base}
	for _, tc := range []struct {
		name         string
		stored, next settings
		want         []string
	}{
		{"the same settings", stored, stored, nil},
		{"another host in the url", stored, settings{url: "https://evil.example.net/tf/", knownHosts: k.knownHost, hosts: base}, []string{password, gcs, s3, ssh}},
		{"another path of the same host", stored, settings{url: "https://registry.example.org/other/", knownHosts: k.knownHost, hosts: base}, []string{password, gcs, s3, ssh}},
		{"a new pinned host", stored, settings{url: home, knownHosts: k.knownHost + "\ngit.example.net " + hostKey, hosts: base}, []string{ssh}},
		{"a pinned host less", settings{url: home, knownHosts: k.knownHost + "\ngit.example.net " + hostKey, hosts: base}, stored, nil},
		{"credentials on redirects", stored, settings{url: home, knownHosts: k.knownHost, hosts: base, more: `,"forwardAuthOnRedirect":true`}, []string{password}},
		{"a new host with sendCredentials", stored, settings{url: home, knownHosts: k.knownHost, hosts: plus("minio.example.net", true)}, []string{password, s3}},
		{
			"sendCredentials for a listed host", stored,
			settings{url: home, knownHosts: k.knownHost, hosts: []ExtraHost{base[0], {Pattern: "cdn.example.org", SendCredentials: true}}},
			[]string{password, s3},
		},
		{"hosts less", settings{url: home, knownHosts: k.knownHost, hosts: plus("*.s3.*.amazonaws.com", false)}, settings{url: home, knownHosts: k.knownHost}, nil},
	} {
		for who, c := range map[string]Caller{"administrator": {}, "Owner": {Restricted: true}} {
			t.Run(tc.name+", "+who, func(t *testing.T) {
				cur, _ := doc(t, tc.stored.url, tc.stored.knownHosts, tc.stored.hosts, tc.stored.more)
				if got := refused(t, c, &cur, tc.next); !slices.Equal(got, tc.want) {
					t.Errorf("asks again for %v, want %v", got, tc.want)
				}
			})
		}
	}
	for pattern, want := range map[string][]string{
		// The one-click hosts of the screen (Q-TF-119): Amazon S3 and Google ask for their own key, a forge for none.
		"*.s3.*.amazonaws.com":    {s3},
		"s3.*.amazonaws.com":      {s3},
		"*.s3.*.amazonaws.com.cn": {s3},
		"s3.*.amazonaws.com.cn":   {s3},
		"www.googleapis.com":      {gcs},
		"storage.googleapis.com":  {gcs},
		"github.com":              nil,
		"codeload.github.com":     nil,
		"gitlab.com":              nil,
		"bitbucket.org":           nil,
		// A pattern that can match one counts, whatever it was meant for.
		"*":                           {gcs, s3},
		"*.com":                       {gcs, s3},
		"modules*":                    {s3},
		"*aws.com":                    {s3},
		"*.amazonaws.co?":             {s3},
		"modules.s3.amazonaws.com":    {s3},
		"*.googleapis.com":            {gcs},
		"?torage.googleapis.com":      {gcs},
		"*.github.com":                nil,
		"amazonaws.com":               nil,
		"*.amazonaws.com.example.net": nil,
		"*.notamazonaws.com":          nil,
		"oauth2.googleapis.com":       nil,
	} {
		t.Run("a new further host "+pattern, func(t *testing.T) {
			cur, _ := doc(t, home, k.knownHost, base, "")
			if got := refused(t, Caller{}, &cur, settings{url: home, knownHosts: k.knownHost, hosts: plus(pattern, false)}); !slices.Equal(got, want) {
				t.Errorf("asks again for %v, want %v", got, want)
			}
		})
	}
	t.Run("R-REPO-033 a stored section that does not load compares with nothing, so every kept secret is asked for", func(t *testing.T) {
		cur, _ := doc(t, home, k.knownHost, base, "")
		cur.Remote = json.RawMessage(`{"url":7}`)
		for who, c := range map[string]Caller{"administrator": {}, "Owner": {Restricted: true}} {
			if got := refused(t, c, &cur, stored); !slices.Equal(got, []string{password, gcs, s3, ssh}) {
				t.Errorf("%s: asks again for %v", who, got)
			}
		}
	})
}
