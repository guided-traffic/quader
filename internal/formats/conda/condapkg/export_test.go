package condapkg

import "time"

// PayloadContext is the context of the pass over a payload.
var PayloadContext = payloadContext

// SetPayloadTime lowers the time of the pass over a payload; restore puts it back.
func SetPayloadTime(d time.Duration) (restore func()) {
	old := payloadTime
	payloadTime = d
	return func() { payloadTime = old }
}

// SetInfoEntries lowers the bound of a walk's entries, so that a test crosses it with a few; restore puts it back.
func SetInfoEntries(n int) (restore func()) {
	old := infoEntries
	infoEntries = n
	return func() { infoEntries = old }
}

// SetScriptBounds lowers the bound of a list of files, in bytes, and of the entries of a payload; restore puts both back.
func SetScriptBounds(list int64, entries int) (restore func()) {
	oldList, oldEntries := listBound, payloadEntriesBound
	listBound, payloadEntriesBound = list, entries
	return func() { listBound, payloadEntriesBound = oldList, oldEntries }
}
