// Package rotationwait waits out a break-glass rotation for the e2e suites (R-AUTH-014, Q-AUTH-610).
//
// A replica whose mounted file still holds the password another replica's newer one replaced answers the local login
// 503 break_glass_rotating with Retry-After check_interval, until its kubelet delivers the rotated Secret (within the
// 2 minutes of R-HA-030). A long-lived dev cluster meets that window whenever the internal-secrets-operator rotates the
// Secret (every 24 h, Q-AUTH-194); a fresh cluster never does. The answer is a designed one, so a sign-in that gets it
// waits for the Retry-After and asks again. Nothing else is retried: any other status, and any other 503 (server_busy,
// a down replica), is returned to the caller as it is.
package rotationwait

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// Code is the problem code of the refusal (errs.CodeBreakGlassRotating).
const Code = "break_glass_rotating"

// MaxWait caps the total wait of one sign-in: a kubelet delivers the Secret within 2 minutes, a minute more covers the
// 10 s a replica needs to notice the file and a Retry-After that rounds up.
const MaxWait = 3 * time.Minute

// Answer is what the caller's request got.
type Answer struct {
	Status int
	Header http.Header
	Body   []byte
}

// Rotating reports whether the answer is the refusal of a rotation: 503 with the problem code break_glass_rotating.
func (a Answer) Rotating() bool {
	if a.Status != http.StatusServiceUnavailable {
		return false
	}
	var p struct {
		Code string `json:"code"`
	}
	return json.Unmarshal(a.Body, &p) == nil && p.Code == Code
}

// RetryAfter is the Retry-After header in seconds, 1 when it is absent or unusable.
func (a Answer) RetryAfter() time.Duration {
	if s, err := strconv.Atoi(a.Header.Get("Retry-After")); err == nil && s >= 1 {
		return time.Duration(s) * time.Second
	}
	return time.Second
}

// Wait is the shared helper: it calls do, and while the answer is the refusal it sleeps the Retry-After (plus one
// second for the replica that answers the next request) and calls again. The total sleep is capped at maxWait; a
// refusal that lasts longer returns an error. logf says what is waited for; sleep is time.Sleep outside tests.
func Wait(do func() Answer, maxWait time.Duration, sleep func(time.Duration), logf func(string, ...any)) (Answer, error) {
	var waited time.Duration
	for {
		a := do()
		if !a.Rotating() {
			return a, nil
		}
		d := a.RetryAfter() + time.Second
		if waited+d > maxWait {
			return a, fmt.Errorf("the break-glass login is still refused for a rotation (503 %s) after waiting %s, limit %s", Code, waited, maxWait)
		}
		if logf != nil {
			logf("break-glass rotation (R-AUTH-014): waiting %s for the Retry-After, %s waited so far", d, waited)
		}
		sleep(d)
		waited += d
	}
}
