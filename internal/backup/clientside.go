package backup

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/backup/format"
)

// RequireIdentity is the check of restore and verify for a backup encrypted client-side (R-BAK-027): one of the identities of
// --identity-file is one of the recipients the manifest names. Otherwise it is exit 6, naming the recipients' keys, so the
// operator knows which identity to take from escrow. A backup without client-side encryption needs none.
func RequireIdentity(m *format.Manifest, ids *format.Identities) error {
	if ids.Opens(m) {
		return nil
	}
	want := strings.Join(m.Encryption.Recipients, ", ")
	if ids == nil {
		return Failf(ExitPrecondition, CodeIdentityMismatch,
			"backup %s is encrypted to the age recipients %s: give the identity of one of them with --identity-file (R-BAK-027)", m.BackupID, want)
	}
	return Failf(ExitPrecondition, CodeIdentityMismatch,
		"backup %s is encrypted to the age recipients %s; the identity of --identity-file is %s, none of them (R-BAK-027)",
		m.BackupID, want, strings.Join(ids.Keys(), ", "))
}

// LoadIdentities reads the file of --identity-file; a file that holds no age identity is a usage error (exit 2). An empty path
// is no identity.
func LoadIdentities(path string) (*format.Identities, error) {
	if path == "" {
		return nil, nil
	}
	ids, err := format.LoadIdentities(path)
	if err != nil {
		return nil, Fail(ExitUsage, CodeConfig, fmt.Errorf("--identity-file %s: %w", path, err))
	}
	return ids, nil
}
