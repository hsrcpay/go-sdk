package hsrcpay

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNewClientRejectsWrongKeys(t *testing.T) {
	cases := map[string]string{
		"":            "required",
		"   ":         "required",
		"pk_test_abc": "publishable key",
		"abc":         "secret API key",
	}
	for key, want := range cases {
		if _, err := NewClient(key); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("NewClient(%q) = %v, want error containing %q", key, err, want)
		}
	}
	if _, err := NewPublicClient("sk_test_abc"); err == nil || !strings.Contains(err.Error(), "never use a secret key") {
		t.Errorf("NewPublicClient(secret) = %v", err)
	}
	if _, err := NewPublicClient("nope"); err == nil {
		t.Error("NewPublicClient(unknown) should fail")
	}
}

func TestNewClientRejectsBadOptions(t *testing.T) {
	bad := []Option{
		WithDefaultTimeout(0),
		WithDefaultMaxRetries(-1),
		WithRetryDelay(-time.Second),
		WithBaseURL("ftp://example.com"),
		WithBaseURL("not a url"),
	}
	for i, opt := range bad {
		if _, err := NewClient("sk_test_1", opt); err == nil {
			t.Errorf("option %d: expected an error", i)
		}
	}
}

func TestKeyKind(t *testing.T) {
	if DetectKeyKind("sk_live_x") != KeyKindSecret || DetectKeyKind("pk_test_x") != KeyKindPublishable {
		t.Fatal("prefix detection")
	}
	if DetectKeyKind(strings.Repeat("a", 40)+"sk_") != KeyKindUnknown {
		t.Fatal("marker past the 32 character window must not count")
	}
	if !IsTestKey("sk_test_1") || IsTestKey("sk_live_1") {
		t.Fatal("IsTestKey")
	}
}

func TestHeadersAndUserAgent(t *testing.T) {
	m := newMockServer(t, okReply(map[string]any{"id": "cus_1"}))
	client, _ := newTestClient(t, m, WithAppInfo("shop/1.0"))
	if _, err := client.Customers.Get(ctx(), "cus_1", WithHeader("X-Trace", "abc")); err != nil {
		t.Fatal(err)
	}
	h := m.Last().Header
	if h.Get("Authorization") != "Bearer sk_test_123" {
		t.Errorf("Authorization = %q", h.Get("Authorization"))
	}
	if h.Get("Accept") != "application/json" || h.Get("Content-Type") != "" {
		t.Errorf("Accept %q, Content-Type %q", h.Get("Accept"), h.Get("Content-Type"))
	}
	if h.Get("User-Agent") != "hsrcpay-go/"+Version+" shop/1.0" {
		t.Errorf("User-Agent = %q", h.Get("User-Agent"))
	}
	if h.Get("X-Trace") != "abc" {
		t.Errorf("X-Trace = %q", h.Get("X-Trace"))
	}
}

func TestBaseURLWithPathAndEscapedIDs(t *testing.T) {
	m := newMockServer(t, okReply(map[string]any{"id": "x"}))
	client, _ := newTestClient(t, m, WithBaseURL(m.server.URL+"/proxy/"))
	if _, err := client.Customers.Get(ctx(), " a/b?c "); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/proxy/v1/customers/a%2Fb%3Fc", map[string]string{})
}

func TestEmptyIDIsRejectedBeforeSending(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Customers.Get(ctx(), "  ")
	var valErr *ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("want ValidationError, got %v", err)
	}
	if Classify(err).Kind != ErrorKindValidation {
		t.Fatalf("kind %s", Classify(err).Kind)
	}
	if len(m.Calls()) != 0 {
		t.Fatal("no request should be sent")
	}
}

func TestAPIErrorEnvelope(t *testing.T) {
	rep := errReply(409, "Customer has subscriptions", map[string]any{"code": "customer_has_active_subscriptions"})
	rep.headers = map[string]string{"X-Request-Id": "req_9"}
	m := newMockServer(t, rep)
	client, _ := newTestClient(t, m)
	err := client.Customers.Delete(ctx(), "cus_1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("want APIError, got %v", err)
	}
	if apiErr.StatusCode != 409 || apiErr.Code != 409 || apiErr.ErrorCode != "customer_has_active_subscriptions" || apiErr.RequestID != "req_9" {
		t.Fatalf("unexpected %+v", apiErr)
	}
	if apiErr.Message != "Customer has subscriptions" {
		t.Fatalf("message %q", apiErr.Message)
	}
	c := Classify(err)
	if c.Kind != ErrorKindConflict || c.Retryable || c.ErrorCode != "customer_has_active_subscriptions" {
		t.Fatalf("classification %+v", c)
	}
	if !strings.Contains(err.Error(), "req_9") {
		t.Fatalf("Error() should carry the request id: %s", err)
	}
	if len(m.Calls()) != 1 {
		t.Fatal("a 409 must not be retried")
	}
}

func TestAPIErrorBareCodeAndStringError(t *testing.T) {
	m := newMockServer(t,
		reply{status: 422, body: `{"code":"immutable_field","field":"currency"}`},
		reply{status: 500, body: `{"error":"boom"}`},
		reply{status: 502, body: `<html>bad gateway</html>`},
	)
	client, _ := newTestClient(t, m, WithDefaultMaxRetries(0))

	_, err := client.Customers.Get(ctx(), "c")
	var apiErr *APIError
	errors.As(err, &apiErr)
	if apiErr.ErrorCode != "immutable_field" || apiErr.Message != "immutable_field" {
		t.Fatalf("bare code: %+v", apiErr)
	}
	if d, _ := apiErr.Details.(map[string]any); d["field"] != "currency" {
		t.Fatalf("field detail: %v", apiErr.Details)
	}
	if Classify(err).Kind != ErrorKindInvalidRequest {
		t.Fatal("422 is invalid_request")
	}

	_, err = client.Customers.Get(ctx(), "c")
	errors.As(err, &apiErr)
	if apiErr.Message != "boom" || Classify(err).Kind != ErrorKindServer {
		t.Fatalf("string error: %+v", apiErr)
	}

	_, err = client.Customers.Get(ctx(), "c")
	errors.As(err, &apiErr)
	if apiErr.StatusCode != 502 || apiErr.Message != "<html>bad gateway</html>" || !Classify(err).Retryable {
		t.Fatalf("non JSON error: %+v", apiErr)
	}
}

func TestGetRetriesWithBackoffAndRetryAfter(t *testing.T) {
	limited := errReply(429, "slow down", nil)
	limited.headers = map[string]string{"Retry-After": "2"}
	m := newMockServer(t, errReply(503, "down", nil), limited, okReply(map[string]any{"id": "cus_1"}))
	client, slept := newTestClient(t, m)
	customer, err := client.Customers.Get(ctx(), "cus_1")
	if err != nil {
		t.Fatal(err)
	}
	if customer.ID != "cus_1" || len(m.Calls()) != 3 {
		t.Fatalf("calls %d", len(m.Calls()))
	}
	if len(slept.list) != 2 || slept.list[0] != 500*time.Millisecond || slept.list[1] != 2*time.Second {
		t.Fatalf("sleeps %v", slept.list)
	}
}

func TestRetryBudgetAndLongRetryAfter(t *testing.T) {
	m := newMockServer(t, errReply(503, "down", nil))
	client, slept := newTestClient(t, m)
	_, err := client.Customers.Get(ctx(), "cus_1")
	if Classify(err).StatusCode != 503 || len(m.Calls()) != 3 {
		t.Fatalf("want 3 attempts, got %d (%v)", len(m.Calls()), err)
	}
	if slept.list[1] != time.Second {
		t.Fatalf("exponential backoff: %v", slept.list)
	}

	maintenance := errReply(503, "maintenance", nil)
	maintenance.headers = map[string]string{"Retry-After": "600"}
	m2 := newMockServer(t, maintenance)
	client2, _ := newTestClient(t, m2)
	_, err = client2.Customers.Get(ctx(), "cus_1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.RetryAfter != 10*time.Minute || len(m2.Calls()) != 1 {
		t.Fatalf("a long Retry-After is reported, not slept through: %v, %d calls", err, len(m2.Calls()))
	}

	m3 := newMockServer(t, errReply(503, "down", nil))
	client3, _ := newTestClient(t, m3)
	_, _ = client3.Customers.Get(ctx(), "cus_1", WithMaxRetries(0))
	if len(m3.Calls()) != 1 {
		t.Fatal("WithMaxRetries(0) sends once")
	}
}

func TestPostIsNotRetried(t *testing.T) {
	m := newMockServer(t, errReply(503, "down", nil))
	client, _ := newTestClient(t, m)
	_, err := client.Customers.Create(ctx(), &CustomerCreateParams{Name: "Ada"}, WithIdempotencyKey("k1"))
	if err == nil || len(m.Calls()) != 1 {
		t.Fatalf("POST without an idempotent endpoint is sent once, got %d", len(m.Calls()))
	}
	if m.Last().Header.Get("Idempotency-Key") != "k1" {
		t.Fatal("the key is still sent")
	}
}

func TestIdempotencyKeyLength(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Customers.Create(ctx(), &CustomerCreateParams{Name: "A"}, WithIdempotencyKey(strings.Repeat("k", 256)))
	if !IsKind(err, ErrorKindValidation) || len(m.Calls()) != 0 {
		t.Fatalf("got %v", err)
	}
}

func TestNetworkErrorsAreRetriedThenReported(t *testing.T) {
	m := newMockServer(t, reply{drop: true})
	client, slept := newTestClient(t, m)
	_, err := client.Customers.Get(ctx(), "cus_1")
	var connErr *ConnectionError
	if !errors.As(err, &connErr) || Classify(err).Kind != ErrorKindNetwork || !IsRetryable(err) {
		t.Fatalf("want ConnectionError, got %v", err)
	}
	if len(slept.list) != 2 {
		t.Fatalf("want 2 retries, slept %v", slept.list)
	}
}

func TestInvalidJSONSuccessBodyIsNotRetried(t *testing.T) {
	m := newMockServer(t, reply{status: 200, body: "not json"})
	client, _ := newTestClient(t, m)
	_, err := client.Customers.Get(ctx(), "cus_1")
	var connErr *ConnectionError
	if !errors.As(err, &connErr) || len(m.Calls()) != 1 {
		t.Fatalf("got %v after %d calls", err, len(m.Calls()))
	}
}

func TestTimeoutAndCancel(t *testing.T) {
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	server := newMockServer(t)
	server.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	})
	client, _ := newTestClient(t, server, WithDefaultTimeout(20*time.Millisecond), WithDefaultMaxRetries(1))
	_, err := client.Customers.Get(ctx(), "cus_1")
	var timeoutErr *TimeoutError
	if !errors.As(err, &timeoutErr) || timeoutErr.Timeout != 20*time.Millisecond || Classify(err).Kind != ErrorKindTimeout {
		t.Fatalf("want TimeoutError, got %v", err)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = client.Customers.Get(cancelled, "cus_1")
	if !errors.Is(err, context.Canceled) || Classify(err).Kind != ErrorKindAborted {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestClassifyOther(t *testing.T) {
	if Classify(nil).Kind != ErrorKindUnknown || Classify(errors.New("x")).Kind != ErrorKindUnknown {
		t.Fatal("unknown")
	}
	if Classify(ErrWebhookSignature).Kind != ErrorKindWebhookSignature {
		t.Fatal("webhook signature")
	}
	for status, kind := range map[int]ErrorKind{401: ErrorKindAuthentication, 403: ErrorKindPermission, 404: ErrorKindNotFound, 400: ErrorKindInvalidRequest, 504: ErrorKindServer} {
		if got := Classify(&APIError{StatusCode: status}).Kind; got != kind {
			t.Errorf("%d: %s", status, got)
		}
	}
}

func TestNullable(t *testing.T) {
	type body struct {
		A Nullable[string] `json:"a,omitzero"`
		B Nullable[string] `json:"b,omitzero"`
		C Nullable[int64]  `json:"c,omitzero"`
	}
	raw, err := jsonMarshal(body{B: Null[string](), C: Value[int64](5)})
	if err != nil || raw != `{"b":null,"c":5}` {
		t.Fatalf("got %s, %v", raw, err)
	}
	var back body
	if err := jsonUnmarshal(`{"b":null,"c":7}`, &back); err != nil {
		t.Fatal(err)
	}
	if v, ok := back.C.Get(); !ok || v != 7 || !back.B.IsNull() || !back.A.IsZero() {
		t.Fatalf("round trip %+v", back)
	}
}
