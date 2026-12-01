package statusbadge

import "time"

// The classes of a clean check (malware.Age of the main installation, MalwareAge of the API).
const (
	AgeCurrent = "current"
	AgeOlder   = "older"
	AgeDue     = "due"
	AgeOverdue = "overdue"
)

// CheckedWith is what the class of a check is computed from: the member's verdict and the signature set it was made with.
type CheckedWith struct {
	State           string
	Reason          string
	Database        string
	DatabaseBuiltAt time.Time
}

// Today is the signature set in use as a Bastion's catalogue states it (malware-scanning.md R-MAL-042): its name, when it was built, and
// the bounds of the rescan in days.
type Today struct {
	Version          string
	BuiltAt          time.Time
	CycleDays        float64
	OverdueAfterDays float64
}

// AgeBySignatures is how current a check is where the answer carries no class: a Bastion's catalogue keeps none of what a new set or a
// download changes (Q-MAL-133), so the class follows from the dates of the signatures alone, as the scan pressure of R-MAL-037 without
// its demand and its request (R-UI-258, R-MAL-043): due once today's set is CycleDays newer than the check's, overdue OverdueAfterDays
// after that, otherwise current when the check's set is today's or as new as it and older when it is not. A too_large verdict waits for
// its limits, never for newer signatures (R-MAL-008), and is never due by them. "" without a verdict, without today's set and without
// the date of the check's set.
//
// It is ageBySignatures of web/src/app/shared/malware/malware-age.ts, the rule of a Bastion's pages; both suites read one case table,
// web/src/app/shared/malware/malware-age.cases.json, so a Bastion's badge and the page it links to never class a check differently. It
// lives here, beside the renderer, because a Bastion imports nothing of the main installation (R-BAS-001).
func AgeBySignatures(m CheckedWith, today *Today) string {
	if m.State == "pending" || today == nil || today.Version == "" || today.BuiltAt.IsZero() || m.DatabaseBuiltAt.IsZero() {
		return ""
	}
	// The set in use itself is current whatever its dates say (a set the installation imported again keeps its name).
	if m.Database == today.Version {
		return AgeCurrent
	}
	days := float64(today.BuiltAt.Sub(m.DatabaseBuiltAt)) / float64(24*time.Hour)
	if m.Reason != "too_large" {
		if days >= today.CycleDays+today.OverdueAfterDays {
			return AgeOverdue
		}
		if days >= today.CycleDays {
			return AgeDue
		}
	}
	if days <= 0 {
		return AgeCurrent
	}
	return AgeOlder
}
