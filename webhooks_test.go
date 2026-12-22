package hsrcpay

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// webhookEventBody is shaped like the backend's outgoing envelope. Its signature below was computed independently
// with `openssl dgst -sha256 -hmac whsec_test_1`.
const webhookEventBody = `{"id":"ev_test_1","event":"payment.succeeded","metadata":{"accountId":"acc_1","subjectId":"pay_1","subjectType":"payment"},"createdAt":"2026-01-01T00:00:00.000Z","sandboxMode":true,"data":{"object":{"object":"payment","id":"pay_1","account_id":"acc_1","status":"SUCCEEDED","amount":"1000"}}}`

const (
	webhookEventSecret    = "whsec_test_1"
	webhookEventSignature = "sha256=6635aeb84c1e38f1632ffca5ddb69b9fe06375e73c65f3715b4c8fc3920781c0"
)

func hmacOf(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyWebhookSignature(t *testing.T) {
	// RFC 4231, test case 2.
	rfc := "sha256=5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
	if err := VerifyWebhookSignature([]byte("what do ya want for nothing?"), rfc, "Jefe"); err != nil {
		t.Fatal(err)
	}
	payload := []byte(webhookEventBody)
	if err := VerifyWebhookSignature(payload, webhookEventSignature, "whsec_old", webhookEventSecret); err != nil {
		t.Fatalf("one of several secrets is enough: %v", err)
	}
	digest := strings.TrimPrefix(webhookEventSignature, "sha256=")
	for name, signature := range map[string]string{
		"wrong":       "sha256=" + strings.Repeat("0", 64),
		"bare hex":    digest,
		"uppercase":   "sha256=" + strings.ToUpper(digest),
		"truncated":   webhookEventSignature[:len(webhookEventSignature)-2],
		"missing":     "",
		"sha1 scheme": "sha1=" + digest,
	} {
		if err := VerifyWebhookSignature(payload, signature, webhookEventSecret); KindOf(err) != ErrorKindWebhookSignature {
			t.Errorf("%s must be refused, got %v", name, err)
		}
	}
	if VerifyWebhookSignature(bytes.Replace(payload, []byte("1000"), []byte("1"), 1), webhookEventSignature, webhookEventSecret) == nil {
		t.Fatal("a changed body must be refused")
	}
	for _, secret := range []string{"whsec_other", ""} {
		if VerifyWebhookSignature(payload, webhookEventSignature, secret) == nil {
			t.Fatalf("secret %q must be refused", secret)
		}
	}
}

func TestTimestampedWebhookSignature(t *testing.T) {
	at := time.Unix(1_780_000_000, 0)
	signature := fmt.Sprintf("t=%d,v1=%s", at.Unix(), hmacOf(fmt.Sprintf("%d.%s", at.Unix(), webhookEventBody), webhookEventSecret))
	verify := func(now time.Time) error {
		return VerifyWebhookSignatureAt([]byte(webhookEventBody), signature, 5*time.Minute, now, webhookEventSecret)
	}
	if err := verify(at.Add(299 * time.Second)); err != nil {
		t.Fatal(err)
	}
	for _, skew := range []time.Duration{-301 * time.Second, 301 * time.Second} {
		if verify(at.Add(skew)) == nil {
			t.Fatalf("a signature %s away must be refused", skew)
		}
	}
}

func TestWebhookSignatureHeader(t *testing.T) {
	header := http.Header{}
	header.Set("X-Hsrcpay-Signature", webhookEventSignature)
	if WebhookSignature(header) != webhookEventSignature {
		t.Fatal("the signature header is found")
	}
}

func TestConstructWebhookEvent(t *testing.T) {
	type event struct {
		ID    string `json:"id"`
		Event string `json:"event"`
		Data  struct {
			Object struct {
				ID string `json:"id"`
			} `json:"object"`
		} `json:"data"`
	}
	got, err := ConstructWebhookEvent[event]([]byte(webhookEventBody), webhookEventSignature, webhookEventSecret)
	if err != nil || got.ID != "ev_test_1" || got.Event != "payment.succeeded" || got.Data.Object.ID != "pay_1" {
		t.Fatalf("event %+v, %v", got, err)
	}
	var signatureErr *WebhookSignatureError
	if _, err = ConstructWebhookEvent[event]([]byte(webhookEventBody), "sha256=00", webhookEventSecret); !errors.As(err, &signatureErr) {
		t.Fatalf("want WebhookSignatureError, got %v", err)
	}
	if _, err = ConstructWebhookEvent[event]([]byte("no json"), "sha256="+hmacOf("no json", webhookEventSecret), webhookEventSecret); err == nil {
		t.Fatal("a body that is not JSON is refused")
	}
}
