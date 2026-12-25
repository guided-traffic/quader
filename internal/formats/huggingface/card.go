package huggingface

import (
	"context"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/yamlscan"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The model card (R-HF-018, R-HF-019): the file README.md of a commit, a YAML front matter of facts and a Markdown body. A remote holds
// it with the commit: every background download of a commit fetches it, optionally (Q-HF-47, Q-HF-60), and the version's README answer
// is its body. A model the remote does not hold shows the card the upstream serves (catalogue_card.go). Of the front matter the plain
// view shows the licence, and the base model and the task of a model, the tasks and the rows of a dataset (R-HF-047); the rest stays the
// upstream's.

const (
	// CardFile is the model card's path in a commit.
	CardFile = "README.md"
	// MaxCardBytes bounds a card a remote fetches with a commit and the screens read: a card is kilobytes, a few reach hundreds of KB;
	// a larger one is neither fetched ahead nor shown, and the renderer cuts what it shows at ui.readme.max_source_bytes.
	MaxCardBytes = 1 << 20
	// maxFrontMatterBytes and maxFrontMatterNodes bound the front matter whose facts are read; a larger one gives no facts (Q-HF-3640).
	// A dataset's card lists the features and the splits of each configuration, some 8 bytes a node: GLUE's eleven are 35 KB.
	maxFrontMatterBytes = 512 << 10
	maxFrontMatterNodes = 100_000
	// maxFactBytes bounds one value of a fact, maxFactValues the values of a list.
	maxFactBytes  = 256
	maxFactValues = 16
)

// frontMatterLine is the line that opens and closes a front matter.
const frontMatterLine = "---"

// splitCard splits a model card into its front matter and its body. A front matter is a line "---" first (after an optional byte
// order mark) up to the next line "---"; the body is what follows that line. A card without one, or whose first "---" is never closed,
// is all body and has no front matter (ok false). A delimiter line may end in spaces and a carriage return.
func splitCard(text string) (front, body string, ok bool) {
	first, after, more := strings.Cut(strings.TrimPrefix(text, "\uFEFF"), "\n")
	if !more || !isDelimiter(first) {
		return "", text, false
	}
	for at := 0; ; {
		line, next, found := strings.Cut(after[at:], "\n")
		if isDelimiter(line) {
			return after[:at], next, true
		}
		if !found {
			return "", text, false
		}
		at += len(line) + 1
	}
}

// isDelimiter reports whether a line is "---", trailing spaces, tabs and a carriage return aside.
func isDelimiter(line string) bool { return strings.TrimRight(line, " \t\r") == frontMatterLine }

// cardText is the body of a card as the README answer shows it: the front matter stripped, the text valid UTF-8.
func cardText(text string) string {
	_, body, _ := splitCard(text)
	return strings.ToValidUTF8(body, "\uFFFD")
}

// cardFacts are what the plain view shows of a card's front matter: the licence, a model's base models and task (R-HF-019), a dataset's
// tasks and size category (R-HF-047).
type cardFacts struct {
	Licenses     []string
	BaseModels   []string
	Task         string
	Tasks        []string
	SizeCategory string
}

// sizeCategory reports whether v is a value of a dataset card's size_categories that the Hub offers, the number of rows of the dataset
// (R-HF-047).
func sizeCategory(v string) bool {
	switch v {
	case "n<1K", "1K<n<10K", "10K<n<100K", "100K<n<1M", "1M<n<10M", "10M<n<100M", "100M<n<1B", "1B<n<10B", "10B<n<100B", "100B<n<1T", "n>1T":
		return true
	}
	return false
}

// readCardFacts reads the facts of a card's front matter: license (a name, or a list of them; "other" is replaced by license_name
// where the card names one); of a model's card base_model (a model ID or a list of them) and pipeline_tag, of a dataset's
// task_categories (a list) and size_categories, its first value of the Hub's set. The front matter is decoded into a node tree, never
// into Go values, and walked, not interpreted: one larger than maxFrontMatterBytes, of more than maxFrontMatterNodes nodes, with an
// anchor, an alias, an explicit tag or a merge key, or that is no mapping gives no facts. A value that is no short printable text is
// left out; a list keeps its first maxFactValues. The tree is charged to the request's memory guard before it is built (R-ARCH-005,
// Q-HF-3640); the error is the guard's refusal alone.
func readCardFacts(ctx context.Context, front string, t repoType) (cardFacts, error) {
	if len(front) > maxFrontMatterBytes {
		return cardFacts{}, nil
	}
	ind := yamlscan.Indicators([]byte(front))
	if ind > maxFrontMatterNodes { // each begins a node
		return cardFacts{}, nil
	}
	release, err := workmem.Charge(ctx, yamlscan.TreeCost(len(front), ind))
	if err != nil {
		return cardFacts{}, err
	}
	defer release()
	return factsOfMembers(frontMatter(front), t), nil
}

// factsOfMembers are the facts of a front matter's members, none for nil.
func factsOfMembers(members map[string]*yaml.Node, t repoType) cardFacts {
	var f cardFacts
	f.Licenses = factValues(members["license"])
	if len(f.Licenses) == 1 && strings.EqualFold(f.Licenses[0], "other") {
		if name := factValues(members["license_name"]); len(name) == 1 {
			f.Licenses = name
		}
	}
	if t == typeDataset {
		f.Tasks = factValues(members["task_categories"])
		for _, c := range factValues(members["size_categories"]) {
			if sizeCategory(c) {
				f.SizeCategory = c
				break
			}
		}
		return f
	}
	for _, m := range factValues(members["base_model"]) {
		if ValidID(m) {
			f.BaseModels = append(f.BaseModels, m)
		}
	}
	if task := factValues(members["pipeline_tag"]); len(task) == 1 {
		f.Task = task[0]
	}
	return f
}

// frontMatter decodes a front matter into its top-level members, the first of a key that is written twice; nil for a front matter that
// gives no facts (readCardFacts).
func frontMatter(front string) map[string]*yaml.Node {
	if front == "" {
		return nil
	}
	var root yaml.Node
	if yaml.Unmarshal([]byte(front), &root) != nil || !plainTree(&root) {
		return nil
	}
	top := &root
	if top.Kind == yaml.DocumentNode && len(top.Content) == 1 {
		top = top.Content[0]
	}
	if top.Kind != yaml.MappingNode {
		return nil
	}
	members := map[string]*yaml.Node{}
	for i := 0; i+1 < len(top.Content); i += 2 {
		k := top.Content[i]
		if _, seen := members[k.Value]; k.Kind == yaml.ScalarNode && !seen {
			members[k.Value] = top.Content[i+1]
		}
	}
	return members
}

// plainTree reports whether a node tree is within maxFrontMatterNodes and uses no anchor, alias, explicit tag or merge key, so that
// the parser's own expansion rules are never relied on.
func plainTree(root *yaml.Node) bool {
	nodes := 0
	var walk func(n *yaml.Node) bool
	walk = func(n *yaml.Node) bool {
		if nodes++; nodes > maxFrontMatterNodes {
			return false
		}
		if n.Kind == yaml.AliasNode || n.Anchor != "" || n.Style&yaml.TaggedStyle != 0 || (n.Kind == yaml.ScalarNode && n.Tag == "!!merge") {
			return false
		}
		for _, c := range n.Content {
			if !walk(c) {
				return false
			}
		}
		return true
	}
	return walk(root)
}

// factValues reads a fact: a scalar, or a sequence of scalars, each a short printable text; nil for anything else.
func factValues(n *yaml.Node) []string {
	if n == nil {
		return nil
	}
	one := func(s *yaml.Node) (string, bool) {
		v := strings.TrimSpace(s.Value)
		if s.Kind != yaml.ScalarNode || s.Tag == "!!null" || v == "" || len(v) > maxFactBytes || !utf8.ValidString(v) || !printable(v) {
			return "", false
		}
		return v, true
	}
	switch n.Kind {
	case yaml.ScalarNode:
		if v, ok := one(n); ok {
			return []string{v}
		}
	case yaml.SequenceNode:
		var out []string
		for _, c := range n.Content {
			if v, ok := one(c); ok && len(out) < maxFactValues {
				out = append(out, v)
			}
		}
		return out
	}
	return nil
}

// printable reports whether s holds no control character.
func printable(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// cardEntry is the commit's card in its listing: a file README.md of at most MaxCardBytes; ok false for a commit without one.
func cardEntry(l *Listing) (Entry, bool) {
	e, ok := l.Find(CardFile)
	if !ok || !e.IsFile() || e.FileSize() > MaxCardBytes {
		return Entry{}, false
	}
	return e, true
}

// withCard adds the commit's card to a probe of the commit (Q-HF-47); the background download fetches it beside the files a client asked
// for, and a card the upstream fails to serve fails none of them (ProbeContent, Q-HF-60).
func withCard(p formats.Probe, l *Listing, id string) formats.Probe {
	if _, ok := cardEntry(l); !ok || len(p.Files) >= formats.ProbeFilesListed {
		return p
	}
	card := FilePath(id, l.Commit, CardFile)
	for _, f := range p.Files {
		if f.Path == card {
			return p
		}
	}
	p.Files = append(p.Files, formats.Path{Path: card})
	return p
}

// storedCard reads the card of a stored commit through the data port: its text, ok false when the commit holds no card within
// MaxCardBytes. A card that cannot be read is none: the version's page shows without it.
func storedCard(ctx context.Context, st Store, versionID int64, id, commit string) (string, bool) {
	body, found, err := st.File(ctx, versionID, FilePath(id, commit, CardFile), MaxCardBytes)
	if err != nil || !found || body == nil {
		return "", false
	}
	return string(body), true
}
