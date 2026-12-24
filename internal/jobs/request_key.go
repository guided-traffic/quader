package jobs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// RequestKey is the dedup key of a job that does what one request asked: the kind and the SHA-256 of parts, everything the job runs
// with (the request with all its options, the ids of what it names, the subject that asked). The same request of the same caller finds
// its running job, and every other one gets a job of its own (storage.md Q-STOR-867). Hand it whole structs rather than chosen
// fields, so that an option added later is in the key too. The parts stand in a JSON array, so no text of one can pass for another's,
// and a long path stays out of the key's indexes.
func RequestKey(kind string, parts ...any) (string, error) {
	b, err := json.Marshal(parts)
	if err != nil {
		return "", fmt.Errorf("jobs: request key of %q: %w", kind, err)
	}
	sum := sha256.Sum256(b)
	return kind + ":" + hex.EncodeToString(sum[:]), nil
}
