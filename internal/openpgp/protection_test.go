package openpgp

import (
	"bytes"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	"github.com/ProtonMail/go-crypto/openpgp/s2k"
)

// argon2Protected is an armored key protected with Argon2 at 7 passes, 3 lanes and 2^11 KiB, and the offset of those three octets in
// its binary packet stream, found by their values after the S2K type and salt.
func argon2Protected(t *testing.T) (body []byte, at int) {
	t.Helper()
	e := newEntity(t, "argon2", base.Add(-48*time.Hour), nil)
	cfg := &packet.Config{
		S2KConfig:  &s2k.Config{S2KMode: s2k.Argon2S2K, Argon2Config: &s2k.Argon2Config{NumberOfPasses: 7, DegreeOfParallelism: 3, Memory: 1 << 11}},
		AEADConfig: &packet.AEADConfig{},
	}
	if err := e.EncryptPrivateKeys([]byte("hunter2"), cfg); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := e.SerializePrivateWithoutSigning(&buf, nil); err != nil {
		t.Fatal(err)
	}
	body = buf.Bytes()
	for i := argon2SaltSize + 1; i+3 <= len(body); i++ {
		if body[i] == 7 && body[i+1] == 3 && body[i+2] == 11 && body[i-argon2SaltSize-1] == s2kTypeArgon2 {
			return body, i
		}
	}
	t.Fatal("the Argon2 parameters are not in the serialized key")
	return nil, 0
}

func armored(t *testing.T, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := armor.Encode(&buf, typePrivateKey, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return append(buf.Bytes(), '\n')
}

// TestR_DEB_015_AnArgon2ProtectionAboveTheBoundsIsRefusedBeforeItIsOpened: a key protected with Argon2 within the bounds opens with
// its passphrase; one whose protection asks for more memory, passes or lanes than a real key has is refused with the reason, before
// a byte of the derivation is allocated, even with the right passphrase.
func TestR_DEB_015_AnArgon2ProtectionAboveTheBoundsIsRefusedBeforeItIsOpened(t *testing.T) {
	body, at := argon2Protected(t)
	if _, err := ParseSecret(armored(t, body), []byte("hunter2"), base, Limits{}); err != nil {
		t.Fatalf("a key within the bounds: %v", err)
	}
	for _, tc := range []struct {
		name  string
		patch [3]byte
		want  string
	}{
		{"memory of 512 MiB", [3]byte{7, 3, 19}, "512 MiB of memory"},
		{"memory of 2 TiB", [3]byte{7, 3, 31}, "2 TiB of memory"},
		{"nine passes", [3]byte{9, 3, 11}, "9 passes"},
		{"seventeen lanes", [3]byte{7, 17, 11}, "17 lanes"},
	} {
		patched := bytes.Clone(body)
		copy(patched[at:], tc.patch[:])
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := ParseSecret(armored(t, patched), []byte("hunter2"), base, Limits{})
		runtime.ReadMemStats(&after)
		if !errors.Is(err, ErrUnsupportedKey) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
		if grown := after.TotalAlloc - before.TotalAlloc; grown > 16<<20 {
			t.Errorf("%s: the refusal allocated %d bytes", tc.name, grown)
		}
	}
}

func TestKibText(t *testing.T) {
	for exp, want := range map[byte]string{3: "8 KiB", 16: "64 MiB", 18: "256 MiB", 21: "2 GiB", 31: "2 TiB"} {
		if got := kibText(exp); got != want {
			t.Errorf("kibText(%d) = %q, want %q", exp, got, want)
		}
	}
}
