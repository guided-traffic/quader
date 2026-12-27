package oidc

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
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

func TestR_AUTH_014_AReplicaWithoutTheAccountSaysWhatThatMeans(t *testing.T) {
	provider := config.AuthOIDC{Providers: map[string]config.AuthOIDCProvider{"corp": {}}}
	file := config.AuthBreakGlass{PasswordFile: "/x"}
	for _, tc := range []struct {
		name string
		auth config.Auth
		want string
	}{
		{"no way to sign in is a warning", config.Auth{BreakGlass: file}, "level=WARN"},
		{"a file nothing reads is named", config.Auth{OIDC: provider, BreakGlass: file}, "level=INFO"},
		{"a provider and no file say nothing", config.Auth{OIDC: provider}, ""},
	} {
		t.Run("R-AUTH-014 "+tc.name, func(t *testing.T) {
			var out bytes.Buffer
			s := &Service{o: Options{Auth: tc.auth}}
			(&BreakGlass{s: s, cfg: tc.auth.BreakGlass, log: slog.New(slog.NewTextHandler(&out, nil))}).logDisabled()
			if got := out.String(); !strings.Contains(got, tc.want) || (tc.want == "") != (got == "") {
				t.Fatalf("logged %q, want %q", got, tc.want)
			}
		})
	}
}
