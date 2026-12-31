package edge

import (
	"encoding/hex"
	"net/url"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/items"
)

// Links builds the absolute URLs a description carries from the public base URL
// (R-ARCH-007: content links come from one place). Base is the base URL the
// request's endpoint resolved (httpserver.InfoFrom(ctx).BaseURL).
type Links struct {
	Base string
	// Files answers the base URL, without a trailing slash, of the endpoint that serves the repository's raw file addresses, "" where
	// none can be named (endpoints.md Q-EP-65420); nil where the request's own serves them.
	Files func(qname.Repo) string
}

func (l Links) base() string { return strings.TrimSuffix(l.Base, "/") }

// escapePath percent-encodes every segment of a canonical path.
func escapePath(p string) string {
	if p == "" {
		return ""
	}
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

// File is the URL of a file or folder below /files/; "" where no host that serves it can be named.
func (l Links) File(repo qname.Repo, path string, folder bool) string {
	base := l.base()
	if l.Files != nil {
		if base = l.Files(repo); base == "" {
			return ""
		}
	}
	u := base + strings.TrimSuffix(qname.FilesBase(repo), "/") + "/" + escapePath(path)
	if folder && path != "" {
		u += "/"
	}
	return u
}

// ContentPath is the relative URL of the content route of a file (R-API-025, Q-UI-106): the URL the UI's downloads and
// uploads use, which the session cookie authenticates on the role api. It is relative, so it follows the origin the UI
// was loaded from.
func ContentPath(repo qname.Repo, path string) string {
	return repoAPI(repo) + "/content/" + escapePath(path)
}

// Item is the URL of the item description in the management API.
func (l Links) Item(repo qname.Repo, path string) string {
	return l.base() + repoAPI(repo) + "/items?path=" + url.QueryEscape(path)
}

// Children is the URL of the listing of a folder in the management API.
func (l Links) Children(repo qname.Repo, path string) string {
	return l.base() + repoAPI(repo) + "/children?path=" + url.QueryEscape(path)
}

// Stamp is a time and the principal behind it (R-STOR-016 "created" and "modified"); By is null for a reader who is not told names.
type Stamp struct {
	At time.Time `json:"at"`
	By *string   `json:"by"`
}

// Digests is the digest set of a file, lower-case hexadecimal (R-STOR-002).
type Digests struct {
	SHA256 string `json:"sha256,omitempty"`
	SHA512 string `json:"sha512,omitempty"`
	SHA1   string `json:"sha1,omitempty"`
	MD5    string `json:"md5,omitempty"`
}

// ItemView is the description of an item that R-STOR-016 and the answer of a
// deploy (R-STOR-007) return. The upstream URL is that of an item a remote
// repository cached, or a copy took from one; null for an uploaded one.
type ItemView struct {
	Repository      qname.Repo `json:"repository"`
	Path            string     `json:"path"`
	Kind            string     `json:"kind"`
	Size            *int64     `json:"size,omitempty"`
	MediaType       *string    `json:"mediaType,omitempty"`
	Explicit        *bool      `json:"explicit,omitempty"`
	Created         Stamp      `json:"created"`
	Modified        Stamp      `json:"modified"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	Digests         *Digests   `json:"digests,omitempty"`
	DeclaredDigests *Digests   `json:"declaredDigests,omitempty"`
	ContentStatus   *string    `json:"contentStatus,omitempty"`
	// Package is the package and version a file belongs to (R-STOR-016, Q-API-573); the caller sets it, nil (null) for a file of none,
	// a folder and the answer of a deploy.
	Package     *ItemPackage `json:"package"`
	UpstreamURL *string      `json:"upstreamUrl"`
	DownloadURL *string      `json:"downloadUrl,omitempty"`
	ContentURL  *string      `json:"contentUrl,omitempty"`
	ListingURL  *string      `json:"listingUrl,omitempty"`
	ItemURL     string       `json:"itemUrl"`
	// ResolvedFrom names the member of a virtual repository whose item a description through it is, as Quader-Resolved-From names it
	// (R-STOR-016); the caller sets it, nil for any other description.
	ResolvedFrom *string `json:"resolvedFrom,omitempty"`
	// Malware is the member of R-MAL-022; the caller sets it with [DescribeMalware], nil where the answer carries none.
	Malware *MalwareView `json:"malware,omitempty"`
	// Signatures is the member of R-SIG-034, the badge of the file's signatures; nil for a folder and while signatures are off.
	Signatures *SignatureView `json:"signatures,omitempty"`
}

// ItemPackage is the member package of a file's description: the package's identifier of the management API, its display name, its
// normalized name and the version, as the file search names them (R-API-028).
type ItemPackage struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Key     string `json:"key"`
	Version string `json:"version"`
}

// SignatureView is the member signatures of an answer that describes a stored file (R-SIG-034, R-SIG-009): the badge's state
// (verified_internal, verified_public, untrusted, invalid, not_checked, check_failed, unsupported, none), why it is untrusted
// (signer_unknown, signer_blocked, expired; absent for any other state, Q-SIG-8370) and whether a trust row that
// decides it lags the last change of anchors (R-SIG-012). Refused and RefusedReason say whether the repository's gate refuses the file now (stage 3,
// R-SIG-073): nil while no gate applies; the reason is null while the file passes and "pending" while it waits for a check.
type SignatureView struct {
	State           string  `json:"state"`
	UntrustedReason string  `json:"untrustedReason,omitempty"`
	Stale           bool    `json:"stale"`
	Refused         *bool   `json:"refused,omitempty"`
	RefusedReason   *string `json:"refusedReason,omitempty"`
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ItemAudience says what the reader of a file's description, and of the origin of its signatures, is told beyond the file; the zero value
// tells neither.
type ItemAudience struct {
	// Address: the address a remote fetched the file from (remote-curation.md Q-CUR-344).
	Address bool
	// Names: who uploaded the file and who changed it last, and a CI upload's claims ([InternalCaller], signatures.md Q-SIG-2240).
	Names bool
}

// DescribeItem renders the description of the item. Its media type is the one a raw download serves it with, by the table of content
// types (types.Served, R-OPS-034); a nil table is Quader's own part. A member the audience is not told is null.
func DescribeItem(it items.Item, l Links, types *items.ContentTypes, to ItemAudience) ItemView {
	v := ItemView{
		Repository: it.Repository, Path: it.Path, Kind: it.Kind,
		Created: Stamp{At: it.CreatedAt}, Modified: Stamp{At: it.ModifiedAt},
		UpdatedAt: it.UpdatedAt, ItemURL: l.Item(it.Repository, it.Path),
	}
	if to.Names {
		v.Created.By, v.Modified.By = nonEmpty(it.CreatedBy), nonEmpty(it.ModifiedBy)
	}
	if to.Address {
		v.UpstreamURL = nonEmpty(it.UpstreamURL)
	}
	if it.Kind == items.KindFolder {
		ex := it.Explicit
		listing := l.Children(it.Repository, it.Path)
		v.Explicit, v.ListingURL = &ex, &listing
		return v
	}
	size, mt := it.Size, types.Served(it.Path, it.MediaType)
	v.Size, v.MediaType = &size, &mt
	v.Digests = &Digests{SHA256: it.Digest.Hex(), SHA512: hex.EncodeToString(it.SHA512), SHA1: hex.EncodeToString(it.SHA1), MD5: hex.EncodeToString(it.MD5)}
	if d := declared(it); d != nil {
		v.DeclaredDigests = d
	}
	status := it.ContentStatus
	v.ContentStatus = &status
	v.DownloadURL = nonEmpty(l.File(it.Repository, it.Path, false))
	content := ContentPath(it.Repository, it.Path)
	v.ContentURL = &content
	return v
}

func declared(it items.Item) *Digests {
	d := Digests{}
	if len(it.DeclaredSHA256) > 0 {
		d.SHA256 = hex.EncodeToString(it.DeclaredSHA256)
	}
	if len(it.DeclaredSHA512) > 0 {
		d.SHA512 = hex.EncodeToString(it.DeclaredSHA512)
	}
	if len(it.DeclaredSHA1) > 0 {
		d.SHA1 = hex.EncodeToString(it.DeclaredSHA1)
	}
	if len(it.DeclaredMD5) > 0 {
		d.MD5 = hex.EncodeToString(it.DeclaredMD5)
	}
	if d == (Digests{}) {
		return nil
	}
	return &d
}

// repoAPI is the path of a repository in the management API, /api/v1/projects/<project>/repositories/<key>.
func repoAPI(r qname.Repo) string {
	return "/api/v1/projects/" + url.PathEscape(r.Project) + "/repositories/" + url.PathEscape(r.Key)
}
