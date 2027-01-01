package apk

import (
	"crypto"
	"crypto/sha256"
	_ "embed" // the settings schema
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
)

// settingsSchema is the JSON Schema 2020-12 of the apk member of a repository document (R-ARCH-008, R-APK-016, R-APK-017). The
// repository service validates the member against it when a document is written, and GET /api/v1/formats serves it to the create form.
// The rules the schema cannot say (the keys parse, a remote has them) are the repository service's (internal/repository/validate_apk.go).
//
//go:embed settings.schema.json
var settingsSchema []byte

// Settings are the members of the apk member of a repository document.
type Settings struct {
	// UpstreamKeys are the upstream's public keys as PEM, "" for none (R-APK-016).
	UpstreamKeys string
	// Directories are the architecture directories of the upstream's tree a person named, nil for none: namedDirsOf says which are in
	// effect then (R-APK-017, Q-APK-108070).
	Directories []string
	// MirrorDirectories are those of them a mirror keeps whole (Q-APK-41).
	MirrorDirectories []string
}

// SettingsOf reads the apk member of a stored repository document (the raw JSON of the member, or nil). The service refuses a value the
// schema does not allow, so only a row written around the service can fail to parse; it yields no settings.
func SettingsOf(member json.RawMessage) Settings {
	var doc struct {
		UpstreamKeys *string  `json:"upstreamKeys"`
		Directories  []string `json:"directories"`
		Mirror       struct {
			Directories []string `json:"directories"`
		} `json:"mirror"`
	}
	if len(member) == 0 || json.Unmarshal(member, &doc) != nil {
		return Settings{}
	}
	out := Settings{Directories: doc.Directories, MirrorDirectories: doc.Mirror.Directories}
	if doc.UpstreamKeys != nil {
		out.UpstreamKeys = strings.TrimSpace(*doc.UpstreamKeys)
	}
	return out
}

// upstreamKeys are the parsed keys of a remote's settings and the SHA-256 of their text, which a stored index's record names (Q-APK-37).
type upstreamKeys struct {
	keys []adb.PublicKey
	sum  [32]byte
}

// keysOf parses apk.upstreamKeys. A remote without keys, or with keys that do not parse (only a row written around the service), verifies
// nothing: 502 apk_upstream_signature_invalid with the reason.
func keysOf(member json.RawMessage) (upstreamKeys, error) {
	text := SettingsOf(member).UpstreamKeys
	if text == "" {
		return upstreamKeys{}, signatureInvalid("the remote has no apk.upstreamKeys to verify the upstream's index with")
	}
	ks, err := adb.ParsePublicKeys([]byte(text))
	if err != nil {
		return upstreamKeys{}, signatureInvalid("apk.upstreamKeys do not parse: " + err.Error())
	}
	return upstreamKeys{keys: ks, sum: sha256.Sum256([]byte(text))}, nil
}

// all are the keys of every kind, for a v3 index; rsa the RSA keys, for a v2 index, which only RSA signs (R-APK-016).
func (u upstreamKeys) all() []crypto.PublicKey {
	out := make([]crypto.PublicKey, len(u.keys))
	for i, k := range u.keys {
		out[i] = k.Key
	}
	return out
}

func signatureInvalid(detail string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeAPKUpstreamSignatureInvalid, "The upstream's index is not stored or served: "+detail+".")
}

func sha256Of(b []byte) [32]byte { return sha256.Sum256(b) }

func hexOf(b []byte) string { return hex.EncodeToString(b) }
