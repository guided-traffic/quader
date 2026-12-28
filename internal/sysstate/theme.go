package sysstate

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// KeyTheme is the system_state key of the theme an administrator set for the installation (api-and-ui.md R-UI-294).
const KeyTheme = "theme"

// FactoryTheme is the installation's theme while neither the configuration nor an administrator set one (config.FactoryTheme).
const FactoryTheme = config.FactoryTheme

// Themes answers the themes of the UI (R-UI-293), config.Themes: the preferences' theme (R-API-021) takes the same values.
func Themes() []string { return config.Themes() }

// ValidTheme reports whether v is one of [Themes].
func ValidTheme(v string) bool { return slices.Contains(Themes(), v) }

// Theme is the installation's theme (R-UI-294): the one the configuration declares (ui.default_theme, Declared), else the one an
// administrator stored, else [FactoryTheme]. It is the theme of every page whose reader chose none, and of every page without a
// signed-in reader.
type Theme struct {
	Theme    string
	Declared bool
}

// storedTheme is the value kept in system_state under [KeyTheme].
type storedTheme struct {
	Theme string `json:"theme"`
}

// readTheme reads the stored theme; one that was never set, or that this build does not know, is the factory theme.
func readTheme(ctx context.Context, qs *q.Queries) (string, error) {
	rows, err := qs.SystemStateRead(ctx, KeyTheme)
	if err != nil {
		return "", err
	}
	var v storedTheme
	if len(rows) == 1 {
		if err := json.Unmarshal([]byte(rows[0]), &v); err != nil {
			return "", fmt.Errorf("system_state %s is not a theme: %w", KeyTheme, err)
		}
	}
	if !ValidTheme(v.Theme) {
		return FactoryTheme, nil
	}
	return v.Theme, nil
}

// theme is the theme in force over the stored one: the configuration's declaration wins (api-and-ui.md R-API-037).
func (s *Store) theme(stored string) Theme {
	if s.o.DeclaredTheme != "" {
		return Theme{Theme: s.o.DeclaredTheme, Declared: true}
	}
	return Theme{Theme: stored}
}

// SetTheme stores the installation's theme (R-UI-294), writes system.theme_changed and notes the change in one transaction. A theme
// the configuration declares answers 409 managed_by_config and nothing changes; an unknown theme answers 422 with its pointer.
// Setting the stored theme changes nothing and writes no event; a pipeline's write marks the theme then too (terraform-provider.md
// R-TFP-013).
func (s *Store) SetTheme(ctx context.Context, c Caller, theme string) (Theme, error) {
	if s.o.DeclaredTheme != "" {
		return Theme{}, errs.E(errs.Conflict, errs.CodeManagedByConfig,
			"The installation's theme is declared in the configuration (ui.default_theme, the Helm value config.ui.default_theme) and is changed there.")
	}
	if !ValidTheme(theme) {
		return Theme{}, fieldErrors([]errs.FieldError{errs.NotOneOf("/theme", Themes()...)})
	}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := managed.MarkTx(ctx, qs, managed.Theme()); err != nil {
			return err
		}
		cur, err := readTheme(ctx, qs)
		if err != nil || cur == theme {
			return err
		}
		if err := write(ctx, qs, KeyTheme, storedTheme{Theme: theme}, c.Actor.ID); err != nil {
			return err
		}
		if err := s.o.Notifier.Notify(tx, cluster.AreaCache, ChangeVersion, map[string]string{"kind": ChangeKind}); err != nil {
			return err
		}
		return s.o.Recorder.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventThemeChanged, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "system", Name: "theme"},
			Details: mustJSON(map[string]any{"from": cur, "to": theme}),
		})
	})
	if err != nil {
		return Theme{}, err
	}
	return Theme{Theme: theme}, nil
}
