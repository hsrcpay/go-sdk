package hsrcpay

import (
	"context"
	"errors"
)

// ErrorKind is a stable category for any error the SDK returns.
type ErrorKind string

// Error kinds returned by [Classify].
const (
	// ErrorKindValidation: arguments rejected on the client before any request was sent.
	ErrorKindValidation ErrorKind = "validation"
	// ErrorKindInvalidRequest: the API rejected the request as malformed or invalid (400, 422 and other 4xx).
	ErrorKindInvalidRequest ErrorKind = "invalid_request"
	// ErrorKindAuthentication: missing, invalid or expired API key (401).
	ErrorKindAuthentication ErrorKind = "authentication"
	// ErrorKindPermission: the key is valid but not allowed to do this (403).
	ErrorKindPermission ErrorKind = "permission"
	ErrorKindNotFound   ErrorKind = "not_found"
	// ErrorKindConflict: the resource state forbids the operation (409).
	ErrorKindConflict    ErrorKind = "conflict"
	ErrorKindRateLimited ErrorKind = "rate_limited"
	// ErrorKindServer: the API failed (5xx).
	ErrorKindServer ErrorKind = "server"
	// ErrorKindNetwork: no usable response (DNS, socket, TLS or a body that is not JSON).
	ErrorKindNetwork ErrorKind = "network"
	ErrorKindTimeout ErrorKind = "timeout"
	// ErrorKindAborted: the caller's context was canceled or its deadline passed.
	ErrorKindAborted ErrorKind = "aborted"
	// ErrorKindWebhookSignature: a webhook payload failed signature verification.
	ErrorKindWebhookSignature ErrorKind = "webhook_signature"
	ErrorKindUnknown          ErrorKind = "unknown"
)

// Classification summarizes an error.
type Classification struct {
	Kind ErrorKind
	// Retryable reports whether repeating the same call can succeed without changing it. Mutating calls still need
	// an idempotency key.
	Retryable bool
	// StatusCode is the HTTP status for API errors, 0 otherwise.
	StatusCode int
	// ErrorCode is the API's machine-readable reason, when it sent one.
	ErrorCode string
}

func isRetryableStatus(status int) bool {
	return status == 429 || status == 502 || status == 503 || status == 504
}

func kindOfStatus(status int) ErrorKind {
	switch {
	case status == 401:
		return ErrorKindAuthentication
	case status == 403:
		return ErrorKindPermission
	case status == 404:
		return ErrorKindNotFound
	case status == 409:
		return ErrorKindConflict
	case status == 429:
		return ErrorKindRateLimited
	case status >= 500:
		return ErrorKindServer
	case status >= 400:
		return ErrorKindInvalidRequest
	default:
		return ErrorKindUnknown
	}
}

// Classify maps any error from the SDK to a stable category plus a retry hint. A nil error is [ErrorKindUnknown].
func Classify(err error) Classification {
	var apiErr *APIError
	var timeoutErr *TimeoutError
	var connErr *ConnectionError
	var valErr *ValidationError
	switch {
	case err == nil:
		return Classification{Kind: ErrorKindUnknown}
	case errors.As(err, &apiErr):
		return Classification{
			Kind:       kindOfStatus(apiErr.StatusCode),
			Retryable:  isRetryableStatus(apiErr.StatusCode),
			StatusCode: apiErr.StatusCode,
			ErrorCode:  apiErr.ErrorCode,
		}
	case errors.As(err, &timeoutErr):
		return Classification{Kind: ErrorKindTimeout, Retryable: true}
	case errors.As(err, &connErr):
		return Classification{Kind: ErrorKindNetwork, Retryable: true}
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return Classification{Kind: ErrorKindAborted}
	case errors.As(err, &valErr):
		return Classification{Kind: ErrorKindValidation}
	case errors.Is(err, ErrWebhookSignature):
		return Classification{Kind: ErrorKindWebhookSignature}
	default:
		return Classification{Kind: ErrorKindUnknown}
	}
}

// IsRetryable reports whether repeating the same call can succeed.
func IsRetryable(err error) bool { return Classify(err).Retryable }

// IsKind reports whether err falls in kind.
func IsKind(err error, kind ErrorKind) bool { return Classify(err).Kind == kind }
