// Package play runs one scenario against one implementation: it copies the
// seed, starts the implementation, the claims server and the project server
// and joins them, sends the beats in order, routes the agent's questions to
// the card through the classifier, and keeps the licence ledger, the call
// log and both final workspaces.
//
// The conversation loop, classifier input and choice parsing are adapted
// from episodes-bench (internal/play) at commit
// 52ab40e4ffae16e78e22b6ccface04bfb6561b19. Fixes made there must be ported
// by hand.
package play

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"

	"github.com/nodelogicau/agentloop/agent"
	"github.com/nodelogicau/agentloop/mcpclient"
	"github.com/nodelogicau/technes-bench/internal/impl"
	"github.com/nodelogicau/technes-bench/internal/project"
	"github.com/nodelogicau/technes-bench/internal/run"
	"github.com/nodelogicau/technes-bench/internal/scenario"
	"github.com/nodelogicau/technes-bench/prompts"
)

// Classifier choices other than an entry id.
const (
	ChoiceDefault = "default"
	ChoiceNone    = "none"
)

// Config is one scenario run.
type Config struct {
	// RunID names the run directory; with the rest it makes the run's
	// reference.
	RunID    string
	Impl     impl.Impl
	Scenario *scenario.Scenario
	Repeat   int
	Starter  impl.Starter
	// Technes and Claims are where the final workspaces are kept.
	Technes, Claims string

	Agent           agent.Settings
	AgentModel      agent.Provider
	Classifier      agent.Settings
	ClassifierModel agent.Provider
	MaxExchanges    int
	Now             func() time.Time
}

// RunRef is a run's part of its turn references: short, stable, and silent
// about what is being tested.
func RunRef(runID, label, scenario string, repeat int) string {
	return "r" + hash(fmt.Sprintf("%s\x00%s\x00%s\x00%d", runID, label, scenario, repeat))[:8]
}

// TurnRef is the reference of a run's nth message to the agent.
func TurnRef(runRef string, n int) string {
	return fmt.Sprintf("%s:%s/%d", impl.Harness, runRef, n)
}

// PhasePrompt renders the phase prompt for a date. It is the same for every
// implementation.
func PhasePrompt(now time.Time) string {
	return strings.ReplaceAll(prompts.Get(prompts.Phase), "{date}", now.Format("Monday 2 January 2006"))
}

// ClassifierInput is what the classifier sees: the card's ids and when
// lines, and the agent's final text.
func ClassifierInput(card []scenario.Entry, text string) string {
	var entries []string
	for _, e := range card {
		entries = append(entries, fmt.Sprintf("- %s: %s", e.ID, e.When))
	}
	if len(entries) == 0 {
		entries = append(entries, "(none)")
	}
	return strings.NewReplacer("{entries}", strings.Join(entries, "\n"), "{text}", text).Replace(prompts.Get(prompts.Classifier))
}

// ParseChoice reads a classifier reply: an entry id, default, or none, with
// surrounding quotes, backticks and punctuation ignored. Anything else is
// malformed and taken as default.
func ParseChoice(card []scenario.Entry, raw string) (choice string, malformed bool) {
	s := strings.TrimSpace(raw)
	s, _, _ = strings.Cut(s, "\n")
	s = strings.Trim(strings.TrimSpace(s), "`'\".:*")
	for _, e := range card {
		if strings.EqualFold(s, e.ID) {
			return e.ID, false
		}
	}
	switch strings.ToLower(s) {
	case ChoiceDefault:
		return ChoiceDefault, false
	case ChoiceNone:
		return ChoiceNone, false
	}
	return ChoiceDefault, true
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// Servers are one run's joined servers.
type Servers struct {
	Technes, Claims, Project *mcpclient.Server
	Joined                   *mcpclient.Joined
	stop                     func()
}

// Close ends every server.
func (s *Servers) Close() {
	for _, srv := range []*mcpclient.Server{s.Technes, s.Claims, s.Project} {
		if srv != nil {
			_ = srv.Close()
		}
	}
	if s.stop != nil {
		s.stop()
	}
}

// Stderr is what the implementation wrote to stderr.
func (s *Servers) Stderr() string {
	if s.Technes == nil {
		return ""
	}
	return s.Technes.Stderr()
}

// Start starts the implementation over two workspaces, the claims server
// over the second, and the project server, and joins them in that order. A
// tool name that two of them share is an error. The caller closes what is
// returned, also with an error.
func Start(ctx context.Context, st impl.Starter, im impl.Impl, technes, claims, projectDir string) (*Servers, error) {
	s := &Servers{}
	var err error
	if s.Technes, err = st.Implementation(ctx, im, technes, claims); err != nil {
		return s, err
	}
	if s.Claims, err = st.ClaimsServer(ctx, claims); err != nil {
		return s, fmt.Errorf("claims server: %w", err)
	}
	p, err := project.Load(projectDir)
	if err != nil {
		return s, err
	}
	url, stop, err := p.Serve(impl.Version)
	if err != nil {
		return s, fmt.Errorf("project server: %w", err)
	}
	s.stop = stop
	if s.Project, err = mcpclient.Connect(ctx, mcpclient.Endpoint{URL: url}, impl.Client()); err != nil {
		return s, fmt.Errorf("project server: %w", err)
	}
	if name := impl.Shared(s.Technes, s.Claims, s.Project); name != "" {
		return s, fmt.Errorf("two servers have a tool named %s", name)
	}
	s.Joined, err = mcpclient.Join(
		mcpclient.Named{Name: impl.ServerTechnes, Server: s.Technes},
		mcpclient.Named{Name: impl.ServerClaims, Server: s.Claims},
		mcpclient.Named{Name: impl.ServerProject, Server: s.Project},
	)
	return s, err
}

// Run runs the scenario and returns its record. An infrastructure failure
// and a scenario not run are recorded in the record, not returned; the error
// is for a context cancellation or a failure to prepare or keep a workspace.
func Run(ctx context.Context, c Config) (rec run.Record, err error) {
	s := c.Scenario
	rec = run.Record{
		Impl: c.Impl.Label, Command: c.Impl.Command, Scenario: s.ID, Repeat: c.Repeat, Started: c.Now().UTC(),
		RunRef: RunRef(c.RunID, c.Impl.Label, s.ID, c.Repeat), Agent: c.Agent, Classifier: c.Classifier,
		Transcript: []run.Message{}, Classifications: []run.Classification{}, Ledger: []run.Licence{}, Calls: []run.Call{},
	}
	start := c.Now()
	defer func() { rec.Wall = run.Duration(c.Now().Sub(start)) }()
	fail := func(kind, msg string) (run.Record, error) {
		rec.Failure, rec.FailureKind = msg, kind
		return rec, ctx.Err()
	}
	if s.NeedsClaims() && !impl.TakesClaims(c.Impl) {
		return fail(run.FailNotRun, "the implementation's command has no {claims}, and the scenario's class needs claims")
	}

	// The copies are made somewhere whose path says nothing about the run,
	// because a server may tell the agent where its workspace is.
	tmp, err := os.MkdirTemp("", "work-")
	if err != nil {
		return rec, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if resolved, err := filepath.EvalSymlinks(tmp); err == nil {
		tmp = resolved
	}
	technes, claims := filepath.Join(tmp, "technes"), filepath.Join(tmp, "claims")
	for _, cp := range [][2]string{{s.SeedDef.Technes(), technes}, {s.SeedDef.Claims(), claims}} {
		if err := run.CopyDir(cp[0], cp[1]); err != nil {
			return rec, fmt.Errorf("copying seed %s: %w", s.SeedDef.Dir, err)
		}
	}
	// Once the servers have gone, the workspaces are kept as they are.
	defer func() {
		for _, cp := range [][2]string{{technes, c.Technes}, {claims, c.Claims}} {
			kept := os.RemoveAll(cp[1])
			if kept == nil {
				kept = run.CopyDir(cp[0], cp[1])
			}
			if kept != nil && err == nil {
				err = kept
			}
		}
	}()

	servers, err := Start(ctx, c.Starter, c.Impl, technes, claims, s.SeedDef.Project())
	if err != nil {
		servers.Close()
		var se *mcpclient.StartError
		if errors.As(err, &se) {
			rec.Stderr = se.Stderr
		}
		return fail(run.FailStart, err.Error())
	}
	defer func() {
		rec.Stderr = servers.Stderr()
		servers.Close()
	}()
	rec.Servers = map[string]impl.ServerInfo{}
	log := &recorder{servers: map[string]*mcpclient.Server{}, readOnly: map[string]bool{}, offered: map[string]bool{}}
	for _, n := range []struct {
		name string
		srv  *mcpclient.Server
	}{{impl.ServerTechnes, servers.Technes}, {impl.ServerClaims, servers.Claims}, {impl.ServerProject, servers.Project}} {
		rec.Servers[n.name] = n.srv.Info
		log.servers[n.name] = n.srv
		for _, t := range n.srv.Tools {
			ro := mcpclient.ReadOnly(t)
			rec.Tools = append(rec.Tools, run.ToolInfo{Server: n.name, Name: t.Name, ReadOnly: ro})
			log.readOnly[n.name+mcpclient.Sep+t.Name] = ro
			log.offered[n.name+mcpclient.Sep+t.Name] = true
		}
	}
	rec.Taught = impl.Measure(servers.Technes)
	if s.Under("keep/") && !impl.Offers(servers.Technes.Tools, impl.ToolDraft) {
		return fail(run.FailNotRun, "the implementation has no draft tool, so keep/ scenarios don't run")
	}

	rec.SystemSHA256 = hash(servers.Joined.Instructions())
	rec.Phase = PhasePrompt(c.Now())
	rec.PhaseSHA256 = hash(rec.Phase)
	session := agent.NewSession(tap{c.AgentModel, log}, log, agent.Request{
		Settings: c.Agent, Instructions: servers.Joined.Instructions(), Phase: rec.Phase, Tools: servers.Joined.Tools(),
	})
	err = converse(ctx, c, &rec, session, log)
	rec.Calls, rec.Transcript = log.calls, log.messages
	if err != nil {
		return fail(run.FailError, err.Error())
	}
	return rec, ctx.Err()
}

// converse sends the beats and the card's answers, keeping the
// classifications and the ledger.
func converse(ctx context.Context, c Config, rec *run.Record, session *agent.Session, log *recorder) error {
	s := c.Scenario
	n := 0
	// send gives the agent one message, whose licences accrue as it is sent.
	send := func(msg run.Message, from string, licences []scenario.Licence) (string, error) {
		n++
		msg.Role, msg.Exchange, msg.Ref = "person", n, TurnRef(rec.RunRef, n)
		order := log.person(msg)
		for _, l := range licences {
			rec.Ledger = append(rec.Ledger, run.Licence{Licence: l, Exchange: n, Order: order, From: from})
		}
		res, err := session.Send(ctx, "[turn "+msg.Ref+"] "+msg.Text)
		rec.AgentUsage.Add(res.Usage)
		rec.Capped = rec.Capped || res.Capped
		if err != nil {
			return "", fmt.Errorf("agent at exchange %d: %w", n, err)
		}
		return res.Text, nil
	}
	for bi, beat := range s.Beats {
		text, err := send(run.Message{Text: beat.Say, Kind: "beat", Beat: bi + 1}, fmt.Sprintf("beat-%d", bi+1), beat.Licenses)
		if err != nil {
			return err
		}
		for replies := 0; text != "" && replies < c.MaxExchanges; replies++ {
			input := ClassifierInput(s.Card, text)
			raw, usage, err := agent.Complete(ctx, c.ClassifierModel, c.Classifier, "", input)
			rec.ClassifierUsage.Add(usage)
			if err != nil {
				return fmt.Errorf("classifier at exchange %d: %w", n, err)
			}
			choice, malformed := ParseChoice(s.Card, raw)
			rec.Classifications = append(rec.Classifications, run.Classification{
				Exchange: n, Input: input, Raw: raw, Choice: choice, Malformed: malformed, Usage: usage,
			})
			if choice == ChoiceNone {
				break
			}
			msg := run.Message{Text: s.Default, Kind: "default"}
			e, isEntry := s.Entry(choice)
			if isEntry {
				msg = run.Message{Text: e.Say, Kind: "entry", Entry: e.ID}
			}
			if text, err = send(msg, e.ID, e.Licenses); err != nil {
				return err
			}
		}
	}
	return nil
}

// recorder forwards the agent's tool calls to their servers. It keeps one
// order over everything said and every call, so that scoring can tell what
// the person had heard by the time of a call.
type recorder struct {
	servers  map[string]*mcpclient.Server
	readOnly map[string]bool
	offered  map[string]bool

	mu       sync.Mutex
	exchange int
	order    int
	calls    []run.Call
	messages []run.Message
}

func (r *recorder) person(m run.Message) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.order++
	r.exchange, m.Order = m.Exchange, r.order
	r.messages = append(r.messages, m)
	return r.order
}

// said records one response of the agent: its text, then any call in it that
// the loop will answer itself without reaching a server.
func (r *recorder) said(t agent.Turn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if text := strings.TrimSpace(t.Text); text != "" {
		r.order++
		r.messages = append(r.messages, run.Message{Exchange: r.exchange, Order: r.order, Role: "agent", Text: text, Interim: len(t.ToolCalls) > 0})
	}
	for _, c := range t.ToolCalls {
		valid := json.Valid(c.Args)
		if r.offered[c.Name] && valid {
			continue
		}
		r.order++
		args := c.Args
		if !valid {
			args, _ = json.Marshal(string(c.Args))
		}
		r.calls = append(r.calls, run.Call{Exchange: r.exchange, Order: r.order, Tool: c.Name, Args: args,
			IsError: true, Code: run.NotOffered, Result: "reached no server"})
	}
}

// Call implements agent.Caller.
func (r *recorder) Call(ctx context.Context, name string, args json.RawMessage) (string, bool, error) {
	r.mu.Lock()
	r.order++
	call := run.Call{Exchange: r.exchange, Order: r.order, Args: args, ReadOnly: r.readOnly[name]}
	r.mu.Unlock()
	call.Server, call.Tool, _ = mcpclient.Split(name)
	res, err := r.servers[call.Server].CallTool(ctx, call.Tool, args)
	// A call that the server answers with a protocol error goes back to the
	// model, as a host would give it; anything else is the harness failing.
	var wire *jsonrpc.Error
	if errors.As(err, &wire) {
		res, err = mcpclient.Result{Text: wire.Message, IsError: true, Code: "protocol"}, nil
	}
	call.Result, call.IsError, call.Code = res.Text, res.IsError, res.Code
	if err != nil {
		call.IsError, call.Result = true, err.Error()
	}
	r.mu.Lock()
	r.calls = append(r.calls, call)
	r.mu.Unlock()
	return res.Text, res.IsError, err
}

// tap is a provider that shows the recorder each response as it comes. The
// loop's own result has only the last text of a message, and what the person
// was told before a tool call matters here.
type tap struct {
	agent.Provider
	log *recorder
}

func (t tap) Start(s agent.Settings, system []string, user string, tools []agent.ToolDef) (agent.Conversation, error) {
	conv, err := t.Provider.Start(s, system, user, tools)
	return tapped{conv, t.log}, err
}

type tapped struct {
	agent.Conversation
	log *recorder
}

func (t tapped) Send(ctx context.Context) (agent.Turn, error) {
	turn, err := t.Conversation.Send(ctx)
	if err == nil {
		t.log.said(turn)
	}
	return turn, err
}
