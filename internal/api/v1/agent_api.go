package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"github.com/guided-traffic/quader/internal/agent"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
)

// The assistant (agent.md): its instance setting under /api/v1/settings/agent (R-AGENT-001), whether it is on, and a turn
// (R-AGENT-002), whose read tools run through this server's own router with the turn's context (R-AGENT-006).

// AgentServices are what the assistant's operations need; a nil Store answers them with 503.
type AgentServices struct {
	Store  *agent.Store
	Runner *agent.Runner
	// Client is the outbound client of the purpose agent_model, for the endpoint test.
	Client *http.Client
}

func (s *Server) agentStore() (*agent.Store, error) {
	if s.o.Agent.Store == nil {
		return nil, unavailable("The assistant")
	}
	return s.o.Agent.Store, nil
}

func agentSettingsRep(in agent.Settings) gen.AgentSettings {
	out := gen.AgentSettings{
		EndpointUrl: in.EndpointURL, Model: in.Model, DocsSearchUrl: in.DocsSearchURL, DocsSearchDeclared: in.DocsSearchDeclared,
		Limits:    gen.AgentLimits{TurnsPerDay: in.TurnsPerDay, TokensPerDay: in.TokensPerDay},
		Available: in.Available(), Revision: in.Revision, UpdatedAt: in.UpdatedAt,
	}
	switch {
	case in.Key.Ref != nil:
		out.ApiKey = &gen.SecretField{SecretRef: &gen.SecretReference{File: in.Key.Ref.File}}
	case in.Key.Set:
		set := gen.SecretFieldSet(true)
		out.ApiKey = &gen.SecretField{Set: &set}
	}
	return out
}

// agentKeyOf reads the key of a request: a value or a reference; keep is a {"set": true} alone.
func agentKeyOf(f gen.SecretField) (in *agent.SecretInput, keep bool, err error) {
	switch {
	case f.Set != nil && (f.Value != nil || f.SecretRef != nil):
		return nil, false, agentInvalidKey(`give "set", "value" or "secretRef" alone`)
	case f.Set != nil && !bool(*f.Set):
		return nil, false, agentInvalidKey(`"set" is the marker of a stored value and is only ever true`)
	case f.Set != nil:
		return nil, true, nil
	case f.Value == nil && f.SecretRef == nil:
		return nil, false, agentInvalidKey(`must hold "value" or "secretRef"`)
	}
	in = &agent.SecretInput{}
	if f.Value != nil {
		v := observability.Secret(*f.Value)
		in.Value = &v
	}
	if f.SecretRef != nil {
		in.Ref = &repository.SecretRef{File: f.SecretRef.File}
	}
	return in, false, nil
}

func agentInvalidKey(detail string) error {
	return errs.E(errs.Invalid, errs.CodeValidation, "The assistant's setting breaks one or more rules.",
		errs.WithFields(errs.FieldError{Pointer: "/apiKey", Code: "invalid_secret", Detail: detail}))
}

// GetAgentSettings implements GET /api/v1/settings/agent.
func (s *Server) GetAgentSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.agentStore()
	var cur agent.Settings
	if err == nil {
		cur, err = st.Get(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, cur.Revision, "")
	writeJSON(w, r, http.StatusOK, agentSettingsRep(cur))
}

// agentPatchBody is the body of a merge patch: raw members, so that an absent member, a null and a value differ.
type agentPatchBody struct {
	EndpointURL   json.RawMessage `json:"endpointUrl"`
	Model         json.RawMessage `json:"model"`
	APIKey        json.RawMessage `json:"apiKey"`
	DocsSearchURL json.RawMessage `json:"docsSearchUrl"`
	Limits        json.RawMessage `json:"limits"`
}

// agentPatch reads a merge patch: a null string member is empty, a null apiKey removes the key, {"set": true} keeps it, and limits
// is a patch of its own whose members cannot be removed.
func agentPatch(in agentPatchBody) (agent.Patch, error) {
	var p agent.Patch
	err := errorsFirst(
		func() (e error) { p.EndpointURL, e = patchString(in.EndpointURL, "/endpointUrl"); return },
		func() (e error) { p.Model, e = patchString(in.Model, "/model"); return },
		func() (e error) { p.DocsSearchURL, e = patchString(in.DocsSearchURL, "/docsSearchUrl"); return },
		func() error {
			if in.Limits == nil {
				return nil
			}
			var l gen.AgentLimitsPatch
			if string(in.Limits) == "null" {
				return malformed("/limits", "type", "the value must be an object of turnsPerDay and tokensPerDay", nil)
			}
			if err := StrictUnmarshal(in.Limits, &l); err != nil {
				return err
			}
			p.TurnsPerDay, p.TokensPerDay = l.TurnsPerDay, l.TokensPerDay
			return nil
		},
		func() error {
			switch {
			case in.APIKey == nil:
				return nil
			case string(in.APIKey) == "null":
				p.ClearKey = true
				return nil
			}
			var f gen.SecretField
			if err := StrictUnmarshal(in.APIKey, &f); err != nil {
				return malformed("/apiKey", "type", `the value must be null or an object of "value", "secretRef" or "set"`, err)
			}
			k, keep, err := agentKeyOf(f)
			if err == nil && !keep {
				p.Key = k
			}
			return err
		},
	)
	return p, err
}

// UpdateAgentSettings implements PATCH /api/v1/settings/agent.
func (s *Server) UpdateAgentSettings(w http.ResponseWriter, r *http.Request, _ gen.UpdateAgentSettingsParams) {
	st, err := s.agentStore()
	var rev int64
	if err == nil {
		rev, err = s.agentRevision(r, st)
	}
	var raw []byte
	if err == nil {
		raw, err = ReadMergePatch(w, r, s.bodyLimit())
	}
	var body agentPatchBody
	if err == nil {
		err = StrictUnmarshal(raw, &body)
	}
	var patch agent.Patch
	if err == nil {
		patch, err = agentPatch(body)
	}
	var cur agent.Settings
	if err == nil {
		cur, err = st.Update(r.Context(), ActorFrom(httpcaller.PrincipalFrom(r.Context())), rev, patch)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, cur.Revision, "")
	writeJSON(w, r, http.StatusOK, agentSettingsRep(cur))
}

// agentRevision is the revision the If-Match of a write names, `*` standing for the current one; another is the 412 of a stale one.
func (s *Server) agentRevision(r *http.Request, st *agent.Store) (int64, error) {
	pre, err := ParseIfMatch(r)
	if err != nil {
		return 0, err
	}
	if err := pre.Require(); err != nil {
		return 0, err
	}
	cur, err := st.Get(r.Context())
	if err != nil {
		return 0, err
	}
	if !pre.Matches(cur.Revision, "") {
		return 0, Failed(cur.Revision)
	}
	if rev, ok := pre.Revision(""); ok {
		return rev, nil
	}
	return cur.Revision, nil
}

// TestAgentEndpoint implements POST /api/v1/settings/agent/test.
func (s *Server) TestAgentEndpoint(w http.ResponseWriter, r *http.Request) {
	st, err := s.agentStore()
	var in gen.AgentEndpointTestRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	var key observability.Secret
	if err == nil {
		key, err = s.agentTestKey(r.Context(), st, in)
	}
	if err == nil {
		err = s.mayTestUpstream(r)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	model := ""
	if in.Model != nil {
		model = *in.Model
	}
	res := agent.TestEndpoint(r.Context(), s.o.Agent.Client, in.EndpointUrl, model, key)
	out := gen.AgentEndpointTestResult{
		Verdict: gen.AgentEndpointTestResultVerdict(res.Verdict), Models: res.Models, ModelListed: res.ModelListed,
		DurationMs: res.Duration.Milliseconds(),
	}
	if res.HTTPStatus != 0 {
		out.HttpStatus = &res.HTTPStatus
	}
	if res.Error != "" {
		out.Error = &res.Error
	}
	writeJSON(w, r, http.StatusOK, out)
}

func (s *Server) agentTestKey(ctx context.Context, st *agent.Store, in gen.AgentEndpointTestRequest) (observability.Secret, error) {
	endpoint, err := agent.CheckEndpoint("/endpointUrl", in.EndpointUrl)
	if err != nil {
		return "", err
	}
	if in.ApiKey == nil {
		return "", nil
	}
	k, keep, err := agentKeyOf(*in.ApiKey)
	if err != nil {
		return "", err
	}
	return st.TestKey(ctx, endpoint, k, keep)
}

// GetAgentStatus implements GET /api/v1/agent.
func (s *Server) GetAgentStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.agentStore()
	var cur agent.Settings
	if err == nil {
		cur, err = st.Get(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, gen.AgentStatus{Available: cur.Available()})
}

// agentTurnBody is a turn's body as the loop reads it: the history in the chat completion form and the view.
type agentTurnBody struct {
	Messages []agent.Message `json:"messages"`
	View     json.RawMessage `json:"view"`
}

// CreateAgentTurn implements POST /api/v1/agent/turns: a UI session only (Q-AGENT-15); the refusals of the history, of an assistant
// that is off and of a spent day answer before the stream starts, then the turn's events.
func (s *Server) CreateAgentTurn(w http.ResponseWriter, r *http.Request) {
	p := httpcaller.PrincipalFrom(r.Context())
	var err error
	if p.Credential.Method != httpcaller.MethodSession {
		err = errs.E(errs.Forbidden, errs.CodeSessionRequired,
			"The assistant is used in a signed-in browser session; a token takes no turn.")
	}
	if err == nil && s.o.Agent.Runner == nil {
		err = unavailable("The assistant")
	}
	var body agentTurnBody
	if err == nil {
		err = DecodeJSON(w, r, &body, agent.MaxBody)
	}
	if err == nil && len(body.View) > 0 && string(body.View) != "null" && !bytes.HasPrefix(bytes.TrimSpace(body.View), []byte("{")) {
		err = malformed("/view", "type", "the value must be an object", nil)
	}
	if err == nil {
		err = agent.CheckHistory(body.Messages)
	}
	var c agent.Connection
	if err == nil {
		c, err = s.o.Agent.Runner.Admit(r.Context(), p.ID)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	sink := &agentSink{SSE: agent.NewSSE(w), r: r}
	turn := agent.Turn{Principal: p.ID, Messages: body.Messages, View: body.View, Reader: agentReader{h: s.router, turn: r}}
	s.o.Agent.Runner.Run(r.Context(), c, turn, sink)
}

// agentSink writes an error event as the problem document the request would have answered, and logs the cause of an internal one
// as the request's problem would.
type agentSink struct {
	*agent.SSE
	r *http.Request
}

func (k *agentSink) Event(name string, data any) error {
	if err, ok := data.(error); ok {
		doc, e := errs.ProblemFor(k.r, err, httpserver.RequestID(k.r.Context()))
		if e.Kind == errs.Internal {
			httpserver.Logger(k.r.Context()).ErrorContext(k.r.Context(), "agent: a turn failed", "error", err)
		}
		data = doc
	}
	return k.SSE.Event(name, data)
}

// agentReader serves a read tool's GET through this server's router with the turn's context, so the operation's authorization
// decides as for an API request of the turn's session (R-AGENT-006). The answer is kept up to twice what the model reads.
type agentReader struct {
	h    http.Handler
	turn *http.Request
}

func (a agentReader) Read(ctx context.Context, path string) (int, []byte) {
	if a.h == nil {
		return http.StatusServiceUnavailable, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return http.StatusBadRequest, nil
	}
	req.Host, req.RemoteAddr, req.Proto = a.turn.Host, a.turn.RemoteAddr, a.turn.Proto
	req.Header.Set("Accept", "application/json")
	rec := &boundedRecorder{header: http.Header{}, limit: 2 * agent.MaxToolResult}
	a.h.ServeHTTP(rec, req)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	return rec.status, rec.body.Bytes()
}

// boundedRecorder keeps an answer's status and the first limit bytes of its body.
type boundedRecorder struct {
	header http.Header
	status int
	body   bytes.Buffer
	limit  int
}

func (b *boundedRecorder) Header() http.Header { return b.header }

func (b *boundedRecorder) WriteHeader(code int) {
	if b.status == 0 {
		b.status = code
	}
}

func (b *boundedRecorder) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	if room := b.limit - b.body.Len(); room > 0 {
		b.body.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
