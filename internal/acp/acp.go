// Package acp holds one turn of a conversation with an agent that speaks the
// Agent Client Protocol: JSON-RPC over the agent's standard input and output.
//
// An agent that only answers one task and exits cannot continue a
// conversation. Over ACP the client names the session to load, so the same
// agent can keep a thread going across turns.
package acp

import (
	"encoding/json"
	"io"
	"sort"

	"github.com/getlatentic/gusto/pkg/task"
)

// Turn is one message in a conversation.
type Turn struct {
	Cwd   string
	Brief string
	// Session is the agent's name for the conversation to continue. Empty
	// starts a new one.
	Session string
	// Servers are the MCP servers the session may call.
	Servers []task.Server
	// Auth is the agent's authentication method to use, by the id it lists, for an agent that will not open a session
	// until one is chosen. Empty asks for none.
	Auth string
	// Stop, when it closes while the agent works on the prompt, asks the agent to cancel the turn, and the turn ends when the
	// agent says it has, with what it did kept in its session.
	Stop <-chan struct{}
}

// Ended is how the turn finished: the session it belongs to, which the next
// turn names, and the agent's reason for stopping.
type Ended struct {
	Session string
	Stop    string
}

// Answered says the agent finished the turn: it stopped because it was done, or said no reason, as an agent before stop reasons
// does. A turn it cancelled, refused, or stopped at a limit was not answered.
func (e Ended) Answered() bool { return e.Stop == "" || e.Stop == "end_turn" }

// Converse runs one turn. Every line the agent says during it goes to keep,
// with the answers to gusto's own requests among them, so the record holds the
// session id and the usage exactly as the agent reported them.
func Converse(in io.Writer, out io.Reader, turn Turn, keep func(line string) error) (Ended, error) {
	c := newConn(in, out, keep)
	can, err := initialize(c)
	if err != nil {
		return Ended{}, err
	}
	if turn.Auth != "" {
		if _, err := c.call("authenticate", map[string]any{"methodId": turn.Auth}); err != nil {
			return Ended{}, err
		}
	}
	session, err := open(c, turn, can)
	if err != nil {
		return Ended{Session: session}, err
	}
	answer, err := prompt(c, session, turn)
	if err != nil {
		return Ended{Session: session}, err
	}
	var ended struct {
		StopReason string `json:"stopReason"`
	}
	_ = json.Unmarshal(answer, &ended)
	return Ended{Session: session, Stop: ended.StopReason}, nil
}

// prompt sends the brief and waits for the turn to end. An agent drops a cancel it reads before the prompt it targets,
// so the stop is watched for only once the prompt is written, and a turn stopped before then is never prompted.
func prompt(c *conn, session string, turn Turn) (json.RawMessage, error) {
	if stopped(turn.Stop) {
		return json.RawMessage(`{"stopReason":"cancelled"}`), nil
	}
	id, err := c.request("session/prompt", map[string]any{
		"sessionId": session,
		"prompt":    []map[string]string{{"type": "text", "text": turn.Brief}},
	})
	if err != nil {
		return nil, err
	}
	if turn.Stop != nil {
		prompting := make(chan struct{})
		defer close(prompting)
		go func() {
			select {
			case <-turn.Stop:
				c.cancel(session)
			case <-prompting:
			}
		}()
	}
	return c.answer("session/prompt", id)
}

func stopped(stop <-chan struct{}) bool {
	select {
	case <-stop:
		return true
	default:
		return false
	}
}

// continuing is how an agent can take up a session it held before. The
// protocol has resuming carry on without replaying the history and loading
// replay it first, but hermes replays on both, so neither is recorded.
type continuing struct {
	resume, load bool
}

func initialize(c *conn) (continuing, error) {
	answer, err := c.call("initialize", map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"fs":       map[string]bool{"readTextFile": false, "writeTextFile": false},
			"terminal": false,
		},
	})
	if err != nil {
		return continuing{}, err
	}
	var agent struct {
		AgentCapabilities struct {
			LoadSession         bool `json:"loadSession"`
			SessionCapabilities struct {
				Resume json.RawMessage `json:"resume"`
			} `json:"sessionCapabilities"`
		} `json:"agentCapabilities"`
	}
	_ = json.Unmarshal(answer, &agent)
	resume := agent.AgentCapabilities.SessionCapabilities.Resume
	return continuing{
		resume: len(resume) > 0 && string(resume) != "null",
		load:   agent.AgentCapabilities.LoadSession,
	}, nil
}

// open takes up the named session when the agent can, and starts a new one
// otherwise. A named session the agent cannot find fails the turn rather than
// quietly starting over, which would lose the thread without saying so.
func open(c *conn, turn Turn, can continuing) (string, error) {
	if turn.Session != "" && (can.resume || can.load) {
		method := "session/load"
		if can.resume {
			method = "session/resume"
		}
		c.muted = true
		_, err := c.call(method, map[string]any{"sessionId": turn.Session, "cwd": turn.Cwd, "mcpServers": mcpServers(turn.Servers)})
		c.muted = false
		return turn.Session, err
	}
	answer, err := c.call("session/new", map[string]any{"cwd": turn.Cwd, "mcpServers": mcpServers(turn.Servers)})
	if err != nil {
		return turn.Session, err
	}
	var opened struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(answer, &opened); err != nil {
		return "", err
	}
	return opened.SessionID, nil
}

// mcpServers is the servers in the protocol's shape: an address with its
// headers, or a program with its environment, each as a list of pairs.
func mcpServers(servers []task.Server) []map[string]any {
	shaped := make([]map[string]any, 0, len(servers))
	for _, server := range servers {
		if server.URL != "" {
			shaped = append(shaped, map[string]any{"type": "http", "name": server.Name, "url": server.URL, "headers": pairs(server.Headers)})
			continue
		}
		args := server.Args
		if args == nil {
			args = []string{}
		}
		shaped = append(shaped, map[string]any{"name": server.Name, "command": server.Command, "args": args, "env": pairs(server.Env)})
	}
	return shaped
}

func pairs(values map[string]string) []map[string]string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	listed := make([]map[string]string, 0, len(names))
	for _, name := range names {
		listed = append(listed, map[string]string{"name": name, "value": values[name]})
	}
	return listed
}
