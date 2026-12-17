package indexbuild

import "time"

// Trail is how far an index's time trails the database's time (Q-DEB-30): a client whose clock trails the database by less still
// accepts the index and its signatures.
const Trail = 60 * time.Second

// PickDate chooses the time a build dates its index with (R-REPO-081, Q-DEB-30, Q-DEB-40): the database time minus Trail in whole
// seconds, at least one second after the previous index's time, and not before earliest, the first time every key that signs may sign.
// An index's time is never later than the database time minus Trail plus one second: when the rule asks for a later one, wait says how
// long until it is no longer ahead, and the caller asks the database for its time again then.
func PickDate(now time.Time, previous *time.Time, earliest time.Time) (date time.Time, wait time.Duration) {
	date = now.Add(-Trail).UTC().Truncate(time.Second)
	if previous != nil {
		if floor := previous.UTC().Truncate(time.Second).Add(time.Second); floor.After(date) {
			date = floor
		}
	}
	if earliest.After(date) {
		date = earliest.UTC().Truncate(time.Second)
		if date.Before(earliest) {
			date = date.Add(time.Second)
		}
	}
	if ceiling := now.Add(-Trail + time.Second); date.After(ceiling) {
		wait = date.Sub(ceiling)
	}
	return date, wait
}
