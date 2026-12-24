package format

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"
)

func newIdentity(t *testing.T) *age.HybridIdentity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestR_BAK_027_RecipientsAndIdentities(t *testing.T) {
	a, b, other := newIdentity(t), newIdentity(t), newIdentity(t)
	recFile := "# escrow: vault/quader-backup\n\n" + a.Recipient().String() + "\n  " + b.Recipient().String() + "  \n" + a.Recipient().String() + "\n"
	rec, err := ParseRecipients(strings.NewReader(recFile))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{a.Recipient().String(), b.Recipient().String()}; !slices.Equal(rec.Keys(), want) {
		t.Fatalf("recipients = %v, want %v (comments and a repeated key skipped)", rec.Keys(), want)
	}

	t.Run("a file that is not a list of recipients is refused, and no line of it repeated", func(t *testing.T) {
		for _, bad := range []string{"", "# only a comment\n", "age1pq1notakey\n", a.String() + "\n"} {
			if _, err := ParseRecipients(strings.NewReader(bad)); err == nil || bad != "" && strings.Contains(err.Error(), strings.TrimSpace(bad)) {
				t.Errorf("%q: %v", bad, err)
			}
		}
		if _, err := ParseIdentities(strings.NewReader(a.Recipient().String())); err == nil || strings.Contains(err.Error(), "age1") {
			t.Errorf("a recipient as identity: %v (the message must not repeat the line)", err)
		}
	})

	t.Run("a classical X25519 key is refused with what to do, and not repeated", func(t *testing.T) {
		classical, err := age.GenerateX25519Identity()
		if err != nil {
			t.Fatal(err)
		}
		_, recErr := ParseRecipients(strings.NewReader(rec.Keys()[0] + "\n" + classical.Recipient().String()))
		_, idErr := ParseIdentities(strings.NewReader(classical.String()))
		for line, err := range map[string]error{classical.Recipient().String(): recErr, classical.String(): idErr} {
			if err == nil || !strings.Contains(err.Error(), "classical") || !strings.Contains(err.Error(), "age-keygen -pq (age 1.3 or newer)") ||
				strings.Contains(err.Error(), line) {
				t.Errorf("a classical key: %v", err)
			}
		}
	})

	plain := []byte("1\ta\n2\tb\n")
	var sealed bytes.Buffer
	w, err := rec.Encrypt(&sealed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed.Bytes(), plain) {
		t.Fatal("the encrypted file holds the plain bytes")
	}
	clientSide := ClientSideAge
	m := &Manifest{BackupID: "20261028T020000Z-7f3a", Encryption: Encryption{SSE: "AES256", ClientSide: &clientSide, Recipients: rec.Keys()}}

	t.Run("an identity of either recipient opens the file", func(t *testing.T) {
		for _, id := range []*age.HybridIdentity{a, b} {
			ids, err := ParseIdentities(strings.NewReader("# created: by age-keygen\n# public key: " + id.Recipient().String() + "\n" + id.String() + "\n"))
			if err != nil {
				t.Fatal(err)
			}
			if !ids.Opens(m) {
				t.Fatalf("%s does not open a backup encrypted to it", ids.Keys())
			}
			r, err := ids.Open(m, bytes.NewReader(sealed.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, plain) {
				t.Fatalf("round trip = %q, %v", got, err)
			}
		}
	})

	t.Run("another identity or none does not", func(t *testing.T) {
		ids, err := ParseIdentities(strings.NewReader(other.String()))
		if err != nil {
			t.Fatal(err)
		}
		if ids.Opens(m) {
			t.Fatal("an identity that is no recipient opens the backup")
		}
		if _, err := ids.Open(m, bytes.NewReader(sealed.Bytes())); err == nil {
			t.Fatal("another identity decrypted the file")
		}
		var none *Identities
		if none.Opens(m) {
			t.Fatal("no identity opens an encrypted backup")
		}
		if _, err := none.Open(m, bytes.NewReader(sealed.Bytes())); err == nil || !strings.Contains(err.Error(), ShortKeys(rec.Keys())) || len(err.Error()) > 300 {
			t.Fatalf("no identity: %v, want the recipients named", err)
		}
	})

	t.Run("a backup without client-side encryption needs no identity and is read as stored", func(t *testing.T) {
		var none *Identities
		pm := &Manifest{Encryption: Encryption{SSE: "AES256"}}
		if !none.Opens(pm) {
			t.Fatal("a plain backup needs no identity")
		}
		r, err := none.Open(pm, bytes.NewReader(plain))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := io.ReadAll(r); !bytes.Equal(got, plain) {
			t.Fatalf("plain = %q", got)
		}
	})

	t.Run("the manifest's record is checked", func(t *testing.T) {
		unknown := "gpg"
		for name, e := range map[string]Encryption{
			"age without recipients":    {SSE: "AES256", ClientSide: &clientSide},
			"recipients without age":    {SSE: "AES256", Recipients: rec.Keys()},
			"a scheme this build lacks": {SSE: "AES256", ClientSide: &unknown, Recipients: rec.Keys()},
		} {
			if len(e.validate()) == 0 {
				t.Errorf("%s passes", name)
			}
		}
		if errs := m.Encryption.validate(); len(errs) != 0 {
			t.Fatalf("a valid record: %v", errs)
		}
	})
}
