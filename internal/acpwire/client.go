// Package acpwire handles newline-delimited ACP messages over host-owned streams.
package acpwire

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

// Client serves a single connection. Set callbacks before starting Serve.
// Callbacks run on the reader goroutine and must not block on Call.
type Client struct {
	w io.Writer

	writeMu sync.Mutex
	nextID  int64

	pendingMu sync.Mutex
	pending   map[int64]chan response

	// OnNotify handles a peer notification (a message with "method" but no
	// "id"), e.g. "session/update".
	OnNotify func(method string, params json.RawMessage)
	// OnServerRequest handles a peer request (a message with both "method"
	// and "id"), e.g. "session/request_permission". The returned value is
	// marshalled as the JSON-RPC result.
	OnServerRequest func(method string, params json.RawMessage) (any, error)

	closedErr error // protected by pendingMu
}

type response struct {
	result json.RawMessage
	err    error
}

type outgoing struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      *int64    `json:"id"`
	Method  string    `json:"method,omitempty"`
	Params  any       `json:"params,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type envelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int64          `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *rpcError) Error() string {
	return fmt.Sprintf("acp agent error %d: %s", e.Code, e.Message)
}

func New(w io.Writer) *Client {
	return &Client{w: w, pending: map[int64]chan response{}}
}

// Call sends a JSON-RPC request and blocks until its response arrives, ctx
// is cancelled, or the peer's stdout stream ends (see Serve).
func (a *Client) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	id := atomic.AddInt64(&a.nextID, 1)
	ch := make(chan response, 1)
	a.pendingMu.Lock()
	if a.closedErr != nil {
		a.pendingMu.Unlock()
		return nil, a.closedErr
	}
	a.pending[id] = ch
	a.pendingMu.Unlock()

	if err := a.writeEnvelope(outgoing{JSONRPC: "2.0", ID: &id, Method: method, Params: params}); err != nil {
		a.pendingMu.Lock()
		delete(a.pending, id)
		a.pendingMu.Unlock()
		return nil, fmt.Errorf("write %s request: %w", method, err)
	}

	select {
	case res := <-ch:
		return res.result, res.err
	case <-ctx.Done():
		a.pendingMu.Lock()
		delete(a.pending, id)
		a.pendingMu.Unlock()
		return nil, ctx.Err()
	}
}

// respond answers a peer request (session/request_permission and similar)
// previously delivered to OnServerRequest.
func (a *Client) respond(id int64, result any, callErr error) error {
	env := outgoing{JSONRPC: "2.0", ID: &id}
	if callErr != nil {
		env.Error = &rpcError{Code: -32000, Message: callErr.Error()}
	} else {
		env.Result = result
	}
	return a.writeEnvelope(env)
}

func (a *Client) writeEnvelope(env outgoing) error {
	line, err := json.Marshal(env)
	if err != nil {
		return err
	}
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	if _, err := a.w.Write(append(line, '\n')); err != nil {
		return err
	}
	return nil
}

// Serve reads newline-delimited JSON-RPC messages from r until it hits EOF
// or a read error, dispatching each to the matching pending call, OnNotify,
// or OnServerRequest. It always returns a non-nil error (io.EOF on a clean
// peer exit) and rejects every still-pending call with that error before
// returning, so callers blocked in Call are never left hanging.
func (a *Client) Serve(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var env envelope
		if err := json.Unmarshal(line, &env); err != nil {
			continue // malformed line: skip rather than abort the whole session
		}
		if err := a.dispatch(env); err != nil {
			a.rejectPending(err)
			return err
		}
	}
	readErr := scanner.Err()
	if readErr == nil {
		readErr = io.EOF
	}
	a.rejectPending(readErr)
	return readErr
}

func (a *Client) dispatch(env envelope) error {
	if env.ID != nil && env.Method == "" {
		// Response to a Call we issued.
		a.pendingMu.Lock()
		ch, ok := a.pending[*env.ID]
		if ok {
			delete(a.pending, *env.ID)
		}
		a.pendingMu.Unlock()
		if !ok {
			return nil
		}
		if env.Error != nil {
			ch <- response{err: env.Error}
		} else {
			ch <- response{result: env.Result}
		}
		return nil
	}
	if env.ID != nil && env.Method != "" {
		// Peer-to-us request, e.g. session/request_permission.
		id := *env.ID
		if a.OnServerRequest == nil {
			return a.respond(id, map[string]any{}, nil)
		}
		result, err := a.OnServerRequest(env.Method, env.Params)
		return a.respond(id, result, err)
	}
	if env.Method != "" && a.OnNotify != nil {
		a.OnNotify(env.Method, env.Params)
	}
	return nil
}

func (a *Client) rejectPending(err error) {
	a.pendingMu.Lock()
	defer a.pendingMu.Unlock()
	// Close registration under the same lock as draining pending calls.
	a.closedErr = err
	for id, ch := range a.pending {
		ch <- response{err: err}
		delete(a.pending, id)
	}
}
