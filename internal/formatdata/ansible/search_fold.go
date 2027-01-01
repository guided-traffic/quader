package ansible

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The words the find of the package list matches (formats/ansible.md R-ANS-057, ha-and-helm.md Q-HA-511): the database's text search
// lowers ASCII letters only, so a row's search vector is built of words Quader folded, in three weights: the namespace and name (or the
// owner and name of a role) A, the tags B, the description C.

// CollectionSearch returns the folded words of a collection version's name ("namespace.name") and of the tags and the description of
// its collection_info.
func CollectionSearch(name string, collectionInfo json.RawMessage) (a, b, c string) {
	var info struct {
		Tags        json.RawMessage `json:"tags"`
		Description json.RawMessage `json:"description"`
	}
	_ = json.Unmarshal(collectionInfo, &info) //nolint:errcheck // a member that is no object gives no words
	return textfold.WordText(name), textfold.WordText(strings.Join(stringList(info.Tags), " ")), textfold.WordText(stringOf(info.Description))
}

// RoleSearch returns the folded words of a role's owner and name, of its tags and of its description.
func RoleSearch(owner, name string, tags []string, description string) (a, b, c string) {
	return textfold.WordText(owner + " " + name), textfold.WordText(strings.Join(tags, " ")), textfold.WordText(description)
}

// stringOf reads a JSON string; anything else gives "".
func stringOf(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// FillCollectionSearch writes the search vector of at most limit collection versions that hold none (rows a step added the column to
// or cleared, or a fixture inserted by SQL) and returns how many it wrote: the migration Job calls it until it returns 0 (Q-HA-511).
func FillCollectionSearch(ctx context.Context, tx meta.Tx, limit int) (int, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return 0, err
	}
	pending, err := qs.AnsibleCollectionSearchPending(ctx, int32(min(limit, 1<<30))) //nolint:gosec // bounded above
	if err != nil || len(pending) == 0 {
		return 0, err
	}
	n := len(pending)
	p := q.AnsibleCollectionSearchSetParams{
		RepoIds: make([]int64, n), Names: make([]string, n), Versions: make([]string, n),
		AWords: make([]string, n), BWords: make([]string, n), CWords: make([]string, n),
	}
	for i, r := range pending {
		p.RepoIds[i], p.Names[i], p.Versions[i] = r.RepoID, r.Name, r.Version
		p.AWords[i], p.BWords[i], p.CWords[i] = CollectionSearch(r.Name, r.CollectionInfo)
	}
	return n, qs.AnsibleCollectionSearchSet(ctx, p)
}

// FillRoleSearch writes the search vector of at most limit roles that hold none (rows a step added the column to or cleared, or a
// fixture inserted by SQL) and returns how many it wrote: the migration Job calls it until it returns 0 (Q-HA-511).
func FillRoleSearch(ctx context.Context, tx meta.Tx, limit int) (int, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return 0, err
	}
	pending, err := qs.AnsibleRoleSearchPending(ctx, int32(min(limit, 1<<30))) //nolint:gosec // bounded above
	if err != nil || len(pending) == 0 {
		return 0, err
	}
	n := len(pending)
	p := q.AnsibleRoleSearchSetParams{
		RepoIds: make([]int64, n), RoleIds: make([]string, n), AWords: make([]string, n), BWords: make([]string, n), CWords: make([]string, n),
	}
	for i, r := range pending {
		p.RepoIds[i], p.RoleIds[i] = r.RepoID, r.RoleID
		p.AWords[i], p.BWords[i], p.CWords[i] = RoleSearch(r.Owner, r.Name, stringList(r.Tags), r.Description)
	}
	return n, qs.AnsibleRoleSearchSet(ctx, p)
}
