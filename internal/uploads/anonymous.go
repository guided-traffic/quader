package uploads

import (
	"crypto/sha256"

	"github.com/google/uuid"
)

// anonymousVersion is the UUID version of an anonymous caller's key. The ids of principals and tokens are random or by time (4 and 7),
// so no caller with a credential has a key of this version, and nobody signs in as one.
const anonymousVersion = 8

// AnonymousKey is the principal an anonymous caller's sessions are recorded with: a UUID computed from its address, the prefix that also
// bounds the rate of its requests (limits.AddressPrefix). A session belongs to the address that started it and the caps count per address,
// so one address neither fills the caps of another nor continues its uploads (R-STOR-011, Q-STOR-8790). The host's decision refuses an
// anonymous `deploy` before any session is asked for (R-AUTHZ-003), so no request reaches this today.
func AnonymousKey(address string) string {
	sum := sha256.Sum256([]byte("quader.uploads.anonymous\x00" + address))
	id := uuid.UUID(sum[:16])
	id[6] = id[6]&0x0f | anonymousVersion<<4
	id[8] = id[8]&0x3f | 0x80
	return id.String()
}

// isAnonymous reports whether principal is no principal's: an [AnonymousKey], or none.
func isAnonymous(principal string) bool {
	id, err := uuid.Parse(principal)
	return principal == "" || err == nil && id.Version() == anonymousVersion
}
