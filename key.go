package hsrcpay

import "strings"

// KeyKind tells secret and publishable API keys apart.
type KeyKind string

// Key kinds.
const (
	KeyKindSecret      KeyKind = "secret"
	KeyKindPublishable KeyKind = "publishable"
	KeyKindUnknown     KeyKind = ""
)

// prefixWindow is how far into the key the API looks for its sk_ or pk_ marker.
const prefixWindow = 32

// DetectKeyKind reports whether apiKey is a secret key (sk_live_..., sk_test_...) or a publishable key
// (pk_live_..., pk_test_...). The API recognizes a key by sk_ or pk_ within its first 32 characters.
func DetectKeyKind(apiKey string) KeyKind {
	head := apiKey
	if len(head) > prefixWindow {
		head = head[:prefixWindow]
	}
	switch {
	case strings.Contains(head, "sk_"):
		return KeyKindSecret
	case strings.Contains(head, "pk_"):
		return KeyKindPublishable
	default:
		return KeyKindUnknown
	}
}

// IsTestKey reports whether apiKey is a sandbox key. The API resolves the sandbox from the key itself.
func IsTestKey(apiKey string) bool { return strings.Contains(apiKey, "_test_") }
