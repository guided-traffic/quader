package remotecuration

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// Sentence is Quader's sentence of a failure for a person (R-CUR-011, R-CUR-034): what failed, whose it was (the upstream, the connection
// or Quader itself), the engine's own words where it has any, and what helps or whether another attempt can end otherwise. A refusal of
// Quader's never reads as the upstream's. where names the upstream: the host asked, the preset's name said in place of a withheld
// address (Q-CUR-325), or "" for "the upstream".
func (f Failure) Sentence(where, engine string) string {
	s := f.classSentence(where)
	if engine != "" {
		s += " " + engine
	}
	switch f.Recourse(false) {
	case RetryMayPass:
		if f.Class != ClassUpstreamRateLimited && f.Class != ClassCircuitOpen && f.Class != ClassStorage && !f.Bound.ofTime() && !f.saysNext() {
			s += " A later attempt may succeed."
		}
	case RetryRepeats:
		if f.Code != CodeDownloadTimeout {
			s += " Another attempt ends the same."
		}
	}
	return s
}

// saysNext: the first sentence of f says already what the next attempt does.
func (f Failure) saysNext() bool { return f.Code == errs.CodeServerBusy || f.Code == CodePreempted }

// What is the first sentence of [Failure.Sentence] alone, with "the upstream" in the place of its host: what failed and whose it was,
// without the engine's words and without what follows, for a reader who is told no address (a copy's result, storage.md Q-STOR-21860).
func (f Failure) What() string { return f.classSentence("") }

// classSentence is the first sentence of a failure: what failed and whose it was.
func (f Failure) classSentence(where string) string {
	status := ""
	if f.Status != 0 {
		status = " (status " + strconv.Itoa(f.Status) + ")"
	}
	switch f.Class {
	case ClassUpstreamNotFound:
		return orUpstream(where) + " does not have the file."
	case ClassUpstreamAuth:
		return orUpstream(where) + " refused the repository's credentials" + status + "; check the remote's credentials."
	case ClassUpstreamRateLimited:
		s := orUpstream(where) + " is rate limiting Quader" + status
		if f.RetryAfter > 0 {
			s += " and asked to wait " + strconv.Itoa(f.RetryAfter) + " s"
		}
		return s + "; Quader asks again after the wait, and the wait is no failed attempt of the file."
	case ClassUpstreamError:
		return orUpstream(where) + " answered with an error of its own" + status + "."
	case ClassUpstreamUnexpected:
		return orUpstream(where) + " answered in a way Quader does not act on" + status + "."
	case ClassUpstreamInvalid:
		return orUpstream(where) + " answered with a success" + status + ", and what it sent" + f.bytesOf() + " is not what the format's protocol says."
	case ClassIntegrity:
		return orUpstream(where) + " sent bytes that do not match what they are checked against."
	case ClassNetwork:
		if f.Code == errs.CodeUpstreamBodyShort {
			return "The connection to " + orTheUpstream(where) + " ended before the whole answer arrived" + f.bytesOf() + "."
		}
		return "The connection to " + orTheUpstream(where) + " failed at the step " + string(f.Step) + "; check the address, the network and the proxy settings."
	case ClassTLS:
		switch f.Code {
		case errs.CodeTLSUntrusted:
			return "The TLS certificate of " + orTheUpstream(where) + " is not trusted by this installation; add its CA to proxy.outbound.tls.ca_files."
		case errs.CodeOutboundProxyTLSFailed:
			return "The secure connection to the outbound proxy failed."
		}
		return "The secure connection to " + orTheUpstream(where) + " failed."
	case ClassEgressDenied:
		return "Quader's egress address policy refuses the address of " + orTheUpstream(where) + " (proxy.outbound.address_policy)."
	case ClassConfiguration:
		return "The remote's own configuration stops the request; a Maintainer or an administrator corrects it in the repository's settings."
	case ClassContentRefused:
		return "Quader does not accept what " + orTheUpstream(where) + " sent for this file."
	case ClassGateRefused:
		return "A gate of Quader refused the file before it was fetched."
	case ClassCircuitOpen:
		if f.Code == errs.CodeUpstreamPause {
			return "The upstream asked Quader to wait before it asks again, so nothing was sent; the next attempt waits that long."
		}
		return "Quader holds the upstream as unavailable for now (its circuit is open or the repository is offline); the next attempt waits for it."
	case ClassBound:
		if f.Code == errs.CodeUpstreamPaced {
			return "Quader holds this download until the remote's requests a minute (limits.maxUpstreamRequestsPerMinute) leave a turn for it."
		}
		switch b := f.Bound; {
		case b.ofTime():
			return "Quader did not finish reading the file within " + errs.CountText(b.Limit) + " s, so nothing was stored. No setting raises this limit; " +
				"another attempt reads it again."
		case b != nil:
			return "Quader does not take this: " + b.crossed() + "." + b.raises()
		}
		return "Quader stopped the download at a bound of its own."
	case ClassStorage:
		return "Quader could not store the file."
	case ClassInternal:
		switch f.Code {
		case errs.CodeServerBusy:
			return "This server had no memory free to read the file, so nothing was stored. Nothing is wrong with the upstream; the next attempt waits for room."
		case CodePreempted:
			return "A client's fetch took the repository's background slot; the next attempt goes on."
		}
	}
	return "The download failed inside Quader at the step " + string(f.Step) + "."
}

// crossed is what the answer had and the most Quader takes of it: a size as a size, a count as a count. A reader of an archive stops where
// the bound is crossed, so its value is no size of the archive and is not said ("more than 100 times", never "101 times"), and neither is a
// size that reads as the limit does.
func (b *FailureBound) crossed() string {
	k, ok := errs.BoundKeyOf(b.Key)
	switch {
	case !ok:
		return errs.CountText(b.Value) + " where a bound of its own takes " + errs.CountText(b.Limit)
	case k.OfArchive() || k.Unit() == errs.BoundAsRatio:
		return k.Past(b.Limit)
	case k.Unit() == errs.BoundInBytes:
		value, limit := errs.SizeText(b.Value), errs.SizeText(b.Limit)
		if value == limit {
			return k.Past(b.Limit)
		}
		return k.Words() + " is " + value + ", more than the " + limit + " it reads"
	}
	return errs.CountText(b.Value) + " " + k.Words() + ", more than the " + errs.CountText(b.Limit) + " it reads"
}

// raises says who raises the bound, in a sentence after the refusal (R-UI-299).
func (b *FailureBound) raises() string {
	switch b.RaisedBy {
	case errs.RaisedByNobody:
		return " No setting raises this limit."
	case errs.RaisedByOperator:
		return " An operator can raise the limit as " + b.Setting + "."
	case errs.RaisedByRepository:
		return " A Maintainer or Owner can raise the limit in the repository's settings (" + b.Setting + ")."
	}
	return ""
}

// entrySays begins the sentence of [AtEntry].
const entrySays = "The reader stood at the entry "

// AtEntry is the sentence of a failure's detail that names the archive's entry a reader stood at. The name is the upstream's word: it goes
// to who reads what the upstream wrote alone ([Failure.WithoutEntry]).
func AtEntry(name string) string { return entrySays + strconv.Quote(name) + "." }

// WithoutEntry is the detail without the sentence of [AtEntry], for a reader who does not read what the upstream wrote (Q-CUR-268).
func (f Failure) WithoutEntry() string {
	before, after, found := strings.Cut(f.Detail, " "+entrySays)
	if !found {
		return f.Detail
	}
	quoted, err := strconv.QuotedPrefix(after)
	if err != nil {
		return before // cut inside the name ([Failure.Fit])
	}
	return before + strings.TrimPrefix(after[len(quoted):], ".")
}

// bytesOf is " (100 of 300 bytes)", " (300 bytes)" or "" for a failure that counted none.
func (f Failure) bytesOf() string {
	switch {
	case f.Expected > 0:
		return " (" + errs.CountText(f.Received) + " of " + errs.CountText(f.Expected) + " bytes)"
	case f.Received > 0:
		return " (" + errs.CountText(f.Received) + " bytes)"
	}
	return ""
}

func orTheUpstream(host string) string {
	if host == "" {
		return "the upstream"
	}
	return host
}

func orUpstream(host string) string {
	if host == "" {
		return "The upstream"
	}
	return host
}

// RefetchCause is the sentence a failed fetch begins with when it should restore a stored copy Quader could not read (damage, its
// blob's content state): the damaged or missing copy is why the upstream was asked (Q-REPO-701, Q-REPO-702).
func RefetchCause(damage string) string {
	if damage == "corrupt" {
		return "Quader fetched this file again because every stored copy of it is damaged."
	}
	return "Quader fetched this file again because no stored copy of it was there."
}

// RefetchCause is the cause the failure's detail begins with, or "": a sentence composed again for a reader without the addresses
// begins with it as well (Q-REPO-702), since it names no address.
func (f Failure) RefetchCause() string {
	for _, damage := range []string{"corrupt", "missing"} {
		if c := RefetchCause(damage); strings.HasPrefix(f.Detail, c) {
			return c
		}
	}
	return ""
}

// Addresses are the addresses a failure and its remote (the upstream's address of its configuration) name, each with its host and its
// host name: a sentence for a reader without the addresses holds none of them (Q-CUR-325, storage.md Q-STOR-21860).
func (f Failure) Addresses(remote string) []string {
	raw := []string{f.Address, f.Target, remote}
	for _, x := range f.Exchanges {
		raw = append(raw, x.Address, x.AnsweredHost)
	}
	var out []string
	for _, a := range raw {
		if a == "" {
			continue
		}
		out = append(out, a)
		if u, err := url.Parse(a); err == nil && u.Host != "" {
			out = append(out, u.Host, u.Hostname())
		}
	}
	return out
}
