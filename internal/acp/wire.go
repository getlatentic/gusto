package acp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"

	"github.com/getlatentic/gusto/internal/lines"
)

// message is any JSON-RPC line: a request carries a method and an id, a
// notification a method alone, and a response an id alone.
type message struct {
	ID     *json.RawMessage `json:"id,omitempty"`
	Method string           `json:"method,omitempty"`
	Params json.RawMessage  `json:"params,omitempty"`
	Result json.RawMessage  `json:"result,omitempty"`
	Error  *rpcError        `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// mostLine is the longest line of the agent's that is kept whole.
const mostLine = 16 * 1024 * 1024

func (e *rpcError) Error() string { return fmt.Sprintf("%s (%d)", e.Message, e.Code) }

// conn is the client end of one agent's stdio. Everything the agent says is
// handed to keep, except while muted: a loaded session replays its history,
// and that history belongs to the turns that already recorded it.
// A cancel is sent from another goroutine than the one reading, so writing is guarded, and once cancelled every permission
// the agent asks for is answered cancelled, as the protocol has a client do.
type conn struct {
	in    io.Writer
	lines *bufio.Reader
	keep  func(line string) error
	muted bool
	next  int

	writing   sync.Mutex
	cancelled atomic.Bool
}

func newConn(in io.Writer, out io.Reader, keep func(string) error) *conn {
	return &conn{in: in, lines: bufio.NewReaderSize(out, 64*1024), keep: keep}
}

// line is the next line the agent wrote. One longer than mostLine is cut, so it is kept as text and the lines after it are still
// read; an agent that has closed its output is an error for the call.
func (c *conn) line(method string) (string, error) {
	line, err := lines.Read(c.lines, mostLine)
	if errors.Is(err, io.EOF) {
		return "", fmt.Errorf("%s: %w", method, errClosed)
	}
	return line, err
}

// call sends one request and reads until its answer.
func (c *conn) call(method string, params any) (json.RawMessage, error) {
	id, err := c.request(method, params)
	if err != nil {
		return nil, err
	}
	return c.answer(method, id)
}

func (c *conn) request(method string, params any) (int, error) {
	c.next++
	return c.next, c.send(map[string]any{"jsonrpc": "2.0", "id": c.next, "method": method, "params": params})
}

// answer reads until the answer to request id, serving whatever the agent asks of the client on the way.
func (c *conn) answer(method string, id int) (json.RawMessage, error) {
	for {
		line, err := c.line(method)
		if err != nil {
			return nil, err
		}
		result, done, err := c.read(line, fmt.Sprint(id))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", method, err)
		}
		if done {
			return result, nil
		}
	}
}

// read takes one line from the agent: a request is served, anything else is kept, and the answer to id ends the wait.
func (c *conn) read(line, id string) (json.RawMessage, bool, error) {
	var got message
	if err := json.Unmarshal([]byte(line), &got); err != nil {
		return nil, false, c.kept(line)
	}
	if got.Method != "" && got.ID != nil {
		return nil, false, c.serve(got)
	}
	if err := c.kept(line); err != nil {
		return nil, false, err
	}
	if got.Method != "" || got.ID == nil || string(*got.ID) != id {
		return nil, false, nil
	}
	if got.Error != nil {
		return nil, true, got.Error
	}
	return got.Result, true, nil
}

var errClosed = errors.New("the agent stopped before it answered")

func (c *conn) kept(line string) error {
	if c.muted {
		return nil
	}
	return c.keep(line)
}

// serve answers a request from the agent. Permission is granted because the
// sandbox is the boundary: a turn nobody is watching has nobody to ask. The
// client offers no files and no terminal, so anything else is refused.
func (c *conn) serve(asked message) error {
	reply := map[string]any{"jsonrpc": "2.0", "id": asked.ID}
	switch {
	case asked.Method == "session/request_permission" && c.cancelled.Load():
		reply["result"] = map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}
	case asked.Method == "session/request_permission":
		reply["result"] = map[string]any{"outcome": permit(asked.Params)}
	default:
		reply["error"] = rpcError{Code: -32601, Message: "method not found"}
	}
	return c.send(reply)
}

// cancel asks the agent to stop the turn in the session, once. It is a notification: the agent answers by ending the prompt.
func (c *conn) cancel(session string) {
	if c.cancelled.Swap(true) {
		return
	}
	_ = c.send(map[string]any{"jsonrpc": "2.0", "method": "session/cancel", "params": map[string]any{"sessionId": session}})
}

// permit picks the broadest allowing option the agent offered.
func permit(params json.RawMessage) map[string]any {
	var asked struct {
		Options []struct {
			OptionID string `json:"optionId"`
			Kind     string `json:"kind"`
		} `json:"options"`
	}
	_ = json.Unmarshal(params, &asked)
	for _, kind := range []string{"allow_always", "allow_once"} {
		for _, option := range asked.Options {
			if option.Kind == kind {
				return map[string]any{"outcome": "selected", "optionId": option.OptionID}
			}
		}
	}
	return map[string]any{"outcome": "cancelled"}
}

func (c *conn) send(value any) error {
	line, err := json.Marshal(value)
	if err != nil {
		return err
	}
	c.writing.Lock()
	defer c.writing.Unlock()
	_, err = c.in.Write(append(line, '\n'))
	return err
}
