package v1

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// The stages of a failed download (remote-curation.md R-CUR-035, Q-CUR-316): the run's five steps, composed by the API from the row's
// failure and its counters, never stored, so a row written before the failure kept its exchanges has them too. The connection's own
// stages (DNS, TCP, TLS) stay the connection test's (R-UI-288); a connection's failure is the reason of the stage it broke.
//
//	plan ──▶ gate ──▶ transfer ──▶ verify ──▶ store
//	 │        │         │            │          │
//	 passed before the failed one (with what it learned) · failed (its code, its exchange) · not_reached after it
//	 skipped: a client's fetch has no plan; transfer, verify and store where every file was stored already
const (
	stagePlan     = "plan"
	stageGate     = "gate"
	stageTransfer = "transfer"
	stageVerify   = "verify"
	stageStore    = "store"
)

// The states of a stage, as the connection test's (R-UI-288).
const (
	stagePassed     = "passed"
	stageFailed     = "failed"
	stageSkipped    = "skipped"
	stageNotReached = "not_reached"
)

// The reasons of a skipped stage.
const (
	// reasonClientFetch: a client's fetch named its file; no plan read documents to name it.
	reasonClientFetch = "client_fetch"
	// reasonAlreadyStored: every file the run took on was stored already.
	reasonAlreadyStored = "already_stored"
)

// downloadStage is one stage as GET downloads/{id} answers it in the row's failure (R-CUR-035): its state, the failure's code as the
// reason of the failed one (a skipped one's why), what it learned, and of the failed one the exchange of its request.
type downloadStage struct {
	Stage    string         `json:"stage"`
	State    string         `json:"state"`
	Reason   *string        `json:"reason"`
	Facts    []stageFact    `json:"facts"`
	Exchange map[string]any `json:"exchange"`
}

// stageFact is a fact a stage learned: a name and a value that is data, as a connection test's facts are.
type stageFact struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// downloadStages composes the stages of a row whose attempt failed, or of a done row that keeps a file's refusal (R-CUR-035); nil
// for a row without a failure. rd is what the caller reads: the failed stage's exchange names the host a redirect ended at only to who
// reads what the upstream wrote (R-CUR-036), and its address only to who reads the addresses (Q-CUR-325).
func downloadStages(r queue.Row, rd failureReader) []downloadStage {
	f := r.Failure
	if f == nil {
		return nil
	}
	failed := failedStage(r, f)
	client := r.Origin == remotecuration.OriginClient
	allPresent := r.Files > 0 && r.Present > 0 && r.Present+r.Refused == r.Files
	order := [...]string{stagePlan, stageGate, stageTransfer, stageVerify, stageStore}
	out := make([]downloadStage, 0, len(order))
	reached := true
	for _, name := range order {
		st := downloadStage{Stage: name, Facts: []stageFact{}}
		switch {
		case name == stagePlan && client:
			st.State, st.Reason = stageSkipped, reasonOf(reasonClientFetch)
		case r.State == remotecuration.StateDone:
			st.State, st.Reason = doneStage(r, f, name, allPresent)
		case !reached:
			st.State = stageNotReached
		case name == failed:
			st.State, st.Reason, reached = stageFailed, reasonOf(f.Code), false
			st.Exchange = stageExchange(f, name, rd)
		case allPresent && (name == stageTransfer || name == stageVerify):
			st.State, st.Reason = stageSkipped, reasonOf(reasonAlreadyStored)
		default:
			st.State = stagePassed
		}
		if st.State == stagePassed || st.State == stageFailed {
			st.Facts = stageFacts(r, name, client)
		}
		if st.State == stageFailed {
			st.Facts = append(st.Facts, failedFacts(f)...)
		}
		out = append(out, st)
	}
	return out
}

// failedStage is the stage a failure broke (Q-CUR-316): a failure of no file is the plan's (the documents that name the files, or what
// the run needed before them), but a run that ran out of time with files begun; a file's failure is the stage of its step, a transfer
// where the step is an exchange's (resolve to body). A success whose content the format refused is the verification's.
func failedStage(r queue.Row, f *remotecuration.Failure) string {
	if f.File == "" && r.Origin != remotecuration.OriginClient && (f.Code != remotecuration.CodeDownloadTimeout || r.Files == 0) {
		return stagePlan
	}
	switch f.Step {
	case remotecuration.StepGate:
		return stageGate
	case remotecuration.StepVerify, remotecuration.StepParse:
		return stageVerify
	case remotecuration.StepStore:
		return stageStore
	}
	return stageTransfer
}

// doneStage is a stage of a done row that keeps the last refusal of a file: the run went on past it, so the stages say what the
// counters say. The gate failed only where it refused every file (the outcome refused).
func doneStage(r queue.Row, f *remotecuration.Failure, name string, allPresent bool) (string, *string) {
	switch name {
	case stagePlan:
		return stagePassed, nil
	case stageGate:
		if r.Files > 0 && r.Refused == r.Files {
			return stageFailed, reasonOf(f.Code)
		}
		return stagePassed, nil
	}
	switch {
	case r.Files > 0 && r.Refused == r.Files:
		return stageNotReached, nil
	case allPresent:
		return stageSkipped, reasonOf(reasonAlreadyStored)
	case r.Stored > 0 || r.Present > 0:
		return stagePassed, nil
	}
	return stageNotReached, nil
}

// stageFacts is what a stage learned, from the row's counters (R-UI-299: "3 files named", "2 stored, 1 already stored · 46.0 MiB"): the
// plan the files the run took on, the gate those it admitted and refused, the transfer the bytes stored, the storing the files stored
// and those stored already. A client's row counts nothing.
func stageFacts(r queue.Row, name string, client bool) []stageFact {
	if client {
		return []stageFact{}
	}
	switch name {
	case stagePlan:
		return []stageFact{{"files", strconv.Itoa(r.Files)}}
	case stageGate:
		return []stageFact{{"admitted", strconv.Itoa(r.Files - r.Refused)}, {"refused", strconv.Itoa(r.Refused)}}
	case stageTransfer:
		return []stageFact{{"bytes", strconv.FormatInt(r.Bytes, 10)}}
	case stageStore:
		return []stageFact{{"stored", strconv.Itoa(r.Stored)}, {"present", strconv.Itoa(r.Present)}}
	}
	return []stageFact{}
}

// failedFacts are what the failed stage adds of the failure: the file, the bytes received of those announced, and the bound.
func failedFacts(f *remotecuration.Failure) []stageFact {
	var out []stageFact
	if f.File != "" {
		out = append(out, stageFact{"file", f.File})
	}
	if f.Received > 0 {
		out = append(out, stageFact{"received", strconv.FormatInt(f.Received, 10)})
	}
	if f.Expected > 0 {
		out = append(out, stageFact{"expected", strconv.FormatInt(f.Expected, 10)})
	}
	if b := f.Bound; b != nil {
		out = append(out, stageFact{"bound", b.Name}, stageFact{"limit", strconv.FormatInt(b.Limit, 10)},
			stageFact{"value", strconv.FormatInt(b.Value, 10)})
	}
	return out
}

// stageExchange is the failed stage's exchange: the plan's last answer for the plan, the file's for any other stage; nil where the
// attempt kept none of that role.
func stageExchange(f *remotecuration.Failure, stage string, rd failureReader) map[string]any {
	role := remotecuration.ExchangeFile
	if stage == stagePlan {
		role = remotecuration.ExchangePlan
	}
	for i := len(f.Exchanges) - 1; i >= 0; i-- {
		if f.Exchanges[i].Role == role {
			x, _, _ := exchangeView(f.Exchanges[i], rd)
			return x
		}
	}
	return nil
}

func reasonOf(s string) *string { return &s }
