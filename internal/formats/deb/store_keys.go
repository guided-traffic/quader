package deb

import "context"

// KeyStore is the part of the data port that reads the public keys of the local and virtual repositories (R-DEB-015 to R-DEB-018).
// The keys are the platform's custody (internal/repokeys, R-REPO-080), which the data port reads through; their management, rotation
// and journal are the custody's too. The format never sees a private key: the index build of the data port opens and signs with them
// (Q-ARCH-1503).
type KeyStore interface {
	// PublicCertificates returns the certificates signing-key.asc serves: the primary and, while one exists, the next key, as one armored
	// block, with the SHA-256 that is its ETag (R-DEB-018). An empty block: the repository has no key to serve.
	PublicCertificates(ctx context.Context, repoID int64) (armored []byte, sha256 [32]byte, err error)
}
