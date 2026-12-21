package archtest

import "testing"

// R-REPO-080: a format's code holds no private key (Q-ARCH-1503). The fixture's format package imports the custody and holds an ECDSA key
// in a field (a map of slices of pointers), an Ed25519 key as a parameter, an RSA key as a call's result, the custody's opened key and an
// opened OpenPGP key and a field named Secret of bytes, and its port hands it a crypto.Signer directly and inside a struct; a format that signs through a crypto.Signer its
// allowed port method hands it and reads public keys, a format's test double and a data port that holds keys pass, and a stale allowance
// is named. The fixture takes milliseconds; the current tree shares the typed load of the module with the other checks of the package.
func TestR_REPO_080_NoFormatHoldsAPrivateKey(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "formatkeys"))
		if err != nil {
			t.Fatal(err)
		}
		allowed := map[string]string{
			"internal/formats/good.Port.Signers": "the fixture's writer takes a crypto.Signer",
			"internal/formats/good.Port.Gone":    "a stale allowance",
		}
		vs := CheckFormatKeys("example.test/fix", pkgs, allowed)
		for _, v := range vs {
			if v.Rule != formatKeysRule {
				t.Errorf("violation %s", v)
			}
		}
		wantNamed(t, vs,
			"internal/formats/bad internal/repokeys",
			"internal/formats/bad/bad.go crypto/ecdsa.PrivateKey",
			"internal/formats/bad/bad.go crypto/ed25519.PrivateKey",
			"internal/formats/bad/bad.go crypto/rsa.PrivateKey",
			"internal/formats/bad/custody.go internal/openpgp.Key",
			"internal/formats/bad/custody.go internal/repokeys.SigningKey",
			"internal/formats/bad/custody.go field Secret",
			"internal/formats/bad.Port.Signer crypto.Signer",
			"internal/formats/bad.Port.Keys crypto.Signer",
			"internal/formats/good.Port.Gone",
		)
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckFormatKeys(module, pkgs, FormatSignersAllowed))
	})
}
