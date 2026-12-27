package principal

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The users, groups and service accounts of the search field's suggestions (R-API-060 to R-API-062) and of the fields of the
// admin area that name a principal (R-UI-150): one statement each, ranked in the statement and cut at limit + 1, for a holder of
// identities:read, which the API checks before it asks (Q-API-272). Below the names that hold the text each statement answers those
// that are like it (textfold.LeastSimilarity, textfold.NearOf, Q-API-7500).

// UserSuggestion is a user as a suggestion names it.
type UserSuggestion struct {
	ID, Username, DisplayName string
	Disabled                  bool
	// AvatarSHA256 is the digest of the user's uploaded avatar, empty for none.
	AvatarSHA256 string
	// Origin is how the account came to exist; system is the local administrator, whose name a screen translates.
	Origin string
}

// GroupSuggestion is a group as a suggestion names it.
type GroupSuggestion struct {
	Name, Description string
}

// SuggestUsers returns at most limit users of which every term is part of the username or of the display name in any case, best
// first, and whether another one matches. text is the folded text (textfold.Fold), terms its parts between white space.
func (m *Manager) SuggestUsers(ctx context.Context, text string, terms []string, limit int) ([]UserSuggestion, bool, error) {
	var out []UserSuggestion
	patterns := make([]string, len(terms))
	for i, t := range terms {
		patterns[i] = textfold.Pattern(t)
	}
	err := m.db.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).SearchUsers(ctx, q.SearchUsersParams{
			Terms: terms, Patterns: patterns, Text: text, TextPattern: textfold.Pattern(text), Least: textfold.LeastSimilarity(text), Swaps: textfold.NearOf(text).Swaps, MaxRows: int32(min(limit, 100) + 1), //nolint:gosec // bounded
		})
		if err != nil {
			return err
		}
		out = make([]UserSuggestion, 0, len(rows))
		for _, r := range rows {
			out = append(out, UserSuggestion{ID: r.ID, Username: r.Username, DisplayName: r.DisplayName.String, Disabled: r.Disabled, AvatarSHA256: r.AvatarSha256, Origin: r.Origin})
		}
		return nil
	})
	if err != nil {
		return nil, false, DBErr("principal.SuggestUsers", err)
	}
	return out[:min(limit, len(out))], len(out) > limit, nil
}

// SuggestGroups returns at most limit groups of which every folded term is part of the name, best first, and whether
// another one matches.
func (m *Manager) SuggestGroups(ctx context.Context, text string, terms []string, limit int) ([]GroupSuggestion, bool, error) {
	var out []GroupSuggestion
	err := m.db.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).SearchGroups(ctx, q.SearchGroupsParams{
			Terms: terms, Text: text, Least: textfold.LeastSimilarity(text), Swaps: textfold.NearOf(text).Swaps, MaxRows: int32(min(limit, 100) + 1), //nolint:gosec // bounded
		})
		if err != nil {
			return err
		}
		out = make([]GroupSuggestion, 0, len(rows))
		for _, r := range rows {
			out = append(out, GroupSuggestion{Name: r.Name, Description: r.Description})
		}
		return nil
	})
	if err != nil {
		return nil, false, DBErr("principal.SuggestGroups", err)
	}
	return out[:min(limit, len(out))], len(out) > limit, nil
}

// ServiceAccountSuggestion is a service account as a suggestion names it.
type ServiceAccountSuggestion struct {
	// Name is the stored name, <project>/<name> for an account of a project.
	Name, Description string
	// Project is the account's project, empty for an instance-wide one.
	Project string
}

// SuggestServiceAccounts returns at most limit active service accounts of which every folded term is part of the name,
// best first, and whether another one matches.
func (m *Manager) SuggestServiceAccounts(ctx context.Context, text string, terms []string, limit int) ([]ServiceAccountSuggestion, bool, error) {
	var out []ServiceAccountSuggestion
	err := m.db.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).SearchServiceAccounts(ctx, q.SearchServiceAccountsParams{
			Terms: terms, Text: text, Least: textfold.LeastSimilarity(text), Swaps: textfold.NearOf(text).Swaps, MaxRows: int32(min(limit, 100) + 1), //nolint:gosec // bounded
		})
		if err != nil {
			return err
		}
		out = make([]ServiceAccountSuggestion, 0, len(rows))
		for _, r := range rows {
			out = append(out, ServiceAccountSuggestion{Name: r.Name, Description: r.Description, Project: r.ProjectKey})
		}
		return nil
	})
	if err != nil {
		return nil, false, DBErr("principal.SuggestServiceAccounts", err)
	}
	return out[:min(limit, len(out))], len(out) > limit, nil
}

// TokenSuggestion is a token as the audit log's search names it (R-UI-037): what identifies it to a reader, never its value.
type TokenSuggestion struct {
	ID, Type, Description, Hint string
	// OwnerKind and OwnerName are the owner's principal: a user's username or a service account's stored name.
	OwnerKind, OwnerName string
	// TechnicalToken is the name of the technical token a service-account token is a secret of, empty for a personal token.
	TechnicalToken string
	// State is active, expired or revoked.
	State string
}

// SuggestTokens returns at most limit personal and service-account tokens of which every term is part of the description, the hint,
// the owner's name or the technical token's name, or whose hint begins value, active ones first, and whether another one matches.
// value is the text as typed (a token's value has capitals), text the folded text (textfold.Fold), terms its parts between white space.
// The caller holds tokens:read, which the API checks.
func (m *Manager) SuggestTokens(ctx context.Context, value, text string, terms []string, limit int) ([]TokenSuggestion, bool, error) {
	var out []TokenSuggestion
	patterns := make([]string, len(terms))
	for i, t := range terms {
		patterns[i] = textfold.Pattern(t)
	}
	maxRows := int32(min(limit, 100) + 1) //nolint:gosec // at most 101
	err := m.db.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).SearchTokens(ctx, q.SearchTokensParams{
			Value: value, Text: text, Terms: terms, Patterns: patterns, Least: textfold.LeastSimilarity(text), Swaps: textfold.NearOf(text).Swaps, MaxRows: maxRows,
		})
		if err != nil {
			return err
		}
		out = make([]TokenSuggestion, 0, len(rows))
		for _, r := range rows {
			out = append(out, TokenSuggestion{
				ID: r.ID, Type: r.Type, Description: r.Description, Hint: r.Hint, OwnerKind: r.OwnerKind, OwnerName: r.OwnerName,
				TechnicalToken: r.TechnicalToken, State: r.State,
			})
		}
		return nil
	})
	if err != nil {
		return nil, false, DBErr("principal.SuggestTokens", err)
	}
	return out[:min(limit, len(out))], len(out) > limit, nil
}
