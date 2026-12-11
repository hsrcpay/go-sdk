package hsrcpay

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// APIError is returned when the API answers with a non-2xx status.
type APIError struct {
	// StatusCode is the HTTP status.
	StatusCode int
	// Message is the human readable reason.
	Message string
	// Code is the platform error code from `error.code`, usually the HTTP status echoed by the server. 0 when absent.
	Code int
	// ErrorCode is the machine-readable reason when the API sent one: `error.details.code` of the envelope
	// (idempotency_key_in_use, payment_outcome_pending, ...) or the `code` of a bare `{ code }` body (immutable_field).
	ErrorCode string
	// Details is `error.details` of the envelope, decoded as JSON.
	Details any
	// Body is the raw response body.
	Body []byte
	// RequestID is the x-request-id response header. Include it when you contact support.
	RequestID string
	// RetryAfter is the Retry-After header, sent with 429 and with 503 during planned maintenance. 0 when absent.
	RetryAfter time.Duration
}

// Error returns the status, the message, the error code and the request id, for example
// "hsrcpay: 409 Customer has active subscriptions (customer_has_active_subscriptions) [request req_1]".
func (e *APIError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "hsrcpay: %d %s", e.StatusCode, e.Message)
	if e.ErrorCode != "" && e.ErrorCode != e.Message {
		fmt.Fprintf(&b, " (%s)", e.ErrorCode)
	}
	if e.RequestID != "" {
		fmt.Fprintf(&b, " [request %s]", e.RequestID)
	}
	return b.String()
}

// ConnectionError means the request never produced a usable HTTP response: DNS, socket, TLS or a body that is not
// JSON. Unwrap it for the cause.
type ConnectionError struct {
	// Message says what failed, for example "request failed".
	Message string
	// Err is the underlying error from net/http or encoding/json; nil when there is none.
	Err error
	// reachedServer is set when the API answered but the reply was unusable; such a call is not retried.
	reachedServer bool
}

// Error returns the message and the cause.
func (e *ConnectionError) Error() string {
	if e.Err != nil {
		return "hsrcpay: " + e.Message + ": " + e.Err.Error()
	}
	return "hsrcpay: " + e.Message
}

// Unwrap returns the cause, so [errors.Is] and [errors.As] see it.
func (e *ConnectionError) Unwrap() error { return e.Err }

// TimeoutError means one attempt ran longer than its timeout. It is not returned when the caller's context ends:
// that returns the context error.
type TimeoutError struct {
	// Timeout is the per-attempt limit that was exceeded.
	Timeout time.Duration
}

// Error returns the timeout that was exceeded.
func (e *TimeoutError) Error() string {
	return fmt.Sprintf("hsrcpay: request timed out after %s", e.Timeout)
}

// ValidationIssue is one problem found in the arguments.
type ValidationIssue struct {
	// Path is the dotted field path, for example "items.0.price_id". Empty for the arguments as a whole.
	Path string
	// Message says what is wrong, for example "is required".
	Message string
}

// ValidationError is returned before any request is sent when the arguments break the API contract.
type ValidationError struct {
	// Label names what was checked, for example "customers.create params".
	Label string
	// Issues lists every problem found, in field order.
	Issues []ValidationIssue
}

// Error lists every issue with its field path.
func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Issues))
	for _, issue := range e.Issues {
		path := issue.Path
		if path == "" {
			path = "(root)"
		}
		parts = append(parts, path+": "+issue.Message)
	}
	return "hsrcpay: invalid " + e.Label + ": " + strings.Join(parts, "; ")
}

// ErrWebhookSignature means a webhook signature does not match the payload and secret.
var ErrWebhookSignature = errors.New("hsrcpay: webhook signature does not match the payload")

// validator is implemented by params that check themselves before a request is sent.
type validator interface {
	validate(v *validation)
}

// validation collects issues for one set of arguments.
type validation struct {
	issues []ValidationIssue
}

func (v *validation) add(path, message string) {
	v.issues = append(v.issues, ValidationIssue{Path: path, Message: message})
}

func (v *validation) required(path, value string) {
	if strings.TrimSpace(value) == "" {
		v.add(path, "is required")
	}
}

func (v *validation) positive(path string, value *int64) {
	if value != nil && *value <= 0 {
		v.add(path, "must be positive")
	}
}

func (v *validation) nonNegative(path string, value *int64) {
	if value != nil && *value < 0 {
		v.add(path, "must not be negative")
	}
}

func (v *validation) metadata(path string, value Metadata) {
	if len(value) > MaxMetadataKeys {
		v.add(path, fmt.Sprintf("must not exceed %d key-value pairs", MaxMetadataKeys))
	}
}

func (v *validation) oneOf(path, value string, allowed ...string) {
	if value == "" {
		return
	}
	for _, a := range allowed {
		if value == a {
			return
		}
	}
	v.add(path, "must be one of "+strings.Join(allowed, ", "))
}

// indexPath builds "items.0.price_id" style paths.
func indexPath(list string, index int, field string) string {
	path := list + "." + strconv.Itoa(index)
	if field != "" {
		path += "." + field
	}
	return path
}

// looksLikeEmail is a light check: one @ with text on both sides and a dot in the domain. The API decides the rest.
func looksLikeEmail(value string) bool {
	local, domain, ok := strings.Cut(value, "@")
	return ok && local != "" && strings.Contains(domain, ".") && !strings.ContainsAny(value, " \t\r\n") &&
		!strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".") && !strings.Contains(domain, "@")
}

func (v *validation) err(label string) error {
	if len(v.issues) == 0 {
		return nil
	}
	return &ValidationError{Label: label, Issues: v.issues}
}

// check runs the params' own validation, if any.
func check(label string, params any) error {
	if params == nil {
		return nil
	}
	val, ok := params.(validator)
	if !ok {
		return nil
	}
	if isNilPointer(params) {
		return nil
	}
	var v validation
	val.validate(&v)
	return v.err(label)
}
