package hex

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a remote checks of its upstream's registry before it stores anything of it (R-HEX-016, Q-HEX-21, Q-HEX-45): with root keys the key
// lists, the signature of a package or of names through them and its freshness; with one public key the file's RSA signature; then the
// package and the repository the file names. The connection test checks names with the same functions (probe_hint.go, R-HEX-018). Each failure is 502 hex_upstream_unverified with a sentence of its own: the file, what is wrong with it and
// what helps (R-UI-299).

// maxFreshnessLine is the most the line before a stored package takes: 16 entries of a P-384 signature are under 4 KiB.
const maxFreshnessLine = 8 << 10

// freshnessLine is the line AcceptResponse writes before a package's file (Q-HEX-70): the header's name and its value, empty for an answer
// without one or with one longer than any repository sends.
func freshnessLine(h http.Header) string {
	v := oneLine(strings.Join(h.Values(registry.FreshnessHeader), ", "))
	if len(v) > maxFreshnessLine-64 {
		v = ""
	}
	return registry.FreshnessHeader + ": " + v + "\n"
}

// splitFreshness parts a stored package into its freshness and the upstream's file. A document without the line, which the catalogue reads
// past the store, has none.
func splitFreshness(doc []byte) (freshness string, file []byte) {
	rest, ok := bytes.CutPrefix(doc, []byte(registry.FreshnessHeader+": "))
	if !ok {
		return "", doc
	}
	line, file, _ := bytes.Cut(rest, []byte("\n"))
	return string(line), file
}

// unverified is the 502 of a file of the upstream that failed a check; the sentence names the file and what is wrong.
func unverified(sentence string, cause error) error {
	return errs.E(errs.UpstreamFailed, errs.CodeHexUpstreamUnverified, sentence, errs.WithCause(cause))
}

// tooManyBytes is the 502 of a file of the upstream past a bound of Quader's, marked with the bound (R-CUR-034).
func tooManyBytes(what string, key errs.BoundKey, limit, value int64, cause error) error {
	opts := []errs.Option{errs.WithBound(key, limit, value)}
	if cause != nil {
		opts = append(opts, errs.WithCause(cause))
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "Quader refused the upstream's "+what+": "+
		key.Past(limit)+". Nothing of it was stored.", opts...)
}

// pastBound turns untrusted's bound of a decompressed file into the marked refusal; nil for another error.
func pastBound(what string, key errs.BoundKey, limit int64, err error) error {
	if !untrusted.IsTooLarge(err) {
		return nil
	}
	return tooManyBytes(what, key, limit, limit+1, err)
}

// checkKeyList checks a fetched key list against the root keys and the lists the remote keeps (registry.CheckIntermediate, CheckSigning).
func checkKeyList(ctx context.Context, st Store, repoID int64, s Settings, kind upstreamFile, file []byte) (*keyListFill, error) {
	keys, err := keysOf(s)
	if err != nil {
		return nil, err
	}
	if keys.root == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "hex: a remote without root keys reads no key list")
	}
	what, list := pathKeysIntermediate, rows.ListIntermediate
	if kind == fileSigning {
		what, list = pathKeysSigning, rows.ListSigning
	}
	if _, err := registry.Gunzip(file, registry.KeyListBytes); err != nil {
		if b := pastBound(what, errs.BoundHexKeyListBytes, registry.KeyListBytes, err); b != nil {
			return nil, b
		}
	}
	kept, err := st.KeyLists(ctx, repoID)
	if err != nil {
		return nil, err
	}
	stored := registry.KeyListFiles{Intermediate: kept.Intermediate, Signing: kept.Signing}
	if kind == fileSigning {
		err = registry.CheckSigning(file, stored, *keys.root, time.Now())
	} else {
		err = registry.CheckIntermediate(file, &stored, *keys.root, time.Now())
	}
	if err != nil {
		return nil, keyListRefused(what, err)
	}
	return &keyListFill{list: list, file: file}, nil
}

// keyListRefused names what is wrong with a key list.
func keyListRefused(what string, err error) error {
	head := "The upstream's " + what
	var ex *registry.ExpiryError
	switch {
	case errors.Is(err, registry.ErrKeyListRollback):
		return unverified(head+" is older than one this remote read before, or than its client accepts, so it was not taken: an old list "+
			"could bring a revoked key back. A cache between Quader and the upstream may hold it.", err)
	case errors.Is(err, registry.ErrKeyListConflict):
		return unverified(head+" has the version of the one this remote read before and other contents, so it was not taken. Ask whoever runs "+
			"the upstream.", err)
	case errors.As(err, &ex) && errors.Is(err, registry.ErrKeyListExpired):
		return unverified(head+" expired at "+ex.At.UTC().Format(time.RFC3339)+". Either the upstream has not renewed it, a cache in between "+
			"holds an old one, or this server's clock is wrong.", err)
	case errors.As(err, &ex):
		return unverified(head+" is valid until "+ex.At.UTC().Format(time.RFC3339)+", longer than a Hex client accepts. Either the upstream "+
			"wrote it so, or this server's clock is wrong.", err)
	case what == pathKeysSigning:
		return unverified(head+" is not signed by a key of its keys/intermediate, so none of its packages can be verified.", err)
	}
	return unverified(head+" is not signed by the root keys this remote is set up with (hex.upstreamRootKeys). Either they are not this "+
		"upstream's, or the upstream changed its keys.", err)
}

// noKeyList is the refusal of an upstream without a key list that a remote with root keys needs.
func noKeyList(path string) error {
	return unverified("The upstream has no "+path+", which a repository that signs with root keys serves. If it signs with one key, set "+
		"hex.upstreamPublicKey instead of hex.upstreamRootKeys.", nil)
}

// openFile returns the payload of an upstream's registry file verified with the remote's keys, and until when its freshness says it is
// current, the zero time where nothing says so. A nil freshness skips its check: the catalogue shows a person what a stored copy says,
// whatever its age. lim charges what the file unpacks to; a refusal of the guard is answered as it is, not as the upstream's failure.
func openFile(
	s Settings, lists registry.KeyListFiles, r registry.Resource, what string, freshness *string, file []byte, now time.Time, lim registry.Limits,
) (payload []byte, until time.Time, err error) {
	keys, err := keysOf(s)
	if err != nil {
		return nil, until, err
	}
	var kl *registry.KeyLists
	if keys.root != nil {
		if kl, err = registry.LoadKeyLists(lists, *keys.root, now); err != nil {
			what := pathKeysIntermediate
			if in := registry.CheckIntermediate(lists.Intermediate, nil, *keys.root, now); in == nil {
				what = pathKeysSigning
			}
			return nil, until, keyListRefused(what, err)
		}
		payload, err = kl.Open(file, r, lim, now)
	} else {
		payload, err = registry.OpenRSA(file, keys.rsa, lim)
	}
	if err != nil {
		if refused := lim.Refused(); refused != nil {
			return nil, until, refused
		}
		if b := pastBound(what, errs.BoundHexUpstreamBytes, lim.Bytes, err); b != nil {
			return nil, until, b
		}
		if keys.root != nil {
			return nil, until, unverified("The upstream's "+what+" is not signed by a key of its own key lists, so nothing of it was stored.", err)
		}
		return nil, until, unverified("The upstream's "+what+" is not signed by the key this remote is set up with (hex.upstreamPublicKey), so nothing "+
			"of it was stored. Either the key is not this upstream's, or the upstream changed it.", err)
	}
	if kl == nil || freshness == nil {
		return payload, until, nil
	}
	if until, err = kl.CheckFreshness(*freshness, registry.PayloadHash(payload), now); err != nil {
		var ex *registry.ExpiryError
		if errors.As(err, &ex) {
			return nil, until, unverified("The upstream's answer for "+what+" was current until "+ex.At.UTC().Format(time.RFC3339)+" only. Either a "+
				"cache between Quader and the upstream served an old one, or this server's clock is wrong.", err)
		}
		return nil, until, unverified("The upstream's answer for "+what+" carries no proof that it is current: its "+registry.FreshnessHeader+" header "+
			"is missing or not signed by the upstream. A proxy between Quader and the upstream may have removed it.", err)
	}
	return payload, until, nil
}

// chargeStep is how much of the replica's memory a read of a registry file asks the guard for at once: a package of a few KB is one step.
const chargeStep = 256 << 10

// readMeter charges the reads of registry files to the memory guard of ctx (R-ARCH-005). The caller releases it once it holds nothing of
// what was read.
func readMeter(ctx context.Context) *workmem.Meter { return workmem.NewMeter(ctx, chargeStep) }

// chargedRead charges the file about to be read, size bytes of it, and returns the limits that charge what it unpacks to and what is
// decoded of it while it is read (Q-HEX-170).
func chargedRead(work *workmem.Meter, size int) (registry.Limits, error) {
	lim := registry.DefaultLimits()
	lim.Charge = work.Add
	return lim, work.Add(int64(size))
}

// readUpstreamPackage checks a fetched Package and turns it into the rows a remote stores (R-HEX-016, Q-HEX-22).
func readUpstreamPackage(ctx context.Context, st Store, repoID int64, s Settings, name string, doc []byte, lim registry.Limits) (*rows.Upstream, error) {
	kept, err := st.KeyLists(ctx, repoID)
	if err != nil {
		return nil, err
	}
	freshness, file := splitFreshness(doc)
	pkg, err := decodeUpstreamPackage(s, registry.KeyListFiles{Intermediate: kept.Intermediate, Signing: kept.Signing}, name, &freshness, file, lim)
	if err != nil {
		return nil, err
	}
	return upstreamRows(pkg)
}

// decodeUpstreamPackage verifies the file of a Package, decodes it and holds the package and the repository it names to those asked, what
// it holds charged through lim.
func decodeUpstreamPackage(
	s Settings, lists registry.KeyListFiles, name string, freshness *string, file []byte, lim registry.Limits,
) (*registry.Package, error) {
	what := PackagePath(name)
	payload, _, err := openFile(s, lists, registry.ResourcePackage, what, freshness, file, time.Now(), lim)
	if err != nil {
		return nil, err
	}
	pkg, err := registry.DecodePackage(payload, lim)
	switch {
	case err != nil && lim.Refused() != nil:
		return nil, lim.Refused()
	case errors.Is(err, registry.ErrTooManyValues):
		return nil, tooManyBytes(what, errs.BoundHexUpstreamFields, int64(lim.Values), int64(lim.Values)+1, err)
	case err != nil:
		return nil, unverified("The upstream's "+what+" is signed and does not read as a Hex package, so nothing of it was stored.", err)
	case pkg.Name != name:
		return nil, unverified("The upstream's "+what+" is the file of the package "+strconv.Quote(short(pkg.Name))+", so nothing of it was "+
			"stored.", nil)
	case pkg.Repository != s.RepositoryName:
		return nil, unverified("The upstream's "+what+" names the repository "+strconv.Quote(short(pkg.Repository))+"; this remote expects "+
			strconv.Quote(s.RepositoryName)+" (hex.upstreamRepositoryName). Nothing of it was stored.", nil)
	}
	return pkg, nil
}

// fileNamesOf is how a sentence names the upstream's list of its packages.
const fileNamesOf = "file " + pathNames

// errOtherRepository is under the refusal of a names file that names another repository than the remote's settings.
var errOtherRepository = errors.New("the file names another repository")

// upstreamNames is what a verified names file says beside its packages.
type upstreamNames struct {
	// Until is when its freshness ends, the zero time for a repository that states none.
	Until      time.Time
	Repository string
	Packages   int
}

// readNames verifies the upstream's names file as a package's is, holds the repository it names to the settings and hands each package to
// each. The names are read one by one, never decoded whole beside the file; what each kept counts only without an error.
func readNames(
	s Settings, lists registry.KeyListFiles, freshness *string, file []byte, now time.Time, lim registry.Limits,
	each func(p *registry.NamesPackage),
) (upstreamNames, error) {
	payload, until, err := openFile(s, lists, registry.ResourceNames, fileNamesOf, freshness, file, now, lim)
	if err != nil {
		return upstreamNames{}, err
	}
	out := upstreamNames{Until: until}
	out.Repository, err = registry.EachName(payload, lim, func(p *registry.NamesPackage) {
		out.Packages++
		if each != nil {
			each(p)
		}
	})
	switch {
	case errors.Is(err, registry.ErrTooManyValues):
		return upstreamNames{}, tooManyBytes(fileNamesOf, errs.BoundHexUpstreamFields, int64(lim.Values), int64(lim.Values)+1, err)
	case err != nil:
		return upstreamNames{}, unverified("The upstream's "+fileNamesOf+" is signed and does not read as the list of a Hex repository's "+
			"packages.", err)
	case out.Repository != s.RepositoryName:
		return upstreamNames{}, unverified("The upstream's "+fileNamesOf+" names the repository "+strconv.Quote(short(out.Repository))+
			"; this remote expects "+strconv.Quote(s.RepositoryName)+" (hex.upstreamRepositoryName).", errOtherRepository)
	}
	return out, nil
}

// checkNames checks a fetched names file with the key lists the remote keeps.
func checkNames(ctx context.Context, st Store, repoID int64, s Settings, doc []byte, lim registry.Limits) error {
	kept, err := st.KeyLists(ctx, repoID)
	if err != nil {
		return err
	}
	freshness, file := splitFreshness(doc)
	_, err = readNames(s, registry.KeyListFiles{Intermediate: kept.Intermediate, Signing: kept.Signing}, &freshness, file, time.Now(), lim, nil)
	return err
}

// The most hex_releases and hex_packages keep of a release's texts (00332_hex.sql).
const (
	maxVersionText    = 128
	maxPrecedence     = 512
	maxRetiredMessage = 512
	maxUnknownBytes   = 64 << 10
)

// upstreamRows are the rows of a verified Package. A release Quader cannot list is left out (Q-HEX-76): a version Elixir does not read, a
// checksum that is no SHA-256, a dependency whose texts are no text. hex.pm's advisories are not copied (R-HEX-024).
func upstreamRows(pkg *registry.Package) (*rows.Upstream, error) {
	if n := len(pkg.Unknown); n > maxUnknownBytes {
		return nil, tooManyBytes(PackagePath(pkg.Name), errs.BoundHexUnknownBytes, maxUnknownBytes, int64(n), nil)
	}
	up := &rows.Upstream{Name: pkg.Name, Unknown: pkg.Unknown, Releases: make([]rows.UpstreamRelease, 0, len(pkg.Releases))}
	seen := make(map[string]bool, len(pkg.Releases))
	for i := range pkg.Releases {
		r := &pkg.Releases[i]
		if n := len(r.Unknown); n > maxUnknownBytes {
			return nil, tooManyBytes(PackagePath(pkg.Name), errs.BoundHexUnknownBytes, maxUnknownBytes, int64(n), nil)
		}
		row, ok := upstreamRelease(r)
		if !ok || seen[row.Version] {
			continue
		}
		seen[row.Version] = true
		up.Releases = append(up.Releases, row)
	}
	return up, nil
}

// releaseCost is what the row of a release costs beside its texts, and requirementCost one of its requirements.
const (
	releaseCost     = 384
	requirementCost = 128
)

// upstreamCost is what the rows of a package weigh, which a fill holds until its commit (Q-ARCH-1566).
func upstreamCost(up *rows.Upstream) int64 {
	n := len(up.Unknown) + releaseCost*len(up.Releases)
	for i := range up.Releases {
		r := &up.Releases[i]
		n += len(r.Version) + len(r.Precedence) + len(r.Unknown) + requirementCost*len(r.Requirements)
		if r.Retired != nil {
			n += len(r.Retired.Message)
		}
		for _, q := range r.Requirements {
			n += len(q.Name) + len(q.Requirement) + len(q.App) + len(q.Unknown)
		}
	}
	return int64(n)
}

// upstreamRelease is the row of one release; ok is false for one Quader cannot list.
func upstreamRelease(r *registry.Release) (rows.UpstreamRelease, bool) {
	v, err := hexver.Parse(r.Version)
	if err != nil || len(r.Version) > maxVersionText || len(r.InnerChecksum) != 32 || len(r.OuterChecksum) != 32 {
		return rows.UpstreamRelease{}, false
	}
	out := rows.UpstreamRelease{
		Version: r.Version, Precedence: hexver.Precedence(v), InnerChecksum: [32]byte(r.InnerChecksum),
		OuterChecksum: [32]byte(r.OuterChecksum), Unknown: r.Unknown, PublishedAt: publishedAt(r.PublishedAt),
	}
	if len(out.Precedence) > maxPrecedence {
		return rows.UpstreamRelease{}, false
	}
	for _, d := range r.Dependencies {
		if !validName(d.Package) || !isText(d.Requirement) {
			return rows.UpstreamRelease{}, false
		}
		// The requirement stays as written, one Hex does not read included: the client reads it (R-HEX-016). An app that is no
		// application's name is left out, and the release keeps its place.
		out.Requirements = append(out.Requirements, rows.Requirement{
			Name: d.Package, Requirement: d.Requirement, Optional: d.Optional, App: appName(d.App), Unknown: d.Unknown,
		})
	}
	if r.Retired != nil {
		out.Retired = &rows.Retirement{Reason: int32(r.Retired.Reason), Message: cut(plainText(r.Retired.Message), maxRetiredMessage)}
		if out.Retired.Reason < 0 || out.Retired.Reason > int32(registry.RetiredRenamed) {
			out.Retired.Reason = int32(registry.RetiredOther) // a reason of a later Hex
		}
	}
	return out, true
}

// maxPublished is the last second a row's time names, the end of the year 9999.
const maxPublished = 253402300799

// publishedAt is the time of a release's publication, Unix time 0 for none and for one no calendar holds.
func publishedAt(t *registry.Timestamp) time.Time {
	if t == nil || t.Seconds < 0 || t.Seconds > maxPublished || t.Nanos < 0 || t.Nanos > 999_999_999 {
		return time.Unix(0, 0)
	}
	return time.Unix(t.Seconds, int64(t.Nanos))
}

// appName is an upstream's app, "" for one that is no application's name (R-HEX-003).
func appName(app string) string {
	if hexver.ValidApp(app) != nil {
		return ""
	}
	return app
}

// isText reports a text a row can hold: UTF-8 without a zero character.
func isText(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }

// plainText is s as a text a row can hold, what is no text left out.
func plainText(s string) string {
	if isText(s) {
		return s
	}
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
}

// cut shortens a text to at most n bytes on a character's boundary.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}
