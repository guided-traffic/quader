package audit

import (
	"bytes"
	"encoding/json"
)

// clipJob bounds every member of a CI token's job as the row bounds every other text (claim values are a verified token's,
// but their length is the CI system's); nil stays nil.
func clipJob(j *CIJob) *CIJob {
	if j == nil {
		return nil
	}
	return &CIJob{
		Issuer: clip(j.Issuer, maxText), RepositoryID: clip(j.RepositoryID, maxText), RepositoryPath: clip(j.RepositoryPath, maxText),
		Ref: clip(j.Ref, maxText), Environment: clip(j.Environment, maxText), PipelineID: clip(j.PipelineID, maxText),
		JobID: clip(j.JobID, maxText), TriggeredBy: clip(j.TriggeredBy, maxText),
	}
}

// jobOf reads the column actor_ci: nil for SQL NULL (read as the JSON null) and for a value that is no job object, which the
// insert never writes.
func jobOf(raw []byte) *CIJob {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil
	}
	var j CIJob
	if json.Unmarshal(raw, &j) != nil {
		return nil
	}
	return &j
}
