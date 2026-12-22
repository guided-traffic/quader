package repository

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/quota"
)

// The member storage of a document (storage.md R-STOR-014, Q-STOR-283): a closed object with maxUploadSize (R-STOR-004),
// quota (R-STOR-029) and downloadLinks, the repository's opt-out of the delivery by signed links of the object store. Any other
// member is refused as unknown_member at its pointer, so no setting is accepted and ignored. quota is taken where quota.TakesQuota says (a
// local repository) and is not_applicable on any other class; it is at least quota.MinBytes. downloadLinks is taken on every class of a format with a
// route whose clients all check a digest (catalog.Entry.ClientDigest, R-STOR-071) and is not_applicable on any other; an absent
// member is the default true, and false only takes away (Q-STOR-282).

// The members of storage.
const (
	storageMaxUploadSize = "maxUploadSize"
	storageQuota         = "quota"
	storageDownloadLinks = "downloadLinks"
)

// validateStorage checks the member storage of a document.
func validateStorage(v *validation, info catalog.Entry, d *Document) {
	if len(d.Storage) == 0 {
		return
	}
	trimmed := bytes.TrimSpace(d.Storage)
	var members map[string]json.RawMessage
	if len(trimmed) == 0 || trimmed[0] != '{' || json.Unmarshal(trimmed, &members) != nil {
		v.put(errs.InvalidValue("/storage", errs.ReasonJSONObject, "must be a JSON object"))
		return
	}
	names := make([]string, 0, len(members))
	for k := range members {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		raw := bytes.TrimSpace(members[k])
		switch k {
		case storageMaxUploadSize:
			if !validByteLimit(raw) {
				v.put(errs.AtLeast("/storage/maxUploadSize", 0, errs.UnitBytes))
			}
		case storageQuota:
			n, err := strconv.ParseInt(string(raw), 10, 64)
			switch {
			case !quota.TakesQuota(string(d.Class)):
				v.add("/storage/quota", errs.ReasonNotForKind, fmt.Sprintf(
					"a %s repository takes no storage quota of its own: the quota of its project bounds what it holds (R-STOR-029)", d.Class))
			case err != nil:
				v.put(errs.InvalidValue("/storage/quota", errs.ReasonNumber, "is a whole number of bytes"))
			case n < quota.MinBytes:
				v.put(errs.AtLeast("/storage/quota", quota.MinBytes, errs.UnitBytes))
			}
		case storageDownloadLinks:
			switch {
			case !bytes.Equal(raw, []byte("true")) && !bytes.Equal(raw, []byte("false")):
				v.put(errs.NotOneOf("/storage/downloadLinks", "true", "false"))
			case !info.ClientDigest:
				v.add("/storage/downloadLinks", errs.ReasonNotForKind, fmt.Sprintf(
					"not every client of the %s format checks the bytes it downloads against a digest, so none of its downloads is ever handed to a signed link (R-STOR-071)", info.ID))
			}
		case "presignedDownloads":
			v.add("/storage/presignedDownloads", errs.ReasonUnknownMember,
				"is no member of storage: the delivery by signed links is the installation's switch, and a repository opts out with storage.downloadLinks: false (R-STOR-014)")
		default:
			v.add("/storage/"+k, errs.ReasonUnknownMember, "is no member of storage, which holds maxUploadSize, quota and downloadLinks (R-STOR-014)")
		}
	}
}

// downloadLinksOf is the effective value of storage.downloadLinks in a stored member: true unless it says false. A member that
// does not read is the default; validation refused it before it was stored.
func downloadLinksOf(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return true
	}
	var s struct {
		DownloadLinks *bool `json:"downloadLinks"`
	}
	if json.Unmarshal(raw, &s) != nil || s.DownloadLinks == nil {
		return true
	}
	return *s.DownloadLinks
}

// withDownloadLinksOff returns the member storage with downloadLinks false and every other member kept: the replay of the part
// downloadLinks of repository.narrowed.
func withDownloadLinksOff(raw json.RawMessage) json.RawMessage {
	members := map[string]json.RawMessage{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &members)
	}
	members[storageDownloadLinks] = json.RawMessage("false")
	out, _ := json.Marshal(members) // raw messages that read and a literal always marshal
	return out
}

// QuotaOf is the repository's own storage quota in bytes, storage.quota of its document (R-STOR-029); 0 for none, and for a class
// that takes none. A value that does not read is none: validation refused it before it was stored.
func QuotaOf(r Repository) int64 {
	if !quota.TakesQuota(string(r.Class)) || len(r.Config) == 0 {
		return 0
	}
	var doc struct {
		Storage struct {
			Quota *int64 `json:"quota"`
		} `json:"storage"`
	}
	if json.Unmarshal(r.Config, &doc) != nil || doc.Storage.Quota == nil {
		return 0
	}
	return *doc.Storage.Quota
}

// QuotaTarget is what a quota's admission decides an upload to the repository on (internal/quota).
func QuotaTarget(r Repository) quota.Target {
	return quota.Target{RepoID: r.NumericID(), Name: r.Name.String(), ProjectID: r.ProjectID, ProjectKey: r.Name.Project, Quota: QuotaOf(r)}
}
