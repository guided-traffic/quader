package rows

import (
	"context"
	"encoding/json"
	"time"
)

// The documentation of a collection version (R-ANS-033 to R-ANS-036): the neutral form every source is turned into and every output is
// rendered from. The generator (internal/formats/ansible/docgen) builds a [DocSet] from an archive, the upstream parser
// (internal/formats/ansible/galaxydoc) from a docs-blob document, the data port from its rows; the protocol document, the tree, an entry
// and a file are rendered from it.

// The sources of a [DocSet] (the column ansible_version_docs.source).
const (
	DocSourceGenerated = "generated"
	DocSourceUpstream  = "upstream"
)

// The formats of a [DocFile] (the column ansible_doc_files.format): Markdown that quader generated from an archive, or the HTML an
// upstream sent, which is untrusted and sanitized on every serving (R-ANS-039).
const (
	DocFormatMarkdown = "markdown"
	DocFormatHTML     = "html"
	// DocFormatText is a changelog in reStructuredText, shown as the text it is and not rendered (R-ANS-053).
	DocFormatText = "text"
)

// ChangelogFile is the name the changelog of a version has among the files of its documentation (R-ANS-053): no file of docs/ can have it,
// since those end in .md.
const ChangelogFile = "changelog"

// The states of the documentation of a version (R-ANS-033).
const (
	DocAvailable   = "available"
	DocPending     = "pending"
	DocUnavailable = "unavailable"
	DocNone        = "none"
)

// The states of a fetch row of a remote version (the column ansible_doc_fetches.state).
const (
	DocFetchQueued      = "queued"
	DocFetchUnavailable = "unavailable"
	DocFetchNone        = "none"
)

// The reasons a documentation is unavailable (the column ansible_doc_fetches.reason).
const (
	DocReasonUpstreamError   = "upstream_error"
	DocReasonTooLarge        = "too_large"
	DocReasonInvalidDocument = "invalid_document"
)

// The bounds of the documentation of a version that the rows and the operations share (R-ANS-031, R-ANS-033, R-ANS-036).
const (
	MaxDocWarnings   = 100
	MaxDocSearchText = 4 << 10
	// MaxDocNameLength is the longest name of an entry or a file, in bytes (the CHECKs of migration ansible_doc_tables).
	MaxDocNameLength        = 256
	MaxDocFiles             = 64
	MaxDocEntriesPerVersion = 5000
	// MaxDocFragments and MaxDocFragmentBytes bound the fragments of a version kept for the entries of other collections (R-ANS-063).
	MaxDocFragments        = 1000
	MaxDocFragmentBytes    = 4 << 20
	MaxDocEntryBytes       = 1 << 20
	MaxDocSearchTerms      = 8
	MaxDocSearchTermLength = 64
	MinDocQueryLength      = 2
	MaxDocQueryLength      = 512
)

// DocSet is the documentation of one version in the one form every source is turned into (generated from an archive, parsed from an
// upstream's docs-blob, read from the rows) and every output is rendered from. It is bounded by R-ANS-031 before it is built.
type DocSet struct {
	// Source is [DocSourceGenerated] or [DocSourceUpstream].
	Source string
	// Generator is docgen.Version for a generated set, 0 for an upstream's.
	Generator int
	// Readme is the README, nil when there is none.
	Readme *DocFile
	// Files are the Markdown files of docs/, at most [MaxDocFiles], in name order.
	Files   []DocFile
	Entries []DocEntry
	// Truncated says that a bound cut entries or files off.
	Truncated bool
	// Warnings are at most [MaxDocWarnings].
	Warnings []DocWarning
	// MoreWarnings counts the warnings left out beyond [MaxDocWarnings]; the import task reports them in one last message.
	MoreWarnings int
	// Changelog is the changelog the generator read from the archive, nil when it holds none (R-ANS-053). It is stored apart from the other
	// rows (ansible_changelogs), because a remote's comes with the archive and its other rows with the upstream's docs-blob.
	Changelog *DocChangelog
	// Fragments are the collection's documentation fragments, which the entries of other collections take over (R-ANS-063). They are stored
	// with the changelog, for the same reason, and are no part of the set a read returns.
	Fragments []DocFragment
}

// DocFragment is one attribute of a documentation fragment, shaped as an entry's documentation is: options, attributes, notes,
// requirements and seealso. Name is the fragment's name without the collection, Attribute the attribute of its class.
type DocFragment struct {
	Name, Attribute string
	Doc             json.RawMessage
}

// RoleSpecs are the argument specs of a role of a collection as the documentation shows them (R-ANS-052): the short description, the
// document in the form of a role's DocEntry.Doc, and the words the role is found by. Refused is the warning's code of specs that could not
// be read, "" else; such a role has nothing but its name beside it.
type RoleSpecs struct {
	Name, Short string
	Doc         json.RawMessage
	SearchText  string
	Refused     string
}

// ArchiveTexts is what is read of an archive in the local and the remote class alike, beside a local version's documentation: the
// changelog, nil for none (R-ANS-053), and the fragments (R-ANS-063). Roles are the argument specs of a remote's roles, whose documentation
// is the upstream's and has no entry points; a local version's roles have theirs in their entries, and Roles names those whose specs could
// not be read (R-ANS-052).
type ArchiveTexts struct {
	Changelog *DocChangelog
	Fragments []DocFragment
	Roles     []RoleSpecs
}

// ArchiveTexts are the texts of the set that both classes keep.
func (d DocSet) ArchiveTexts() ArchiveTexts {
	t := ArchiveTexts{Changelog: d.Changelog, Fragments: d.Fragments}
	for _, e := range d.Entries {
		if e.OptionsRefused != "" {
			t.Roles = append(t.Roles, RoleSpecs{Name: e.Name, Refused: e.OptionsRefused})
		}
	}
	return t
}

// Empty reports whether a set holds no README, no file and no entry: the archive was read and yields no documentation. Its row is stored
// with the generator's version, so the reindex does not read the archive again, and is read as no documentation (Q-ANS-167).
func (d DocSet) Empty() bool { return d.Readme == nil && len(d.Files) == 0 && len(d.Entries) == 0 }

// TextBytes is the size of the texts of the set that a document is rendered from.
func (d DocSet) TextBytes() int64 {
	n := 0
	if d.Readme != nil {
		n += len(d.Readme.Body)
	}
	for _, f := range d.Files {
		n += len(f.Body)
	}
	for _, e := range d.Entries {
		n += len(e.Doc) + len(e.ReadmeMD) + len(e.ReadmeHTML)
	}
	for _, f := range d.Fragments {
		n += len(f.Doc)
	}
	return int64(n)
}

// DocChangelog is the changelog of a version (R-ANS-053): the member of the archive it was read from, its format ([DocFormatMarkdown] for
// changelogs/changelog.yaml rendered by the generator and for a CHANGELOG.md, [DocFormatText] for a CHANGELOG.rst), the body, and whether a
// bound cut it.
type DocChangelog struct {
	Source, Format, Body string
	Truncated            bool
}

// DocFile is the README or a Markdown file of docs/. Format is [DocFormatMarkdown] for a generated set and [DocFormatHTML] for an
// upstream's.
type DocFile struct{ Name, Format, Body string }

// DocEntry is one content item: a module, a plugin of any type, or a role.
type DocEntry struct {
	// Type is the Galaxy's content_type and Name its content_name.
	Type, Name, ShortDescription string
	// HasDocs says that Doc is set.
	HasDocs bool
	// Doc is doc_strings in the Galaxy form of R-ANS-035; nil when HasDocs is false.
	Doc json.RawMessage
	// ReadmeMD and ReadmeHTML are set for roles: the generated source, or the upstream's HTML as received.
	ReadmeMD, ReadmeHTML string
	// SearchText is at most [MaxDocSearchText] bytes, built by the producer (R-ANS-033).
	SearchText string
	// OptionsRefused is the warning's code of a role's argument specs that could not be read, "" else (R-ANS-052).
	OptionsRefused string
}

// DocWarning is something the generator or the parser left out, with the member it concerned.
type DocWarning struct{ Path, Code, Message string }

// DocState is the state of the documentation of a version as the screens and the operations report it (R-ANS-033).
type DocState struct {
	// State is one of the Doc* states, Reason one of the DocReason* values or "", Source [DocSourceGenerated], [DocSourceUpstream] or "".
	State, Reason, Source string
	// NoneKnown says that the state none is a recorded answer (a fetch row that is younger than an hour said the upstream has no
	// documentation, or the version document names no usable address), so a request for the route does not ask the upstream again.
	NoneKnown bool
	// RetryDue says that the state unavailable has the reason upstream_error and was recorded more than an hour ago, the life of the
	// other fetch rows: the next fill of the version document queues the fetch again (R-ANS-042).
	RetryDue  bool
	Entries   int
	Truncated bool
	BuiltAt   time.Time
}

// DocQuery is a validated search (R-ANS-036): 1 to [MaxDocSearchTerms] terms of 1 to [MaxDocSearchTermLength] letters or digits, never
// raw text. The API builds it; the data port never sees the text a caller sent.
type DocQuery struct{ Terms []string }

// DocFileHead is a file in the tree: its name and title.
type DocFileHead struct{ Name, Title string }

// DocEntryHead is an entry in the tree.
type DocEntryHead struct {
	Type, Name, ShortDescription string
	HasDocs                      bool
}

// DocTree is the tree before grouping: the entries and the file titles that match, with the counts before the query (R-ANS-036).
type DocTree struct {
	State   DocState
	Files   []DocFileHead
	Entries []DocEntryHead
	// CountBeforeQuery is the number of entries before q filtered them; with no query it is len(Entries).
	CountBeforeQuery int
	// Counts are the entries per type before q.
	Counts map[string]int
	// Warnings are the stored warnings of the version.
	Warnings []DocWarning
}

// DocsReader is the optional interface of an [ArchiveReader] that also generates the documentation of an archive (R-ANS-034): the reindex
// asks for it through the data port's RebuildDocs. The format implements it over the blob store and the generator.
type DocsReader interface {
	ReadDocs(ctx context.Context, ref ArchiveRef) (DocSet, error)
}

// ArchiveTextsReader is the optional interface of an [ArchiveReader] that reads only the changelog, the fragments and the roles' argument
// specs of an archive (R-ANS-053, R-ANS-063, R-ANS-052): the reindex of a remote repository asks for it, whose other documentation is the upstream's.
type ArchiveTextsReader interface {
	ReadArchiveTexts(ctx context.Context, ref ArchiveRef) (ArchiveTexts, error)
}

// DocVersionKey names the documentation of one version of a collection in one repository: what the search across collections reads
// (R-ANS-058).
type DocVersionKey struct {
	RepoID        int64
	Name, Version string
}

// DocHit is an entry the search across collections found (R-ANS-058): its version, its type and name, its short description, and its tier
// (0 the name equals the text, 1 it starts with it, 2 it holds it, 3 a match of the text's words elsewhere, 4 and above the name holds
// the similar word at that place less 4, Q-ANS-20240).
type DocHit struct {
	DocVersionKey
	Type, Entry, ShortDescription string
	Tier                          int
	// Deprecated says that the collection is deprecated in its repository, with the message its deprecation holds ("" for none) (R-ANS-060).
	Deprecated         bool
	DeprecationMessage string
}

// DocTierWords is the last tier of a hit that holds the words of the text; the similar names come after it.
const DocTierWords = 3

// DocSearch asks the search across collections for one page (R-ANS-058): the versions to read, the whole text lower-cased, its
// to_tsquery text of folded prefix words (textfold.PrefixQuery), the hit after which the page starts (nil for the first), and the rows to answer.
// With Similar, the words of the vocabulary most like the text, the page holds the entries whose name holds one of them and which do not
// match Query (Q-ANS-20240).
type DocSearch struct {
	Versions []DocVersionKey
	Text     string
	Query    string
	Similar  []string
	After    *DocHit
	Limit    int
}
