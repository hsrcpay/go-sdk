package hsrcpay

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const webhookFixture = `{
  "object": "webhook", "id": "wh_1", "account_id": "acc_1", "endpoint": "https://merchant.example/hooks",
  "enabled_events": ["payment.succeeded"], "secret": "whsec_***abc123",
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"
}`

const webhookDeliveryFixture = `{
  "object": "webhook_delivery", "id": "wd_1", "webhook_id": "wh_1", "event_id": "ev_1", "event_type": "payment.succeeded",
  "status": "FAILED", "attempts": 1, "next_retry_at": null,
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z",
  "delivery_attempts": [{"object": "webhook_delivery_attempt", "id": "wda_1", "delivery_id": "wd_1", "status": "FAILED",
    "response_code": 500, "response_body": {"text": "boom", "json": null}, "response_body_length": 4,
    "fail_reason": "Internal Server Error", "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"}],
  "webhook": {"object": "webhook", "id": "wh_1", "account_id": "acc_1", "endpoint": "https://merchant.example/hooks",
    "enabled_events": [], "secret": "whsec_***abc123", "created_at": "2026-01-01T00:00:00.000Z",
    "updated_at": "2026-01-01T00:00:00.000Z"}
}`

// webhookEventBody is shaped like the backend's outgoing envelope. Its signature below was computed independently
// with `openssl dgst -sha256 -hmac whsec_test_1`.
const webhookEventBody = `{"id":"ev_test_1","event":"payment.succeeded","metadata":{"accountId":"acc_1","subjectId":"pay_1","subjectType":"payment"},"createdAt":"2026-01-01T00:00:00.000Z","sandboxMode":true,"data":{"object":{"object":"payment","id":"pay_1","account_id":"acc_1","status":"SUCCEEDED","amount":"1000"}}}`

const (
	webhookEventSecret    = "whsec_test_1"
	webhookEventSignature = "sha256=6635aeb84c1e38f1632ffca5ddb69b9fe06375e73c65f3715b4c8fc3920781c0"
)

// webhookTestHMAC signs like the backend: lowercase hex HMAC-SHA256 of the body, keyed with the secret.
func webhookTestHMAC(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestWebhooksCRUD(t *testing.T) {
	hook := mustJSON(t, webhookFixture)
	m := newMockServer(t,
		okReply([]any{hook}),
		okReply(hook),
		okReply(hook),
		okReply(hook),
		okReply(nil),
		okReply(map[string]any{"webhook_id": "wh_1", "secret": "whsec_test_1"}),
	)
	client, _ := newTestClient(t, m)

	hooks, err := client.Webhooks.List(ctx(), &WebhookListParams{AccountID: String("acc_1")})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/webhooks", map[string]string{"account_id": "acc_1"})
	if len(hooks) != 1 || hooks[0].EnabledEvents[0] != "payment.succeeded" {
		t.Fatalf("hooks %+v", hooks)
	}

	params := &WebhookCreateParams{AccountID: String("acc_1"), Endpoint: "https://merchant.example/hooks"}
	if _, err := client.Webhooks.Create(ctx(), params); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/webhooks", map[string]string{"account_id": "acc_1"})
	if string(m.Last().Body) != `{"endpoint":"https://merchant.example/hooks","enabled_events":[]}` {
		t.Fatalf("nil events are sent as an empty list: %s", m.Last().Body)
	}
	if params.EnabledEvents != nil {
		t.Fatal("the caller's params are not changed")
	}

	hook2, err := client.Webhooks.Get(ctx(), "wh_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/webhooks/wh_1", map[string]string{})
	if hook2.Secret != "whsec_***abc123" || !hook2.CreatedAt.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("hook %+v", hook2)
	}

	if _, err := client.Webhooks.Update(ctx(), "wh_1", &WebhookUpdateParams{EnabledEvents: []string{}, Secret: String("whsec_new")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PUT", "/v1/webhooks/wh_1", map[string]string{})
	if string(m.Last().Body) != `{"enabled_events":[],"secret":"whsec_new"}` {
		t.Fatalf("body %s", m.Last().Body)
	}

	if err := client.Webhooks.Delete(ctx(), "wh_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/webhooks/wh_1", map[string]string{})

	secret, err := client.Webhooks.Secret(ctx(), "wh_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/webhooks/wh_1/secret", map[string]string{})
	if secret.Secret != "whsec_test_1" || secret.WebhookID != "wh_1" {
		t.Fatalf("secret %+v", secret)
	}

	calls := len(m.Calls())
	_, err = client.Webhooks.Create(ctx(), &WebhookCreateParams{Endpoint: "merchant.example/hooks"})
	if paths := checkoutIssuePaths(t, err); !paths["endpoint"] {
		t.Fatalf("issues %v", paths)
	}
	_, err = client.Webhooks.Create(ctx(), nil)
	if paths := checkoutIssuePaths(t, err); !paths["endpoint"] {
		t.Fatalf("issues %v", paths)
	}
	_, err = client.Webhooks.Update(ctx(), "wh_1", &WebhookUpdateParams{Endpoint: String("ftp://x"), Secret: String("")})
	if paths := checkoutIssuePaths(t, err); !paths["endpoint"] || !paths["secret"] {
		t.Fatalf("issues %v", paths)
	}
	if len(m.Calls()) != calls {
		t.Fatal("invalid params are not sent")
	}
}

func TestWebhookDeliveries(t *testing.T) {
	delivery := mustJSON(t, webhookDeliveryFixture)
	listed := mustJSON(t, webhookDeliveryFixture)
	second := mustJSON(t, webhookDeliveryFixture)
	second["id"] = "wd_2"
	m := newMockServer(t,
		okReply(delivery),
		pageReply([]any{listed}, map[string]int{"page": 1, "pages": 2, "total": 2, "limit": 1}),
		pageReply([]any{second}, map[string]int{"page": 2, "pages": 2, "total": 2, "limit": 1}),
	)
	client, _ := newTestClient(t, m)

	got, err := client.Webhooks.Deliveries.Get(ctx(), "wd_1")
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/webhooks/deliveries/wd_1", map[string]string{})
	attempt := got.DeliveryAttempts[0]
	if got.Status != WebhookDeliveryStatusFailed || attempt.Status != WebhookDeliveryAttemptStatusFailed || *attempt.ResponseCode != 500 ||
		attempt.ResponseBody.(map[string]any)["text"] != "boom" || got.Webhook.ID != "wh_1" {
		t.Fatalf("delivery %+v", got)
	}

	var ids []string
	for d, err := range client.Webhooks.Deliveries.ListAutoPaging(ctx(), &WebhookDeliveryListParams{WebhookID: String("wh_1"), PageParams: PageParams{Limit: Int(1)}}) {
		if err != nil {
			t.Fatal(err)
		}
		if len(d.DeliveryAttempts) != 1 || d.Webhook == nil {
			t.Fatalf("the list embeds attempts and the webhook: %+v", d)
		}
		ids = append(ids, d.ID)
	}
	calls := m.Calls()
	expectCall(t, calls[1], "GET", "/v1/webhooks/deliveries", map[string]string{"webhook_id": "wh_1", "limit": "1", "page": "1"})
	expectCall(t, calls[2], "GET", "/v1/webhooks/deliveries", map[string]string{"webhook_id": "wh_1", "limit": "1", "page": "2"})
	if len(ids) != 2 || ids[1] != "wd_2" {
		t.Fatalf("ids %v", ids)
	}

	_, err = client.Webhooks.Deliveries.List(ctx(), &WebhookDeliveryListParams{PageParams: PageParams{Page: Int(0)}})
	if paths := checkoutIssuePaths(t, err); !paths["page"] {
		t.Fatalf("issues %v", paths)
	}
}

func TestVerifyWebhookSignatureKnownVectors(t *testing.T) {
	// RFC 4231, test case 2.
	rfc := "sha256=5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
	if !VerifyWebhookSignature([]byte("what do ya want for nothing?"), rfc, "Jefe") {
		t.Fatal("RFC 4231 vector")
	}
	payload := []byte(webhookEventBody)
	if !VerifyWebhookSignature(payload, webhookEventSignature, webhookEventSecret) {
		t.Fatal("backend-shaped vector")
	}
	if !VerifyWebhookSignature(payload, " "+webhookEventSignature+" ", webhookEventSecret) {
		t.Fatal("surrounding whitespace of a header value is ignored")
	}
	hexDigest := strings.TrimPrefix(webhookEventSignature, "sha256=")
	for name, sig := range map[string]string{
		"other secret": "sha256=" + strings.Repeat("0", 64),
		"bare hex":     hexDigest,
		"uppercase":    "sha256=" + strings.ToUpper(hexDigest),
		"truncated":    webhookEventSignature[:len(webhookEventSignature)-2],
		"padded":       webhookEventSignature + "00",
		"missing":      "",
		"sha1 scheme":  "sha1=" + hexDigest,
	} {
		if VerifyWebhookSignature(payload, sig, webhookEventSecret) {
			t.Errorf("%s must be rejected", name)
		}
	}
	if VerifyWebhookSignature(bytes.Replace(payload, []byte("1000"), []byte("1"), 1), webhookEventSignature, webhookEventSecret) {
		t.Fatal("a changed body must be rejected")
	}
	if VerifyWebhookSignature(payload, webhookEventSignature, "whsec_other") {
		t.Fatal("a different secret must be rejected")
	}
	if VerifyWebhookSignature(payload, webhookEventSignature, "") {
		t.Fatal("an empty secret never verifies")
	}
}

func TestConstructWebhookEvent(t *testing.T) {
	event, err := ConstructWebhookEvent([]byte(webhookEventBody), webhookEventSignature, webhookEventSecret)
	if err != nil {
		t.Fatal(err)
	}
	if event.ID != "ev_test_1" || event.Event != "payment.succeeded" || event.Metadata.SubjectType != "payment" ||
		event.Metadata.AccountID != "acc_1" || !event.SandboxMode || !event.CreatedAt.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("event %+v", event)
	}
	if event.Data.ObjectType() != "payment" {
		t.Fatalf("object type %q", event.Data.ObjectType())
	}
	var payment struct {
		ID     string `json:"id"`
		Amount string `json:"amount"`
	}
	if err := event.Data.UnmarshalObject(&payment); err != nil || payment.ID != "pay_1" || payment.Amount != "1000" {
		t.Fatalf("payment %+v %v", payment, err)
	}

	_, err = ConstructWebhookEvent([]byte(webhookEventBody), "sha256=00", webhookEventSecret)
	if !errors.Is(err, ErrWebhookSignature) || !IsKind(err, ErrorKindWebhookSignature) {
		t.Fatalf("want ErrWebhookSignature, got %v", err)
	}

	_, err = ConstructWebhookEvent([]byte(webhookEventBody), webhookEventSignature, "")
	if !IsKind(err, ErrorKindValidation) {
		t.Fatalf("an empty secret is a validation error, got %v", err)
	}

	sign := func(body string) string {
		return "sha256=" + webhookTestHMAC(body, webhookEventSecret)
	}
	notJSON := "not json"
	if _, err := ConstructWebhookEvent([]byte(notJSON), sign(notJSON), webhookEventSecret); !IsKind(err, ErrorKindValidation) {
		t.Fatalf("a body that is not JSON is refused, got %v", err)
	}
	notEnvelope := `{"hello":"world"}`
	_, err = ConstructWebhookEvent([]byte(notEnvelope), sign(notEnvelope), webhookEventSecret)
	if paths := checkoutIssuePaths(t, err); !paths["id"] || !paths["event"] || !paths["data.object"] {
		t.Fatalf("issues %v", paths)
	}
}

func TestParseWebhookRequest(t *testing.T) {
	req := httptest.NewRequest("POST", "/hooks", strings.NewReader(webhookEventBody))
	req.Header.Set(WebhookSignatureHeader, webhookEventSignature)
	event, err := ParseWebhookRequest(req, webhookEventSecret)
	if err != nil {
		t.Fatal(err)
	}
	if event.ID != "ev_test_1" {
		t.Fatalf("event %+v", event)
	}

	req = httptest.NewRequest("POST", "/hooks", strings.NewReader(webhookEventBody))
	if _, err := ParseWebhookRequest(req, webhookEventSecret); !errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("a missing header fails the signature check, got %v", err)
	}

	huge := strings.Repeat("x", MaxWebhookPayloadBytes+1)
	req = httptest.NewRequest("POST", "/hooks", strings.NewReader(huge))
	req.Header.Set(WebhookSignatureHeader, "sha256="+webhookTestHMAC(huge, webhookEventSecret))
	if _, err := ParseWebhookRequest(req, webhookEventSecret); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("an oversized body is refused, got %v", err)
	}

	if _, err := ParseWebhookRequest(nil, webhookEventSecret); err == nil {
		t.Fatal("a nil request is refused")
	}
}
