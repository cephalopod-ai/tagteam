package acpwire

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// A buffered channel observes the actual encoded lines without racing the writer.
type requests chan []byte

func (r requests) Write(p []byte) (int, error) {
	r <- bytes.Clone(p)
	return len(p), nil
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for ACP frame or completion")
	}
	var zero T
	return zero
}

func startCall(c *Client, ctx context.Context, method string) <-chan response {
	done := make(chan response, 1)
	go func() {
		raw, err := c.Call(ctx, method, map[string]int{"x": 1})
		done <- response{raw, err}
	}()
	return done
}

func TestCallMatchesOutOfOrderReplies(t *testing.T) {
	sent := make(requests, 2)
	c := New(sent)
	first := startCall(c, t.Context(), "one")
	second := startCall(c, t.Context(), "two")
	var frames []string
	for range 2 {
		line := receive(t, sent)
		var msg envelope
		if json.Unmarshal(line, &msg) != nil || msg.JSONRPC != "2.0" || msg.ID == nil || !bytes.HasSuffix(line, []byte("\n")) || string(msg.Params) != "{\"x\":1}" {
			t.Fatalf("invalid request %q", line)
		}
		frames = append(frames, fmt.Sprintf("{\"id\":%d,\"result\":%q}\n", *msg.ID, msg.Method))
	}
	err := c.Serve(strings.NewReader("malformed\n\n" + frames[1] + frames[1] + frames[0]))
	if !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	for method, done := range map[string]<-chan response{"one": first, "two": second} {
		res := receive(t, done)
		if res.err != nil || string(res.result) != fmt.Sprintf("%q", method) {
			t.Fatalf("%s: %s %v", method, res.result, res.err)
		}
	}
}

func TestEOFRejectsPendingAndSubsequentCalls(t *testing.T) {
	sent := make(requests, 2)
	c := New(sent)
	done := startCall(c, t.Context(), "pending")
	receive(t, sent)
	if err := c.Serve(strings.NewReader("")); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	for _, call := range []<-chan response{done, startCall(c, t.Context(), "late")} {
		if res := receive(t, call); !errors.Is(res.err, io.EOF) {
			t.Fatalf("want EOF, got %v", res.err)
		}
	}
	if len(sent) != 0 {
		t.Fatal("sent a request after shutdown")
	}
}

func TestCancelAndLateReply(t *testing.T) {
	sent := make(requests, 2)
	c := New(sent)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pending := startCall(c, ctx, "cancel")
	receive(t, sent)
	cancel()
	if res := receive(t, pending); !errors.Is(res.err, context.Canceled) {
		t.Fatal(res.err)
	}
	next := startCall(c, t.Context(), "next")
	receive(t, sent)
	c.Serve(strings.NewReader("{\"id\":1,\"result\":\"late\"}\n{\"id\":2,\"error\":{\"code\":42,\"message\":\"refused\"}}\n"))
	if res := receive(t, next); res.err == nil || !strings.Contains(res.err.Error(), "refused") {
		t.Fatalf("lost peer error: %v", res.err)
	}
}

func TestPeerMessagesUseHostHandlers(t *testing.T) {
	var out bytes.Buffer
	c := New(&out)
	var events []string
	c.OnNotify = func(method string, _ json.RawMessage) { events = append(events, method) }
	c.OnServerRequest = func(method string, p json.RawMessage) (any, error) {
		events = append(events, method)
		return map[string]string{"decision": "host"}, nil
	}
	c.Serve(strings.NewReader("{\"method\":\"session/update\"}\n{\"method\":\"session/request_permission\",\"id\":7}\n"))
	var reply envelope
	if !slices.Equal(events, []string{"session/update", "session/request_permission"}) || json.Unmarshal(out.Bytes(), &reply) != nil || reply.ID == nil || *reply.ID != 7 || string(reply.Result) != "{\"decision\":\"host\"}" {
		t.Fatalf("events %v, response %s", events, out.String())
	}
}

func TestInvalidRequestAndOversizedFrame(t *testing.T) {
	var out bytes.Buffer
	c := New(&out)
	if _, err := c.Call(t.Context(), "bad", make(chan int)); err == nil || out.Len() != 0 {
		t.Fatal("invalid request reached peer")
	}
	if err := c.Serve(io.LimitReader(zeroReader{}, 17<<20)); err == nil || errors.Is(err, io.EOF) {
		t.Fatalf("expected size error: %v", err)
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }
