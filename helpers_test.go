package hsrcpay

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// recordedCall is one request the mock server received.
type recordedCall struct {
	Method string
	// Path is the escaped path, for example "/v1/customers/cus_1".
	Path   string
	Query  map[string]string
	Header http.Header
	// Body is the raw JSON body, nil when none was sent.
	Body []byte
}

// JSON decodes the body into a generic map.
func (c recordedCall) JSON(t *testing.T) map[string]any {
	t.Helper()
	if c.Body == nil {
		t.Fatalf("%s %s: no body was sent", c.Method, c.Path)
	}
	var out map[string]any
	if err := json.Unmarshal(c.Body, &out); err != nil {
		t.Fatalf("%s %s: body is not a JSON object: %v", c.Method, c.Path, err)
	}
	return out
}

// reply is one canned response. A reply with drop set closes the connection to simulate a network failure.
type reply struct {
	status  int
	body    string
	headers map[string]string
	drop    bool
}

// okReply wraps data in the success envelope.
func okReply(data any) reply {
	raw, _ := json.Marshal(map[string]any{"message": "success", "success": true, "data": data})
	return reply{status: 200, body: string(raw)}
}

// pageReply wraps items in the paginated envelope. extra overrides total, page, limit and pages.
func pageReply(items []any, extra map[string]int) reply {
	body := map[string]any{"message": "success", "success": true, "data": items, "total": len(items), "page": 1, "limit": 10, "pages": 1}
	for k, v := range extra {
		body[k] = v
	}
	raw, _ := json.Marshal(body)
	return reply{status: 200, body: string(raw)}
}

// errReply is the standard error envelope.
func errReply(status int, message string, details any) reply {
	raw, _ := json.Marshal(map[string]any{
		"message": message, "success": false,
		"error": map[string]any{"code": status, "message": message, "details": details},
	})
	return reply{status: status, body: string(raw)}
}

// mockServer answers with the given replies in order; the last one repeats.
type mockServer struct {
	t       *testing.T
	server  *httptest.Server
	mu      sync.Mutex
	replies []reply
	calls   []recordedCall
}

func newMockServer(t *testing.T, replies ...reply) *mockServer {
	t.Helper()
	m := &mockServer{t: t, replies: replies}
	m.server = httptest.NewServer(http.HandlerFunc(m.handle))
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockServer) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if len(body) == 0 {
		body = nil
	}
	query := map[string]string{}
	for key, values := range r.URL.Query() {
		query[key] = values[0]
	}
	m.mu.Lock()
	index := len(m.calls)
	m.calls = append(m.calls, recordedCall{Method: r.Method, Path: r.URL.EscapedPath(), Query: query, Header: r.Header.Clone(), Body: body})
	if len(m.replies) == 0 {
		m.mu.Unlock()
		m.t.Errorf("mock server: no reply configured for %s %s", r.Method, r.URL.Path)
		w.WriteHeader(500)
		return
	}
	rep := m.replies[min(index, len(m.replies)-1)]
	m.mu.Unlock()

	if rep.drop {
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			m.t.Fatal("mock server: cannot hijack")
		}
		conn, _, _ := hijacker.Hijack()
		_ = conn.Close()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	for k, v := range rep.headers {
		w.Header().Set(k, v)
	}
	status := rep.status
	if status == 0 {
		status = 200
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, rep.body)
}

// Calls returns every request received so far.
func (m *mockServer) Calls() []recordedCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]recordedCall(nil), m.calls...)
}

// Last returns the last request, failing the test when there is none.
func (m *mockServer) Last() recordedCall {
	m.t.Helper()
	calls := m.Calls()
	if len(calls) == 0 {
		m.t.Fatal("mock server: no request was received")
	}
	return calls[len(calls)-1]
}

// sleeps records the waits of the retry loop instead of sleeping.
type sleeps struct {
	mu   sync.Mutex
	list []time.Duration
}

func (s *sleeps) sleep(ctx context.Context, d time.Duration) error {
	s.mu.Lock()
	s.list = append(s.list, d)
	s.mu.Unlock()
	return ctx.Err()
}

// newTestClient returns a secret-key client pointed at m with a deterministic retry clock.
func newTestClient(t *testing.T, m *mockServer, opts ...Option) (*Client, *sleeps) {
	t.Helper()
	slept := &sleeps{}
	all := append([]Option{WithBaseURL(m.server.URL), withRetryClock(func() float64 { return 0 }, slept.sleep)}, opts...)
	client, err := NewClient("sk_test_123", all...)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client, slept
}

// newTestPublicClient returns a publishable-key client pointed at m.
func newTestPublicClient(t *testing.T, m *mockServer, opts ...Option) *PublicClient {
	t.Helper()
	slept := &sleeps{}
	all := append([]Option{WithBaseURL(m.server.URL), withRetryClock(func() float64 { return 0 }, slept.sleep)}, opts...)
	client, err := NewPublicClient("pk_test_123", all...)
	if err != nil {
		t.Fatalf("NewPublicClient: %v", err)
	}
	return client
}

// mustJSON decodes a JSON object literal used as a fixture.
func mustJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("fixture is not JSON: %v", err)
	}
	return out
}

// expectCall checks the method, escaped path and query of a recorded call. query may be nil to skip the check.
func expectCall(t *testing.T, call recordedCall, method, path string, query map[string]string) {
	t.Helper()
	if call.Method != method || call.Path != path {
		t.Fatalf("got %s %s, want %s %s", call.Method, call.Path, method, path)
	}
	if query == nil {
		return
	}
	if len(call.Query) != len(query) {
		t.Fatalf("%s %s: query %v, want %v", method, path, call.Query, query)
	}
	for k, v := range query {
		if call.Query[k] != v {
			t.Fatalf("%s %s: query %s=%q, want %q (all: %v)", method, path, k, call.Query[k], v, call.Query)
		}
	}
}

func ctx() context.Context { return context.Background() }
