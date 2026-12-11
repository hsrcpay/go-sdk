package hsrcpay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// maxBackoff is the longest wait between two attempts. A longer Retry-After is not waited for: the error is
// returned instead, so a planned maintenance window does not hang the caller.
const maxBackoff = 8 * time.Second

const maxIdempotencyKeyLength = 255

// maxErrorSnippet is how much of a non-JSON error body ends up in the error message.
const maxErrorSnippet = 200

// backend sends requests and maps replies to results. One backend is shared by every service of a client.
type backend struct {
	apiKey string
	// baseURL has no trailing slash.
	baseURL    string
	httpClient *http.Client
	userAgent  string
	timeout    time.Duration
	maxRetries int
	retryDelay time.Duration
	// jitter returns a value in [0, 1). Injected so tests are deterministic.
	jitter func() float64
	// sleep waits d or until ctx ends. Injected so tests do not wait.
	sleep func(ctx context.Context, d time.Duration) error
}

// request describes one API call.
type request struct {
	method string
	// segments are the path segments, for example {"v1", "payments", id, "confirm"}. Each one is trimmed, must not
	// be empty and is escaped, so an id can never change the route.
	segments []string
	// query is a struct whose fields carry `query:"name"` tags, or url.Values. nil sends none.
	query any
	// body is JSON-encoded. nil sends no body.
	body any
	// label names the params in validation errors, for example "customers.create params".
	label string
	// params are validated before sending when they implement validator. Usually the same value as query or body.
	params any
	// honorsIdempotencyKey marks an endpoint on which the API honors Idempotency-Key. Only there does a key make a
	// POST or PATCH safe to repeat; every other endpoint ignores the header.
	honorsIdempotencyKey bool
	// sendOnce marks a PUT or DELETE that is not safe to repeat after all (saving a routing policy writes a new
	// version each time). It is then sent once unless the caller sets WithMaxRetries.
	sendOnce bool
}

// RequestOption changes one call.
type RequestOption func(*callOptions)

type callOptions struct {
	timeout        time.Duration
	maxRetries     *int
	idempotencyKey string
	headers        http.Header
}

// WithIdempotencyKey sends Idempotency-Key (1 to 255 characters). The API honors it on payment confirmation, and
// only such a call is then retried automatically. Other endpoints ignore the header, so their POST and PATCH are
// sent once.
func WithIdempotencyKey(key string) RequestOption {
	return func(o *callOptions) { o.idempotencyKey = key }
}

// WithTimeout limits each attempt of this call. It overrides the client's timeout.
func WithTimeout(d time.Duration) RequestOption {
	return func(o *callOptions) { o.timeout = d }
}

// WithMaxRetries sets the retry budget of this call. It overrides the client's setting.
func WithMaxRetries(n int) RequestOption {
	return func(o *callOptions) { o.maxRetries = &n }
}

// WithHeader adds a header to this call, for example for tracing. It cannot replace Authorization.
func WithHeader(key, value string) RequestOption {
	return func(o *callOptions) {
		if o.headers == nil {
			o.headers = http.Header{}
		}
		o.headers.Add(key, value)
	}
}

func isSafeToRepeat(method string) bool {
	return method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete
}

func (b *backend) buildURL(req *request) (string, error) {
	var path strings.Builder
	for _, segment := range req.segments {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			return "", &ValidationError{Label: "path", Issues: []ValidationIssue{{Message: "an id argument is empty"}}}
		}
		path.WriteByte('/')
		path.WriteString(url.PathEscape(segment))
	}
	values, err := encodeQuery(req.query)
	if err != nil {
		return "", err
	}
	target := b.baseURL + path.String()
	if encoded := values.Encode(); encoded != "" {
		target += "?" + encoded
	}
	return target, nil
}

// do sends req and returns the raw response body of a 2xx reply.
func (b *backend) do(ctx context.Context, req *request, opts []RequestOption) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var o callOptions
	for _, opt := range opts {
		opt(&o)
	}
	if o.idempotencyKey != "" && len(o.idempotencyKey) > maxIdempotencyKeyLength {
		return nil, &ValidationError{Label: "request options", Issues: []ValidationIssue{{
			Path: "idempotency_key", Message: fmt.Sprintf("must be at most %d characters", maxIdempotencyKeyLength),
		}}}
	}
	if err := check(req.label, req.params); err != nil {
		return nil, err
	}
	target, err := b.buildURL(req)
	if err != nil {
		return nil, err
	}
	var payload []byte
	if req.body != nil {
		payload, err = json.Marshal(req.body)
		if err != nil {
			return nil, &ValidationError{Label: req.label, Issues: []ValidationIssue{{Message: err.Error()}}}
		}
	}

	timeout := b.timeout
	if o.timeout > 0 {
		timeout = o.timeout
	}
	maxRetries := 0
	if b.canRetry(req, o) {
		maxRetries = b.maxRetries
		if req.sendOnce {
			maxRetries = 0
		}
		if o.maxRetries != nil {
			maxRetries = *o.maxRetries
		}
	}

	for attempt := 0; ; attempt++ {
		body, retryAfter, err := b.attempt(ctx, req.method, target, payload, timeout, o)
		if err == nil {
			return body, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt >= maxRetries || !b.shouldRetry(err, retryAfter) {
			return nil, err
		}
		if sleepErr := b.sleep(ctx, b.backoff(attempt, retryAfter)); sleepErr != nil {
			return nil, sleepErr
		}
	}
}

func (b *backend) canRetry(req *request, o callOptions) bool {
	if isSafeToRepeat(req.method) {
		return true
	}
	return req.honorsIdempotencyKey && o.idempotencyKey != ""
}

func (b *backend) shouldRetry(err error, retryAfter time.Duration) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return isRetryableStatus(apiErr.StatusCode) && retryAfter <= maxBackoff
	}
	var timeoutErr *TimeoutError
	var connErr *ConnectionError
	if errors.As(err, &timeoutErr) {
		return true
	}
	// A 2xx body that is not JSON is a ConnectionError too, but the call already reached the API.
	return errors.As(err, &connErr) && !connErr.reachedServer
}

func (b *backend) backoff(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		return retryAfter
	}
	exp := b.retryDelay << attempt
	if exp <= 0 || exp > maxBackoff {
		exp = maxBackoff
	}
	d := exp + time.Duration(b.jitter()*float64(b.retryDelay))
	return min(d, maxBackoff)
}

// attempt sends one HTTP request. It returns the Retry-After of the reply, 0 when absent.
func (b *backend) attempt(ctx context.Context, method, target string, payload []byte, timeout time.Duration, o callOptions) ([]byte, time.Duration, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	httpReq, err := http.NewRequestWithContext(attemptCtx, method, target, reader)
	if err != nil {
		return nil, 0, &ConnectionError{Message: "cannot build request", Err: err, reachedServer: true}
	}
	for key, values := range o.headers {
		for _, value := range values {
			httpReq.Header.Add(key, value)
		}
	}
	httpReq.Header.Set("Authorization", "Bearer "+b.apiKey)
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", b.userAgent)
	if payload != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	if o.idempotencyKey != "" {
		httpReq.Header.Set("Idempotency-Key", o.idempotencyKey)
	}

	resp, err := b.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) {
			return nil, 0, &TimeoutError{Timeout: timeout}
		}
		return nil, 0, &ConnectionError{Message: "network error", Err: err}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) {
			return nil, 0, &TimeoutError{Timeout: timeout}
		}
		return nil, 0, &ConnectionError{Message: "cannot read response body", Err: err}
	}
	retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if len(bytes.TrimSpace(body)) > 0 && !json.Valid(body) {
			return nil, 0, &ConnectionError{Message: "response body is not valid JSON", reachedServer: true}
		}
		return body, 0, nil
	}
	return nil, retryAfter, parseAPIError(resp, body, retryAfter)
}

// parseRetryAfter reads Retry-After in seconds. The API never sends the HTTP-date form.
func parseRetryAfter(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	seconds, err := strconv.ParseFloat(raw, 64)
	if err != nil || seconds < 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

func parseAPIError(resp *http.Response, body []byte, retryAfter time.Duration) *APIError {
	apiErr := &APIError{
		StatusCode: resp.StatusCode,
		Body:       body,
		RequestID:  resp.Header.Get("X-Request-Id"),
		RetryAfter: retryAfter,
	}
	var parsed any
	if err := json.Unmarshal(body, &parsed); err != nil {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > maxErrorSnippet {
			snippet = snippet[:maxErrorSnippet]
		}
		apiErr.Message = firstNonEmpty(snippet, http.StatusText(resp.StatusCode), "Request failed")
		return apiErr
	}
	record, _ := parsed.(map[string]any)
	// `error` is an object in the standard envelope, and a plain string on an unexpected 500.
	envelope, _ := record["error"].(map[string]any)
	var details any
	if envelope != nil && envelope["details"] != nil {
		details = envelope["details"]
	}
	// A few endpoints refuse with a bare `{ code, field? }` body instead of the standard error envelope.
	bareCode, _ := record["code"].(string)
	detailsCode := ""
	if detailsMap, ok := details.(map[string]any); ok {
		detailsCode, _ = detailsMap["code"].(string)
	}
	apiErr.ErrorCode = firstNonEmpty(bareCode, detailsCode)
	if details == nil {
		if field, ok := record["field"].(string); ok && field != "" {
			details = map[string]any{"field": field}
		}
	}
	apiErr.Details = details
	if envelope != nil {
		if code, ok := envelope["code"].(float64); ok {
			apiErr.Code = int(code)
		}
	}
	envelopeMessage, _ := envelope["message"].(string)
	bodyMessage, _ := record["message"].(string)
	stringError, _ := record["error"].(string)
	apiErr.Message = firstNonEmpty(envelopeMessage, bodyMessage, stringError, apiErr.ErrorCode, http.StatusText(resp.StatusCode), "Request failed")
	return apiErr
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// envelope is the standard success reply.
type envelope[T any] struct {
	Data T `json:"data"`
}

func decode[T any](raw []byte, out *T) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &ConnectionError{Message: "cannot decode response", Err: err, reachedServer: true}
	}
	return nil
}

// call sends req and decodes the envelope `data` into a T.
func call[T any](ctx context.Context, b *backend, req *request, opts []RequestOption) (*T, error) {
	raw, err := b.do(ctx, req, opts)
	if err != nil {
		return nil, err
	}
	var env envelope[T]
	if err := decode(raw, &env); err != nil {
		return nil, err
	}
	return &env.Data, nil
}

// callList sends req and decodes the envelope `data` array. A null array is returned as an empty slice.
func callList[T any](ctx context.Context, b *backend, req *request, opts []RequestOption) ([]T, error) {
	raw, err := b.do(ctx, req, opts)
	if err != nil {
		return nil, err
	}
	var env envelope[[]T]
	if err := decode(raw, &env); err != nil {
		return nil, err
	}
	if env.Data == nil {
		env.Data = []T{}
	}
	return env.Data, nil
}

// callPage sends req and decodes a paginated list.
func callPage[T any](ctx context.Context, b *backend, req *request, opts []RequestOption) (*Page[T], error) {
	raw, err := b.do(ctx, req, opts)
	if err != nil {
		return nil, err
	}
	var page Page[T]
	if err := decode(raw, &page); err != nil {
		return nil, err
	}
	if page.Data == nil {
		page.Data = []T{}
	}
	return &page, nil
}

// callVoid sends req and ignores the reply body.
func callVoid(ctx context.Context, b *backend, req *request, opts []RequestOption) error {
	_, err := b.do(ctx, req, opts)
	return err
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
