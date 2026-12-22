package repository

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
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

// sourceKeys are an SSH key without and with a passphrase, its known_hosts line for git.example.org:2222, and a service account's
// JSON key with an RSA and with an Ed25519 key, all generated per run.
type sourceKeys struct{ ssh, sshLocked, knownHost, account, accountEd string }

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
		account:   account(rk), accountEd: account(priv),
	}
}

func value(s string) string { return `{"value":` + strconv.Quote(s) + `}` }

// TestR_TF_017_TheSourcesOfARemote: remote.sources of a format with SourceAccess (formats/terraform.md Q-TF-105 to Q-TF-107): each
// credential is a value, checked and sealed; an SSH key needs the host keys it is used for, which are named in plain; an access key ID and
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

// TestR_TF_017_AKeptSourceKeyThatWouldGoElsewhereIsGivenAgain: a write that keeps a stored source credential ({"set": true}) and sends it
// to a host it did not go to is refused (Q-REPO-503): the SSH key to a newly pinned host, the S3 key to a new extra host with
// sendCredentials; the service account's tokens go to Google alone and never move. The upstream's own credential is not moved by either.
func TestR_TF_017_AKeptSourceKeyThatWouldGoElsewhereIsGivenAgain(t *testing.T) {
	k := newSourceKeys(t)
	_, hostKey, _ := strings.Cut(k.knownHost, " ")
	stored := RemoteSettings{
		Sources:    &RemoteSources{SSH: RemoteSSH{KnownHosts: k.knownHost}},
		ExtraHosts: []ExtraHost{{Pattern: "s3.example.org", SendCredentials: true}},
	}
	more := RemoteSettings{
		Sources:    &RemoteSources{SSH: RemoteSSH{KnownHosts: k.knownHost + "\ngit.example.net " + hostKey}},
		ExtraHosts: []ExtraHost{{Pattern: "s3.example.org", SendCredentials: true}, {Pattern: "minio.example.net", SendCredentials: true}},
	}
	if knownHostsWiden(stored, stored) || sendHostsWiden(stored, stored) {
		t.Error("the same settings move a credential")
	}
	if !knownHostsWiden(stored, more) || !sendHostsWiden(stored, more) {
		t.Error("a new pinned host or a new extra host with sendCredentials moves no credential")
	}
	if knownHostsWiden(more, stored) || sendHostsWiden(more, stored) {
		t.Error("removing a host moves a credential")
	}
	m := credentialMoves{ssh: true, s3: true}
	if !m.of(FieldSourcesSSHKey) || !m.of(FieldSourcesS3Secret) || m.of(FieldSourcesGCSKey) || m.of("/remote/password") {
		t.Errorf("%+v moves the wrong fields", m)
	}
}
