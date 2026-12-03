package oidc

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
)

func TestR_AUTH_014_BreakGlassPasswordStatus(t *testing.T) {
	// mk is a replica whose password has generation 1; newest is the newest generation any replica has recorded.
	mk := func(cfg config.AuthBreakGlass, pw *password, newest int64) *Service {
		s := &Service{o: Options{Auth: config.Auth{BreakGlass: cfg}}}
		s.bg = &BreakGlass{cfg: cfg, pw: pw, gen: 1, ledger: &memLedger{last: newest}}
		return s
	}
	file := config.AuthBreakGlass{Enabled: true, PasswordFile: "/x"}
	for _, tc := range []struct {
		name string
		s    *Service
		want PasswordStatus
	}{
		{"disabled", mk(config.AuthBreakGlass{}, nil, 1), PasswordNotApplicable},
		{"enabled without a password file", mk(config.AuthBreakGlass{Enabled: true}, nil, 1), PasswordNotConfigured},
		{"a file whose rotated content is not usable", mk(file, nil, 1), PasswordUnusable},
		{"the newest password", mk(file, &password{}, 1), PasswordOK},
		{"a password another replica replaced", mk(file, &password{}, 2), PasswordSuperseded},
	} {
		t.Run("R-AUTH-014 "+tc.name, func(t *testing.T) {
			if got, err := tc.s.BreakGlassPassword(context.Background()); err != nil || got != tc.want {
				t.Fatalf("BreakGlassPassword() = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
