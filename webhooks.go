package hsrcpay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"strings"
	"time"
)

// WebhookDeliveryStatus is the state of a delivery. FAILED is final: the retries are used up.
type WebhookDeliveryStatus string

// Webhook delivery statuses.
const (
	WebhookDeliveryStatusPending    WebhookDeliveryStatus = "PENDING"
	WebhookDeliveryStatusProcessing WebhookDeliveryStatus = "PROCESSING"
	WebhookDeliveryStatusSucceeded  WebhookDeliveryStatus = "SUCCEEDED"
	WebhookDeliveryStatusFailed     WebhookDeliveryStatus = "FAILED"
)

// WebhookDeliveryAttemptStatus is the state of one delivery attempt.
type WebhookDeliveryAttemptStatus string

// Webhook delivery attempt statuses.
const (
	WebhookDeliveryAttemptStatusPending   WebhookDeliveryAttemptStatus = "PENDING"
	WebhookDeliveryAttemptStatusSucceeded WebhookDeliveryAttemptStatus = "SUCCEEDED"
	WebhookDeliveryAttemptStatusFailed    WebhookDeliveryAttemptStatus = "FAILED"
)

// Webhook is an endpoint that receives signed event deliveries.
type Webhook struct {
	Object        string   `json:"object"`
	ID            string   `json:"id"`
	AccountID     string   `json:"account_id"`
	Endpoint      string   `json:"endpoint"`
	EnabledEvents []string `json:"enabled_events"`
	// Secret is the signing secret MASKED (first and last characters only). It cannot verify signatures: read the
	// raw secret with [WebhooksService.Secret].
	Secret    string    `json:"secret"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// WebhookSecret is the raw signing secret of a webhook. Store it; do not log it.
type WebhookSecret struct {
	WebhookID string `json:"webhook_id"`
	Secret    string `json:"secret"`
}

// WebhookDeliveryAttempt is one try to deliver an event.
type WebhookDeliveryAttempt struct {
	Object     string                       `json:"object"`
	ID         string                       `json:"id"`
	DeliveryID string                       `json:"delivery_id"`
	Status     WebhookDeliveryAttemptStatus `json:"status"`
	// ResponseCode is the HTTP status the endpoint answered with.
	ResponseCode *int `json:"response_code"`
	// ResponseBody is what the endpoint answered, as stored by the platform (today an object with `text` and
	// `json`).
	ResponseBody       any       `json:"response_body"`
	ResponseBodyLength *int      `json:"response_body_length"`
	FailReason         *string   `json:"fail_reason"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// WebhookDelivery is the delivery of one event to one webhook. The API embeds DeliveryAttempts (newest first) and
// Webhook on both the list and the single read.
type WebhookDelivery struct {
	Object           string                   `json:"object"`
	ID               string                   `json:"id"`
	WebhookID        string                   `json:"webhook_id"`
	EventID          *string                  `json:"event_id"`
	EventType        string                   `json:"event_type"`
	Status           WebhookDeliveryStatus    `json:"status"`
	Attempts         int                      `json:"attempts"`
	NextRetryAt      *time.Time               `json:"next_retry_at"`
	CreatedAt        time.Time                `json:"created_at"`
	UpdatedAt        time.Time                `json:"updated_at"`
	DeliveryAttempts []WebhookDeliveryAttempt `json:"delivery_attempts"`
	Webhook          *Webhook                 `json:"webhook"`
}

// WebhookListParams selects the account whose webhooks are listed.
type WebhookListParams struct {
	// AccountID defaults to the key's account.
	AccountID *string `query:"account_id"`
}

// WebhookCreateParams registers a webhook. The server generates the signing secret.
type WebhookCreateParams struct {
	// AccountID is sent as a query parameter. Leave it empty with an API key: the key's account is used.
	AccountID *string `json:"-" query:"account_id"`
	// Endpoint is the HTTPS URL that receives the signed POST deliveries.
	Endpoint string `json:"endpoint"`
	// EnabledEvents are the event type names to deliver. An empty list delivers nothing until you set events; nil
	// is sent as an empty list.
	EnabledEvents []string `json:"enabled_events"`
}

func (p *WebhookCreateParams) validate(v *validation) {
	v.required("endpoint", p.Endpoint)
	if strings.TrimSpace(p.Endpoint) != "" {
		checkoutValidateURL(v, "endpoint", &p.Endpoint)
	}
}

// WebhookUpdateParams changes a webhook. Every field is optional.
type WebhookUpdateParams struct {
	Endpoint *string `json:"endpoint,omitempty"`
	// EnabledEvents replaces the event list when not nil. An empty, non-nil slice stops every delivery.
	EnabledEvents []string `json:"enabled_events,omitzero"`
	// Secret rotates the signing secret; deliveries after the change use the new one.
	Secret *string `json:"secret,omitempty"`
}

func (p *WebhookUpdateParams) validate(v *validation) {
	checkoutValidateURL(v, "endpoint", p.Endpoint)
	if p.Secret != nil {
		v.required("secret", *p.Secret)
	}
}

// WebhookDeliveryListParams filters the delivery list.
type WebhookDeliveryListParams struct {
	PageParams
	// AccountID defaults to the key's account.
	AccountID *string `query:"account_id"`
	// WebhookID returns only the deliveries of this webhook.
	WebhookID *string `query:"webhook_id"`
}

func (p *WebhookDeliveryListParams) validate(v *validation) { p.validatePage(v) }

// WebhooksService manages webhook endpoints and reads their deliveries.
type WebhooksService struct {
	b *backend
	// Deliveries reads the deliveries of the account's webhooks.
	Deliveries *WebhookDeliveriesService
}

func newWebhooksService(b *backend) *WebhooksService {
	return &WebhooksService{b: b, Deliveries: &WebhookDeliveriesService{b: b}}
}

// List returns every webhook of the account. The reply is a plain list, not a page.
func (s *WebhooksService) List(ctx context.Context, params *WebhookListParams, opts ...RequestOption) ([]Webhook, error) {
	return callList[Webhook](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "webhooks"},
		query: params, label: "webhooks.list params",
	}, opts)
}

// Create registers a webhook. The reply shows the secret masked: read it with Secret.
func (s *WebhooksService) Create(ctx context.Context, params *WebhookCreateParams, opts ...RequestOption) (*Webhook, error) {
	body := WebhookCreateParams{}
	if params != nil {
		body = *params
	}
	if body.EnabledEvents == nil {
		body.EnabledEvents = []string{}
	}
	return call[Webhook](ctx, s.b, &request{
		method: http.MethodPost, segments: []string{"v1", "webhooks"},
		query: &body, body: &body, params: &body, label: "webhooks.create params",
	}, opts)
}

// Get returns a webhook.
func (s *WebhooksService) Get(ctx context.Context, webhookID string, opts ...RequestOption) (*Webhook, error) {
	return call[Webhook](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "webhooks", webhookID}}, opts)
}

// Update changes a webhook. It is a PUT with partial fields. A new Endpoint or Secret takes effect for the next
// delivery.
func (s *WebhooksService) Update(ctx context.Context, webhookID string, params *WebhookUpdateParams, opts ...RequestOption) (*Webhook, error) {
	if params == nil {
		params = &WebhookUpdateParams{}
	}
	return call[Webhook](ctx, s.b, &request{
		method: http.MethodPut, segments: []string{"v1", "webhooks", webhookID},
		body: params, params: params, label: "webhooks.update params",
	}, opts)
}

// Delete soft-deletes a webhook. Pending deliveries may be cancelled.
func (s *WebhooksService) Delete(ctx context.Context, webhookID string, opts ...RequestOption) error {
	return callVoid(ctx, s.b, &request{method: http.MethodDelete, segments: []string{"v1", "webhooks", webhookID}}, opts)
}

// Secret returns the raw signing secret of a webhook. Store it; do not log it. Each read is audited.
func (s *WebhooksService) Secret(ctx context.Context, webhookID string, opts ...RequestOption) (*WebhookSecret, error) {
	return call[WebhookSecret](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "webhooks", webhookID, "secret"}}, opts)
}

// WebhookDeliveriesService reads webhook deliveries.
type WebhookDeliveriesService struct {
	b *backend
}

// List returns one page of deliveries, newest first. The API's page size defaults to 20.
func (s *WebhookDeliveriesService) List(ctx context.Context, params *WebhookDeliveryListParams, opts ...RequestOption) (*Page[WebhookDelivery], error) {
	return callPage[WebhookDelivery](ctx, s.b, &request{
		method: http.MethodGet, segments: []string{"v1", "webhooks", "deliveries"},
		query: params, params: params, label: "webhooks.deliveries.list params",
	}, opts)
}

// ListAutoPaging iterates over every delivery from the page params selects, fetching pages as needed.
func (s *WebhookDeliveriesService) ListAutoPaging(ctx context.Context, params *WebhookDeliveryListParams, opts ...RequestOption) iter.Seq2[WebhookDelivery, error] {
	var start *PageParams
	if params != nil {
		start = &params.PageParams
	}
	return paginate(ctx, start, func(ctx context.Context, page int) (*Page[WebhookDelivery], error) {
		return s.List(ctx, withPage(params, page), opts...)
	})
}

// Get returns a delivery with its attempts and its webhook.
func (s *WebhookDeliveriesService) Get(ctx context.Context, deliveryID string, opts ...RequestOption) (*WebhookDelivery, error) {
	return call[WebhookDelivery](ctx, s.b, &request{method: http.MethodGet, segments: []string{"v1", "webhooks", "deliveries", deliveryID}}, opts)
}

// WebhookSignatureHeader is the header that carries the signature of every delivery.
const WebhookSignatureHeader = "X-Hsrcpay-Signature"

// webhookSignaturePrefix starts every signature value.
const webhookSignaturePrefix = "sha256="

// MaxWebhookPayloadBytes is the largest body [ParseWebhookRequest] reads.
const MaxWebhookPayloadBytes = 1 << 20

// WebhookEventMetadata names the account and the resource an event is about.
type WebhookEventMetadata struct {
	AccountID string `json:"accountId"`
	// SubjectID is the id of the resource, for example a payment id.
	SubjectID string `json:"subjectId"`
	// SubjectType is the type of the resource, for example "payment".
	SubjectType string `json:"subjectType"`
}

// WebhookEventData carries the resource of an event.
type WebhookEventData struct {
	// Object is the resource as it was when the event happened. Its "object" field names the type ("payment",
	// "charge", "checkout_session", "refund", "payment_method"). Amounts in it are decimal strings of minor units.
	// Decode it with [WebhookEventData.UnmarshalObject].
	Object json.RawMessage `json:"object"`
}

// ObjectType returns the "object" field of the resource, for example "payment". It is empty when the field is
// missing.
func (d WebhookEventData) ObjectType() string {
	var head struct {
		Object string `json:"object"`
	}
	_ = json.Unmarshal(d.Object, &head)
	return head.Object
}

// UnmarshalObject decodes the resource into v, for example a struct of your own or a map.
func (d WebhookEventData) UnmarshalObject(v any) error {
	return json.Unmarshal(d.Object, v)
}

// WebhookEvent is the envelope of a delivered event.
type WebhookEvent struct {
	// ID is stable per event: use it to ignore duplicates, since deliveries are retried. The scheme has no
	// timestamp, so this is also the only replay protection.
	ID string `json:"id"`
	// Event is the event type, for example "payment.succeeded".
	Event       string               `json:"event"`
	Metadata    WebhookEventMetadata `json:"metadata"`
	CreatedAt   time.Time            `json:"createdAt"`
	SandboxMode bool                 `json:"sandboxMode"`
	Data        WebhookEventData     `json:"data"`
}

// VerifyWebhookSignature checks the X-Hsrcpay-Signature header of a delivery: "sha256=" followed by the lowercase
// hex HMAC-SHA256 of the raw request body, keyed with the webhook secret. Pass the body exactly as received,
// before any JSON parsing. The comparison runs in constant time. It returns false on a mismatch, a missing
// signature or an empty secret.
func VerifyWebhookSignature(payload []byte, signature, secret string) bool {
	if secret == "" {
		return false
	}
	signature = strings.TrimSpace(signature)
	if !strings.HasPrefix(signature, webhookSignaturePrefix) {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expected := webhookSignaturePrefix + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

// ConstructWebhookEvent verifies the signature, then parses the body into a [WebhookEvent]. It returns a
// [ValidationError] when secret is empty, an error wrapping [ErrWebhookSignature] when the signature does not
// match, and a [ValidationError] when the body is not an event envelope.
func ConstructWebhookEvent(payload []byte, signature, secret string) (*WebhookEvent, error) {
	if secret == "" {
		return nil, &ValidationError{Label: "webhook secret", Issues: []ValidationIssue{{Message: "is required"}}}
	}
	if !VerifyWebhookSignature(payload, signature, secret) {
		return nil, ErrWebhookSignature
	}
	var event WebhookEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, &ValidationError{Label: "webhook event", Issues: []ValidationIssue{{Message: "body is not a JSON event envelope: " + err.Error()}}}
	}
	var v validation
	v.required("id", event.ID)
	v.required("event", event.Event)
	if len(event.Data.Object) == 0 || string(event.Data.Object) == "null" {
		v.add("data.object", "is required")
	}
	if err := v.err("webhook event"); err != nil {
		return nil, err
	}
	return &event, nil
}

// ParseWebhookRequest reads the body (at most [MaxWebhookPayloadBytes]) and the [WebhookSignatureHeader] of an
// incoming delivery and returns the verified event, as [ConstructWebhookEvent] does. It consumes r.Body. Answer
// the delivery with a 2xx status and the body "ok" once you have stored the event.
func ParseWebhookRequest(r *http.Request, secret string) (*WebhookEvent, error) {
	if r == nil || r.Body == nil {
		return nil, errors.New("hsrcpay: webhook request has no body")
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, MaxWebhookPayloadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("hsrcpay: cannot read webhook body: %w", err)
	}
	if len(payload) > MaxWebhookPayloadBytes {
		return nil, fmt.Errorf("hsrcpay: webhook body exceeds %d bytes", MaxWebhookPayloadBytes)
	}
	return ConstructWebhookEvent(payload, r.Header.Get(WebhookSignatureHeader), secret)
}
