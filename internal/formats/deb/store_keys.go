package deb

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// KeyStore is the part of the data port that reads the signing keys of the local and virtual repositories (R-DEB-015 to R-DEB-018).
// The keys are the platform's custody (internal/repokeys, R-REPO-080), which the data port reads through; their management, rotation
// and journal are the custody's too. The format plug-in never sees a private key: SigningKeys is read by the index build, not by a
// handler, and returns the opened secret for one signing call.
type KeyStore interface {
	// PublicCertificates returns the certificates signing-key.asc serves: the primary and, while one exists, the next key, as one armored
	// block, with the SHA-256 that is its ETag (R-DEB-018). An empty block: the repository has no key to serve.
	PublicCertificates(ctx context.Context, repoID int64) (armored []byte, sha256 [32]byte, err error)
	// SigningKeys returns the keys that sign a build: the primary and, while one exists, the next key, with the secret opened (Debian
	// co-signs, R-DEB-017). An empty list is the build's failure no_signing_key (R-DEB-016).
	SigningKeys(ctx context.Context, repoID int64) ([]rows.SigningKey, error)
}
