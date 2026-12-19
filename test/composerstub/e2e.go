package composerstub

import "github.com/guided-traffic/quader/internal/formats/composer/composertest"

// The registry of the e2e set composer (formats/composer.md R-COMPOSER-029, Q-COMPOSER-32): one package of one file, which the package the
// set uploads requires, so that Composer fetches it through the remote member of the virtual repository. Its vendor is not the uploaded
// package's, so no claim of the local member hides it (R-COMPOSER-019).
const (
	E2ERegistry = "packagist"
	E2EPackage  = "demo/e2e-hello"
	E2EVersion  = "1.0.0"
)

// E2EBody is the archive of E2EPackage: composer.json and src/Hello.php, a few hundred bytes, the same bytes on every start. Its
// composer.json names no version, as a forge's archive of a tag does not.
func E2EBody() []byte { return composertest.Archive(composertest.Spec{Name: E2EPackage}) }

// NewE2E makes the stub of the e2e set: the configuration's hosts, E2ERegistry with E2EPackage. Its entry states the archive's SHA-1 as
// shasum, as Drupal's entries do, so that the lock Composer writes on its first resolve already names the SHA-1 Quader stores.
func NewE2E(cfg Config) *Server {
	s := NewWith(cfg)
	s.SetRegistry(E2ERegistry, Registry{})
	s.SetPackage(E2ERegistry, E2EPackage, Version{Name: E2EPackage, Version: E2EVersion, Body: E2EBody(), Shasum: true})
	return s
}
