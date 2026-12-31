package catalogue

import (
	"bytes"
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/bastion/cataloguebounds"
)

// The post-processing of a rendered answer into a document of the catalogue (R-BAS-106, R-BAS-107): what the anonymous caller of
// the main installation reads, less what names an internal identity or the infrastructure (the plan's B.10), with every link on the
// Bastion's base URL and below its own data path (B.13), and without a time of its building or checking (R-BAS-103), which goes into
// the version's state document instead.

// stateTimes are the members that hold the time a document's content was built, checked, scanned or synced, and the database a check
// ran with: they change with a rescan or a sync that finds the same, so they leave the document for its state (R-BAS-103; measured
// on 2026-11-26: every npm vulnerabilities document changed every 15 minutes by them alone). database and databaseBuiltAt go only
// where they sit beside scannedAt, the facts of a malware check.
func stateTimes() map[string]bool {
	return map[string]bool{"builtAt": true, "checkedAt": true, "syncedAt": true, "scannedAt": true, "computedAt": true}
}

// downloadCounters are the members that count downloads: they change with every download, so no document carries them
// (Q-BAS-358). A visitor of a Bastion reads no download statistic of the main installation.
func downloadCounters() map[string]bool {
	return map[string]bool{"downloadCount": true, "downloads": true, "lastDownloadAt": true, "lastDownloadedAt": true}
}

// malwareInternal are the members of a malware state (MalwareStatus, MalwareSummary) a Bastion never carries (B.15, R-MAL-039): the
// ClamAV version and the replica that checked, facts of the main installation's infrastructure, and how current the check is under the
// set in use, its pressure, its next check, the downloads since it and the parts checked with that set, which change with every new set
// and every download and carry a trace of demand (Q-BAS-358). The Bastion's own mark computes its class from the set and the bounds. A
// check that lifted no find changes no verdict, so no document is rendered for it, and none carries it.
func malwareInternal() map[string]bool {
	return map[string]bool{
		"engine": true, "scannerInstance": true, "age": true, "pressure": true, "due": true, "nextCheckInDays": true, "downloadsSince": true,
		"currentFiles": true, "recheck": true,
	}
}

// scannerVersions are the members that name the version of a third-party tool that checked something on the main installation: the
// analyser's version of an image's grade and scan (R-VULN-051, Q-VULN-296), as the ClamAV engine of a malware state (malwareInternal), a
// fact of the main installation's infrastructure that changes with an upgrade of the scanner and helps no visitor judge the artifact.
func scannerVersions() map[string]bool { return map[string]bool{"scannerVersion": true} }

// imageConfigRE names what stands below an image's configuration: the image's own, with a build history and its comments, which are no
// finding's triage.
var imageConfigRE = regexp.MustCompile(`^(?:/items/\d+)?/metadata/configs/[^/]+/image/`)

// triageMembers are the members of a finding that name its triage: the person, the note and the history (B.10). The anonymous
// answer of the main installation carries none of them already (R-VULN-019 as P3 revised it); the strip holds that for every
// document but in an image's configuration (imageConfigRE), so a later member of the same name cannot reach a Bastion.
func triageMembers() map[string]bool {
	return map[string]bool{
		"statusChangedBy": true, "triagedBy": true, "comment": true, "history": true, "dismissalReason": true, "dismissedUntil": true, "resolvedReason": true,
		"stateCode": true,
	}
}

// originPrincipal are the members of a signature's origin (SignatureOrigin) that say who uploaded the artifact: the principal and the
// CI job's claims (B.10), null in every document. The anonymous answer of the main installation names nobody already (signatures.md
// Q-SIG-2240); the strip holds that, and nulls the kind of account a decoded receipt states. kind and at stay.
func originPrincipal() map[string]bool {
	return map[string]bool{"principalKind": true, "principalName": true, "ci": true}
}

// uploaderMember names who uploaded a file in a version's metadata (a Maven snapshot's earlier builds). The anonymous answer of the main
// installation leaves it out already; the strip holds that for every document.
const uploaderMember = "uploader"

// Prepared is a document after the post-processing: its bytes, the times taken out of it by JSON pointer, and the signature
// objects it names (their SHA-256).
type Prepared struct {
	Body  []byte
	Times map[string]any
	Refs  []string
}

// Rewrite holds what a document's links are rewritten with (B.13).
type Rewrite struct {
	// Base is the Bastion's base URL, without a trailing slash: the response base URL the document was rendered on.
	Base string
	// Main are the main installation's own origins (server.base_url, every server.additional_base_urls entry, every further
	// endpoint's base URL): an occurrence of one in a document is replaced with Base, so that none reaches a Bastion.
	Main []string
	// PublicRegistries are the hosts of the formats' well-known public registries (the remote presets): a remote's upstream URL
	// stays only when its host is one of them (B.10).
	PublicRegistries map[string]bool
	// ModelCards is the protocol base path of the format whose README's images are files of its version (Hugging Face's
	// /api/huggingface/{project}/{key}/), set for such a README alone: an image of a model card is the file its package route
	// serves (Q-BAS-568). "" for every other document.
	ModelCards string
	// At is the JSON pointer the answer stands at in its document, "" for a document of its own: a package file's scripts are a member of
	// its contents. The quoted places are named by it (cataloguebounds.QuotedText).
	At string
}

// internalAddress is the mark that stands for an origin of the main installation in a quoted text (R-BAS-107, Q-BAS-115920). It is part of the text shown and
// copied and is not translated.
const internalAddress = "[internal address]"

// maskedMember counts the marks in an object's own quoted texts; it is set above 0 alone, so that a page tells a mark from the same
// words of the text's author.
const maskedMember = "masked"

// mask replaces every origin of the main installation in a quoted text by internalAddress and answers how many it replaced. Nothing
// else of the text changes.
func (rw Rewrite) mask(s string) (string, int) { return rw.replaceMain(s, internalAddress) }

// replaceMain replaces every origin of the main installation in s by to and answers how many it replaced. It goes through s once from
// the left and takes the longest origin that stands at a place, so that none is replaced inside a longer one; the Bastion's own base URL
// is one of them, is public and stays.
func (rw Rewrite) replaceMain(s, to string) (string, int) {
	type origin struct {
		url string
		at  int // where it stands next, len(s) for nowhere
	}
	origins := make([]origin, 0, len(rw.Main)+1)
	for _, o := range append([]string{rw.Base}, rw.Main...) {
		if at := strings.Index(s, o); o != "" && at >= 0 {
			origins = append(origins, origin{url: o, at: at})
		}
	}
	sort.SliceStable(origins, func(i, j int) bool { return len(origins[i].url) > len(origins[j].url) })
	var out strings.Builder
	from, n := 0, 0
	for from < len(s) {
		next := origin{at: len(s)}
		for i, o := range origins {
			if o.at < from {
				if o.at = strings.Index(s[from:], o.url); o.at < 0 {
					o.at = len(s)
				} else {
					o.at += from
				}
				origins[i] = o
			}
			if o.at < next.at {
				next = o
			}
		}
		out.WriteString(s[from:next.at])
		switch next.url {
		case "", rw.Base:
			out.WriteString(next.url)
		default:
			out.WriteString(to)
			n++
		}
		from = next.at + len(next.url)
	}
	return out.String(), n
}

// signatureObjectRE finds the signature objects a document names by the main installation's path.
var signatureObjectRE = regexp.MustCompile(`/api/v1/signatures/objects/([0-9a-f]{64})`)

// Prepare post-processes one rendered answer. A JSON answer is decoded, stripped and encoded again with its members in name order;
// any other text has its links rewritten; bytes that are neither are kept as they are. A signature object is not prepared (docWith).
func Prepare(body []byte, contentType string, rw Rewrite) (Prepared, error) {
	return prepare(body, contentType, rw, nil)
}

// listCheckRE names the facts of the malware check of every row of a page of a list: when it was checked and under which set
// (malware-scanning.md Q-MAL-133 as the owner revised it on 2026-11-29, R-UI-255).
var listCheckRE = regexp.MustCompile(`^/items/\d+/malware/(scannedAt|database|databaseBuiltAt)$`)

// PrepareList post-processes a page of a list, of packages (an index page, R-BAS-113, R-BAS-130), of a package's versions, of an
// image's list by content or of a generic folder's entries: as Prepare, but each row's malware member keeps when it was checked and under
// which set, so that a list's mark at a Bastion says how current the check is (the owner, 2026-11-29: "Im Allgemeinen sollen auf der
// Übersichtsseite immer die Vulnerabilities und Malware-Analyse der neusten veröffentlichten Version stehen", and a clean check not
// overdue is green). The three change only with a new check, never with a new set alone; which part decides stays out (decidedBy), since
// it changes as the set in use ages the checks.
func PrepareList(body []byte, rw Rewrite) (Prepared, error) {
	return prepare(body, "application/json", rw, listCheckRE.MatchString)
}

// prepare is Prepare; a time member whose pointer keep matches stays in the document instead of leaving it for the state.
func prepare(body []byte, contentType string, rw Rewrite, keep func(string) bool) (Prepared, error) {
	refs := signatureRefs(body)
	switch {
	case isJSON(contentType):
		var v any
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		if err := dec.Decode(&v); err != nil {
			return Prepared{}, err
		}
		times := map[string]any{}
		v = strip(v, "", times, rw)
		if keep != nil {
			for ptr, val := range times {
				if keep(ptr) {
					putBack(v, ptr, val)
					delete(times, ptr)
				}
			}
		}
		if top, ok := v.(map[string]any); ok {
			delete(top, "nextCursor") // the main installation's cursor names nothing at a Bastion
		}
		out, err := json.Marshal(v)
		if err != nil {
			return Prepared{}, err
		}
		return Prepared{Body: out, Times: times, Refs: refs}, nil
	case isText(contentType):
		return Prepared{Body: []byte(rw.text(string(body))), Times: map[string]any{}, Refs: refs}, nil
	}
	return Prepared{Body: body, Times: map[string]any{}, Refs: refs}, nil
}

// signatureRefs lists the signature objects named in body, sorted and once each.
func signatureRefs(body []byte) []string {
	seen := map[string]bool{}
	for _, m := range signatureObjectRE.FindAllSubmatch(body, -1) {
		seen[string(m[1])] = true
	}
	out := make([]string, 0, len(seen))
	for s := range seen {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func isJSON(ct string) bool {
	mt := strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	return mt == "application/json" || strings.HasSuffix(mt, "+json")
}

func isText(ct string) bool {
	mt := strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	return strings.HasPrefix(mt, "text/") || mt == "application/x-pem-file" || mt == "application/xml" || strings.HasSuffix(mt, "+xml")
}

// strip walks a decoded JSON value. at is the JSON pointer of v; a time member taken out is recorded in times under its pointer.
func strip(v any, at string, times map[string]any, rw Rewrite) any {
	switch x := v.(type) {
	case map[string]any:
		return stripObject(x, at, times, rw)
	case []any:
		for i := range x {
			x[i] = strip(x[i], at+"/"+strconv.Itoa(i), times, rw)
		}
		return x
	case string:
		if cataloguebounds.QuotedText(rw.At + at) {
			s, _ := rw.mask(x)
			return s
		}
		return rw.value(x)
	}
	return v
}

// principalRE is a principal's reference as the main installation writes it (user:<name>, sa:<name>, ci:<name>): a value that is
// one names who published or acted, an internal identity (B.10), such as npm's publisher of a version published to a local
// repository.
var principalRE = regexp.MustCompile(`^(user|sa|ci|bastion):[^\s]+$`)

// catalogueLinks are the management API's paths a Bastion serves from its catalogue: the signature objects and the anchors to verify
// them offline (R-BAS-103).
func catalogueLinks() []string { return []string{"/api/v1/signatures/objects/", "/api/v1/signing/"} }

// value post-processes one string member: a principal's reference is no value (nil); a link of the management API is the Bastion's
// data path when the catalogue holds what it names, and no value when it does not (a file's content address, which only the main
// installation serves); any other text has its links rewritten.
func (rw Rewrite) value(s string) any {
	if principalRE.MatchString(s) {
		return nil
	}
	p := s
	for _, m := range append([]string{rw.Base}, rw.Main...) {
		if m != "" && strings.HasPrefix(p, m+"/api/v1/") {
			p = strings.TrimPrefix(p, m)
			break
		}
	}
	if strings.HasPrefix(p, "/api/v1/") && !strings.ContainsAny(p, " \n\t<>\"") {
		for _, l := range catalogueLinks() {
			if strings.HasPrefix(p, l) {
				return rw.text(s)
			}
		}
		return nil
	}
	return rw.text(s)
}

func stripObject(o map[string]any, at string, times map[string]any, rw Rewrite) map[string]any {
	st, counters, triage, internal, tools := stateTimes(), downloadCounters(), triageMembers(), malwareInternal(), scannerVersions()
	_, malwareCheck := o["scannedAt"]
	_, malwareState := o["databaseBuiltAt"]
	malwareState = malwareCheck && malwareState
	// A grade's database is the one its check ran with (R-VULN-051): it changes with every rescan under a new database, so it moves with
	// the check's time, as an image's scan's does (scannedAt).
	_, gradeCheck := o["checkedAt"]
	_, isGrade := o["grade"]
	gradeCheck = gradeCheck && isGrade
	for k, val := range o {
		ptr := at + "/" + escapePointer(k)
		switch {
		// The part that decides a unit's word moves with its check: which part is worst changes as the set in use ages the checks.
		case st[k] || (malwareCheck && (k == "database" || k == "databaseBuiltAt" || k == "decidedBy")) || (gradeCheck && k == "database"):
			if val != nil {
				times[ptr] = val
			}
			delete(o, k)
		case counters[k] || (triage[k] && !imageConfigRE.MatchString(rw.At+ptr)) || tools[k] || (malwareState && internal[k]) || k == uploaderMember:
			delete(o, k)
		case k == "releasedBy":
			o[k] = nil // the principal who released a blob or a version (B.10); the member is nullable in every shape
		case k == "upstreamUrl" || k == "fetchedFrom":
			o[k] = rw.upstream(val)
		case k == "origin":
			o[k] = stripOrigin(val, ptr, times, rw)
		}
	}
	// An internal trust anchor's title names the company's keys (B.10); the anchors Quader ships keep theirs, the state words stay.
	if scope, ok := o["scope"].(string); ok && scope != "shipped" {
		if _, has := o["title"]; has {
			if _, anchor := o["id"]; anchor {
				delete(o, "title")
			}
		}
	}
	masked := 0
	for k, val := range o {
		if k == "origin" {
			continue
		}
		ptr := at + "/" + escapePointer(k)
		if s, ok := val.(string); ok && cataloguebounds.QuotedText(rw.At+ptr) {
			text, n := rw.mask(s)
			o[k], masked = text, masked+n
			continue
		}
		o[k] = strip(val, ptr, times, rw)
	}
	if masked > 0 {
		o[maskedMember] = masked
	}
	rw.fileDownload(o)
	return o
}

// fileDownload gives a version's file (PackageFile: downloadUrl and contentUrl) the Bastion's package route as its contentUrl, the
// address a page's download link takes (B.13 row 2, Q-BAS-398): the path of its downloadUrl, which the renderer wrote on the Bastion's
// base URL, so a visitor downloads through the Bastion's package routes and never from a content route only the main installation
// serves. A downloadUrl on another origin leaves the member null, as the link rewrite left it.
func (rw Rewrite) fileDownload(o map[string]any) {
	if _, ok := o["contentUrl"]; !ok {
		return
	}
	d, ok := o["downloadUrl"].(string)
	if !ok || rw.Base == "" || !strings.HasPrefix(d, rw.Base+"/") {
		return
	}
	o["contentUrl"] = strings.TrimPrefix(d, rw.Base)
}

// stripOrigin keeps of a signature's origin what it was and when, never who uploaded it or the CI job's claims, and the upstream
// only when it is a public registry (B.10): a withheld member is null, as the main installation answers it. A member origin that is no
// object (a download event's "bastion") is a word and stays.
func stripOrigin(v any, at string, times map[string]any, rw Rewrite) any {
	o, ok := v.(map[string]any)
	if !ok {
		return strip(v, at, times, rw)
	}
	for k := range originPrincipal() {
		if _, has := o[k]; has {
			o[k] = nil
		}
	}
	if u, has := o["upstreamUrl"]; has {
		o["upstreamUrl"] = rw.upstream(u)
	}
	return strip(o, at, times, rw)
}

// upstream keeps an upstream URL whose host is a public registry, and answers nil for any other (B.10).
func (rw Rewrite) upstream(v any) any {
	s, ok := v.(string)
	if !ok || s == "" {
		return v
	}
	u, err := url.Parse(s)
	if err != nil || !rw.PublicRegistries[strings.ToLower(u.Hostname())] {
		return nil
	}
	return s
}

// dataPath is the Bastion's path of the documents a page reads, which replaces the main installation's /api/v1/ (B.13).
const dataPath = "/ui/data/v1/"

// text rewrites the links of one text: every main installation's origin becomes the Bastion's base URL, and the management API's
// path below the base URL, or at the start of a value, becomes the Bastion's data path.
func (rw Rewrite) text(s string) string {
	s, _ = rw.replaceMain(s, rw.Base)
	if !strings.Contains(s, "/api/v1/") {
		return s
	}
	if rw.Base != "" {
		s = strings.ReplaceAll(s, rw.Base+"/api/v1/", rw.Base+dataPath)
	}
	if strings.HasPrefix(s, "/api/v1/") {
		s = dataPath + strings.TrimPrefix(s, "/api/v1/")
	}
	for _, q := range []string{`"/api/v1/`, `'/api/v1/`, `(/api/v1/`, ` /api/v1/`} {
		s = strings.ReplaceAll(s, q, q[:1]+dataPath)
	}
	if rw.ModelCards != "" {
		s = rw.cardImages(s)
	}
	return s
}

// cardImageRE is the source of a model card's image as the main installation's README answer names it, after the rewrite above: the
// content route of a stored file below models/, which only the main installation serves (formats/huggingface.md R-HF-018).
var cardImageRE = regexp.MustCompile(`src="` + regexp.QuoteMeta(dataPath) + `projects/([^/"]+)/repositories/([^/"]+)/content/models/([^"]+)"`)

// cardImages gives each image of a model card the Bastion's package route of its file, {id}/resolve/{commit}/{file} below the format's
// protocol base, as a version's file downloads through it (Q-BAS-398, Q-BAS-568). A source whose path is no model's file stays.
func (rw Rewrite) cardImages(s string) string {
	return cardImageRE.ReplaceAllStringFunc(s, func(m string) string {
		sub := cardImageRE.FindStringSubmatch(m)
		id, commit, file, ok := modelFile(sub[3])
		if !ok {
			return m
		}
		base := strings.NewReplacer("{project}", sub[1], "{key}", sub[2]).Replace(rw.ModelCards)
		return `src="` + base + id + "/resolve/" + commit + "/" + file + `"`
	})
}

// modelFile splits the stored path of a model's file below models/ as the Hugging Face layout writes it, {id}/{commit}/{file} with an ID
// of one or two segments and a commit of 40 lowercase hex digits; a two-segment ID is tried first, as the layout reads it.
func modelFile(rest string) (id, commit, file string, ok bool) {
	seg := strings.SplitN(rest, "/", 4)
	switch {
	case len(seg) == 4 && isCommit(seg[2]):
		return seg[0] + "/" + seg[1], seg[2], seg[3], true
	case len(seg) >= 3 && isCommit(seg[1]):
		return seg[0], seg[1], strings.Join(seg[2:], "/"), true
	}
	return "", "", "", false
}

func isCommit(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// putBack sets the member a JSON pointer (RFC 6901) of the strip names, where its parent is an object; the pointer's segments are
// member names and array indexes, as strip writes them.
func putBack(doc any, ptr string, val any) {
	parts := strings.Split(ptr, "/")[1:]
	at := doc
	for i, p := range parts {
		p = strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
		switch x := at.(type) {
		case map[string]any:
			if i == len(parts)-1 {
				x[p] = val
				return
			}
			at = x[p]
		case []any:
			n, err := strconv.Atoi(p)
			if err != nil || n < 0 || n >= len(x) || i == len(parts)-1 {
				return
			}
			at = x[n]
		default:
			return
		}
	}
}

// escapePointer escapes a member name for a JSON pointer (RFC 6901).
func escapePointer(k string) string {
	return strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
}
