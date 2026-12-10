package jobs

// Unit is what a job's progress counts (R-API-015, Q-UI-1885): a code of a closed list, which the job API sends as `progress.unit`
// (the schema JobProgressUnit) and the screens say in the reader's language, in the singular or the plural by the count. A handler
// passes one of these to [Run.SaveProgress]; a job that counts something new adds a constant here, its value to the schema's enum and
// its words to the screens, and the tests of both sides fail until all three agree.
type Unit string

// The units of the handlers' progress.
const (
	// UnitItems counts stored items: a repository's deletion, a delete of a folder's items, a remote's store of its upstream, the
	// delete of a remote's cache.
	UnitItems Unit = "items"
	// UnitVersions counts package versions: the evaluation of the vulnerability findings.
	UnitVersions Unit = "versions"
	// UnitPackages counts packages: the grading of the package rows of the list's grades.
	UnitPackages Unit = "packages"
	// UnitManifests counts image manifests: the image scan.
	UnitManifests Unit = "manifests"
	// UnitRecords counts records of a vulnerability source's archive: the sync of a source.
	UnitRecords Unit = "records"
	// UnitSteps counts the steps of the system's probe job.
	UnitSteps Unit = "steps"
)

// Units lists every unit, in the order of the constants.
func Units() []Unit {
	return []Unit{UnitItems, UnitVersions, UnitPackages, UnitManifests, UnitRecords, UnitSteps}
}
