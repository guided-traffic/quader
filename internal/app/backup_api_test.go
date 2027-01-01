package app

import (
	"io"
	"log/slog"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/listing/fixture"
	"github.com/guided-traffic/quader/internal/config"
)

// The replica judges what the backups' screen says of a signature with the keys of its own configuration, and with none where it cannot
// read them.
func TestR_BAK_034_TheBackupsAPIKnowsTheTrustedKeysOfTheConfiguration(t *testing.T) {
	key, trusted := fixture.SigningKey(t)
	line := key.Public().String()
	for _, c := range []struct {
		name  string
		lines []string
		want  []string
	}{
		{"a trusted key", []string{line}, trusted.IDs()},
		{"none", nil, nil},
		{"a line that is no key", []string{line, "no key"}, nil},
	} {
		a := &App{cfg: &config.Config{}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		a.cfg.Backup.Signing.TrustedKeys = c.lines
		if got := a.backupAPI().TrustedKeyIDs; !slices.Equal(got, c.want) {
			t.Errorf("%s: trusts %v, want %v", c.name, got, c.want)
		}
	}
}
