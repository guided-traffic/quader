// Package servedknown decides whether the downloads a Bastion served from its cache are known at the main installation (R-BAS-140), for
// the sweeps that delete by a last download. It holds no part of the Bastion interface.
package servedknown

import (
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// Entry is a registration that distributes a repository and may leave its downloads unknown at the main installation (R-BAS-140):
// its name, its last report and the last download it served but lost (zero for none). The sweeps that delete by a last download read
// these (storage.md R-STOR-038, R-STOR-045, formats/oci.md R-OCI-018, formats/maven.md R-MVN-009).
type Entry struct {
	Bastion  string
	Reported time.Time
	Lost     time.Time
}

// Why says, per registration, why the downloads of a repository are not known to a sweep at now that looks back to start:
// a report overdue by more than iface.ServedOverdue, or a download lost at or after start. Empty when every registration's downloads are known.
func Why(es []Entry, now, start time.Time) []string {
	var out []string
	for _, e := range es {
		switch {
		case now.Sub(e.Reported) > iface.ServedOverdue:
			out = append(out, fmt.Sprintf("the Bastion %s distributes it and last reported the downloads it served from its cache at %s, more than %d "+
				"minutes before", e.Bastion, e.Reported.UTC().Format(time.RFC3339), int(iface.ServedOverdue.Minutes())))
		case !e.Lost.IsZero() && !e.Lost.Before(start):
			out = append(out, fmt.Sprintf("the Bastion %s distributes it and lost its count of downloads served from its cache at %s, within the period",
				e.Bastion, e.Lost.UTC().Format(time.RFC3339)))
		}
	}
	return out
}
