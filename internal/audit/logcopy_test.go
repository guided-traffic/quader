package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/observability"
)

// logLines writes the log copy of r as the product does (the process's logger, with the longest replica name and the source of every
// record) and returns the lines: each holds the bound, is a JSON document and names the event.
func logLines(t *testing.T, bound config.ByteSize, r row) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	replica := strings.Repeat("r", 253)
	log := observability.NewLogging(config.Log{Level: "info", Format: "json", AddSource: true}, &out, observability.WithIdentity(replica, "worker"))
	r.ID, r.Action, r.At, r.Replica = "01890a5d-ac96-774b-bcce-b302099a8057", "wtest.created", time.Unix(1_700_000_000, 0).UTC().Format(time.RFC3339Nano), replica
	w := newWriter(Options{Log: log.Stream(observability.StreamAudit), Config: config.Audit{LogLineMaxBytes: bound}}, &fakeSink{})
	w.logCopy(r)
	if bound == 0 {
		bound = 64 * config.KiB
	}
	var lines []map[string]any
	for line := range bytes.Lines(out.Bytes()) {
		if len(line) > int(bound) {
			t.Errorf("line %d has %d bytes, more than the bound of %d", len(lines)+1, len(line), bound)
		}
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatalf("line %d is no JSON document: %v", len(lines)+1, err)
		}
		if m["id"] != r.ID || m["action"] != r.Action || m["log"] != "audit" || m["occurred_at"] != r.At {
			t.Errorf("line %d does not name the event: id %v, action %v", len(lines)+1, m["id"], m["action"])
		}
		if _, ok := m["details"].(map[string]any); !ok {
			t.Errorf("the details of line %d are no JSON object", len(lines)+1)
		}
		lines = append(lines, m)
	}
	return lines
}

// joined puts the parts of an event's details together as a reader does: objects by their names, lists one after the other. An event of
// one line has no parts.
func joined(t *testing.T, lines []map[string]any) map[string]any {
	t.Helper()
	var merge func(into, from map[string]any)
	merge = func(into, from map[string]any) {
		for k, v := range from {
			switch have := into[k].(type) {
			case nil:
				into[k] = v
			case []any:
				into[k] = append(have, v.([]any)...)
			case map[string]any:
				merge(have, v.(map[string]any))
			default:
				t.Errorf("member %q stands in two parts", k)
			}
		}
	}
	all := map[string]any{}
	for i, l := range lines {
		if len(lines) == 1 && l["details_part"] == nil && l["details_parts"] == nil {
			return l["details"].(map[string]any)
		}
		if l["details_part"] != float64(i+1) || l["details_parts"] != float64(len(lines)) {
			t.Errorf("line %d is part %v of %v, want %d of %d", i+1, l["details_part"], l["details_parts"], i+1, len(lines))
		}
		merge(all, l["details"].(map[string]any))
	}
	return all
}

func document(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func longList(name string, n, size int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s-%04d-%s", name, i, strings.Repeat("x", size))
	}
	return out
}

// namedLikeSecrets are members whose names contain "token" or "credential" and whose values say what the event is about.
func namedLikeSecrets() map[string]any {
	return map[string]any{"credential": "basic", "tokenId": "01890a5d-ac96-774b-bcce-b302099a8057", "tokensRevoked": float64(2)}
}

func TestR_OPS_015_ALongEventIsSeveralWholeLinesOfTheLog(t *testing.T) {
	details := map[string]any{
		"added":        longList("added", 1000, 480),
		"reason":       "a short member",
		"reservations": map[string]any{"reserved": longList("reserved", 1000, 480), "unreserved": longList("unreserved", 3, 10)},
		"count":        float64(2003),
		// Characters a log line escapes take more room there than in the event.
		"separators": longList("\u2028\"\\\u0001", 200, 50),
	}
	maps.Copy(details, namedLikeSecrets())
	raw := document(t, details)
	if len(raw) > MaxDocument || len(raw) < 900<<10 {
		t.Fatalf("the details have %d bytes, want nearly %d", len(raw), MaxDocument)
	}
	for _, bound := range []config.ByteSize{0, 32 * config.KiB, 256 * config.KiB, 2 * config.MiB} {
		t.Run(fmt.Sprint(bound), func(t *testing.T) {
			lines := logLines(t, bound, row{ActorType: "user", ActorName: "alice", Details: raw})
			if bound == 2*config.MiB {
				if len(lines) != 1 || lines[0]["details_part"] != nil {
					t.Fatalf("%d lines under a bound the event fits, want one without a part", len(lines))
				}
				return
			}
			if len(lines) < 2 {
				t.Fatalf("%d lines, want several", len(lines))
			}
			if got := joined(t, lines); !reflect.DeepEqual(got, details) {
				t.Errorf("the parts together are not the details; members %v", slices.Sorted(maps.Keys(got)))
			}
		})
	}
}

func TestR_OPS_015_AValueLongerThanALineIsNamedBySizeAndDigest(t *testing.T) {
	text := strings.Repeat("<long> & \"quoted\" ", 20_000)
	item := map[string]any{"b": text, "a": "1"}
	digest := func(s string) map[string]any {
		sum := sha256.Sum256([]byte(s))
		return map[string]any{"bytes": float64(len(s)), "sha256": hex.EncodeToString(sum[:])}
	}
	quoted := `"` + strings.ReplaceAll(text, `"`, `\"`) + `"`
	named := map[string]any{strings.Repeat("n", 300): "1", "text": text}
	got := joined(t, logLines(t, 0, row{ActorType: "user", Details: document(t, map[string]any{
		"text": text, "short": "kept", "items": []any{"first", item, "last"}, "names": named,
	})}))
	want := map[string]any{
		// A string by its own bytes, anything else by its compact JSON with the names in order.
		"text": digest(text), "short": "kept", "items": []any{"first", digest(`{"a":"1","b":` + quoted + `}`), "last"},
		"names": digest(`{"` + strings.Repeat("n", 300) + `":"1","text":` + quoted + `}`),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("details =\n%.600v\nwant\n%.600v", got, want)
	}
}

func TestR_OPS_015_AnOrdinaryEventIsOneLineOfTheLog(t *testing.T) {
	lines := logLines(t, 0, row{ActorType: "user", ActorName: "alice", Path: "/a", Details: json.RawMessage(`{"digest":"sha256:0"}`)})
	if len(lines) != 1 {
		t.Fatalf("%d lines, want one", len(lines))
	}
	for _, k := range []string{"details_part", "details_parts"} {
		if v, ok := lines[0][k]; ok {
			t.Errorf("%s = %v on an event of one line", k, v)
		}
	}
	if got := lines[0]["details"]; !reflect.DeepEqual(got, map[string]any{"digest": "sha256:0"}) {
		t.Errorf("details = %v", got)
	}
}

// The log copy says what the table says: the details were scrubbed by what their strings hold, and no member is judged by its name.
func TestR_OPS_015_TheLogCopyHoldsEveryMemberOfTheDetails(t *testing.T) {
	want := namedLikeSecrets()
	lines := logLines(t, 0, row{ActorType: "user", Project: "web", Details: document(t, want)})
	if len(lines) != 1 || !reflect.DeepEqual(lines[0]["details"], want) {
		t.Errorf("%d lines, details = %v, want one with %v", len(lines), lines[0]["details"], want)
	}
	if got := lines[0]["project"]; got != "web" {
		t.Errorf("project = %v of an event that names no repository, want web", got)
	}
}

// The event's own fields are bounded in the table's bytes; a line may need six times as many. They leave the details their room.
func TestR_OPS_015_TheEventsOwnFieldsLeaveRoomForTheDetails(t *testing.T) {
	text, long := strings.Repeat("\x01", maxText), strings.Repeat("\x01", maxLongTxt)
	r := row{
		ActorType: "ci_job", ActorName: text, AuthMethod: text, UserAgent: long, TraceID: text, Endpoint: text, ResourceType: text,
		ResourceID: text, ResourceName: text, Repository: text, Project: text, Path: long, Reason: text, SourceIP: "192.0.2.1",
		ActorID: "01890a5d-ac96-774b-bcce-b302099a8057", TokenID: "01890a5d-ac96-774b-bcce-b302099a8057", Category: "repository", Outcome: "success",
		ActorCI: &CIJob{Issuer: text, RepositoryID: text, RepositoryPath: text, Ref: text, Environment: text, PipelineID: text, JobID: text, TriggeredBy: text},
	}
	details := map[string]any{"added": longList("added", 100, 400), "count": float64(100)}
	r.Details = document(t, details)
	for _, bound := range []config.ByteSize{0, 32 * config.KiB} {
		lines := logLines(t, bound, r)
		if got := joined(t, lines); !reflect.DeepEqual(got, details) {
			t.Errorf("bound %d: the parts together are not the details", bound)
		}
		if p, _ := lines[0]["path"].(string); p == "" || strings.Trim(p, "\x01") != "" {
			t.Errorf("bound %d: path = %.40q, want the beginning of the event's", bound, p)
		}
	}
	// A name that the log's own scrubber makes longer counts as it is written.
	r = row{ActorType: "user", ResourceName: strings.Repeat("?sig=a", 170), Details: r.Details}
	logLines(t, 32*config.KiB, r)
}
