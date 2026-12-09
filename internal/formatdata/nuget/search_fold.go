package nuget

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// searchWords are the folded words of the parts of search_doc and of the fields of search_fields (R-NUGET-010, ha-and-helm.md
// Q-HA-511): the database's text search lowers ASCII letters only, so every word reaches it folded, each part bounded by cut.
type searchWords struct {
	ID, Title, Tags, Authors, Summary, Description string
}

// foldSearch folds the parts of a version. The ID's words are those of the ID as published (id.Tokens: split at ".", "-", "_" and
// where a capital follows a lower-case letter or a digit), so "NewtonsoftJson" is found by "json" (R-NUGET-010).
func foldSearch(declaredID, title, tags, authors, summary, description string) searchWords {
	w := func(s string) string { return cut(textfold.WordText(s)) }
	return searchWords{
		ID: w(id.Tokens(declaredID)), Title: w(title), Tags: w(tags), Authors: w(authors), Summary: w(summary), Description: w(description),
	}
}

// fields is search_fields: the words of each field a field term of a search reads (title:, tags:, author:, description:, summary:).
func (w searchWords) fields() (string, error) {
	b, err := json.Marshal(map[string]string{
		"title": w.Title, "tags": w.Tags, "authors": w.Authors, "description": w.Description, "summary": w.Summary,
	})
	return string(b), err
}

// FillSearchFields writes search_doc and search_fields of at most limit versions without search_fields (rows a step added the column
// to or cleared, as 00176 did when the words of an ID changed, or a fixture inserted by SQL), from their ID as published and their metadata, as InsertVersion writes them, and returns how many it
// wrote: the migration Job calls it until it returns fewer than limit (Q-HA-511).
func FillSearchFields(ctx context.Context, tx meta.Tx, limit int) (int, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	pending, err := qs.NuGetSearchFieldsPending(ctx, int32(min(limit, 1<<30))) //nolint:gosec // bounded above
	if err != nil || len(pending) == 0 {
		return 0, err
	}
	n := len(pending)
	p := q.NuGetSearchFieldsSetParams{
		VersionIds: make([]int64, n), IDWords: make([]string, n), BWords: make([]string, n), CWords: make([]string, n),
		DWords: make([]string, n), Fields: make([]string, n),
	}
	for i, r := range pending {
		var m rows.Metadata
		_ = json.Unmarshal(r.Metadata, &m) //nolint:errcheck // a column the ingestion wrote; an unreadable one gives no words
		w := foldSearch(r.DeclaredID, m.Title, strings.Join(m.Tags, " "), m.Authors, m.Summary, m.Description)
		fields, err := w.fields()
		if err != nil {
			return 0, err
		}
		p.VersionIds[i], p.IDWords[i], p.Fields[i] = r.VersionID, w.ID, fields
		p.BWords[i], p.CWords[i], p.DWords[i] = joinWords(w.Title, w.Tags), joinWords(w.Authors, w.Summary), w.Description
	}
	return n, qs.NuGetSearchFieldsSet(ctx, p)
}

func joinWords(a, b string) string { return strings.TrimSpace(a + " " + b) }
