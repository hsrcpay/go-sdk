package e2e_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAPI is a small stateful stand-in for the HSRCPay API. It keeps customers, products, prices, checkout sessions
// and payments in memory, enforces key kinds per route like the real API, honors Idempotency-Key on payment
// confirmation and delivers signed webhooks. Only the routes the end-to-end flows need are implemented.
type fakeAPI struct {
	t      *testing.T
	server *httptest.Server

	mu       sync.Mutex
	seq      int
	objects  map[string]map[string]any // id -> object
	tokens   map[string]string         // checkout token -> session id
	confirms map[string]string         // idempotency key -> payment id
	// failNextConfirm makes the next confirmation answer 503 after it took effect, like a lost reply.
	failNextConfirm bool
	confirmCalls    int
	charges         int

	webhookURL    string
	webhookSecret string
}

const fakeNow = "2026-12-11T10:00:00.000Z"

func newFakeAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{t: t, objects: map[string]map[string]any{}, tokens: map[string]string{}, confirms: map[string]string{}}
	f.server = httptest.NewServer(http.HandlerFunc(f.route))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeAPI) nextID(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s_%04d", prefix, f.seq)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Request-Id", "req_fake")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func ok(w http.ResponseWriter, data any) {
	writeJSON(w, 200, map[string]any{"message": "success", "success": true, "data": data})
}

func fail(w http.ResponseWriter, status int, message, code string) {
	var details any
	if code != "" {
		details = map[string]any{"code": code}
	}
	writeJSON(w, status, map[string]any{"message": message, "success": false, "error": map[string]any{"code": status, "message": message, "details": details}})
}

// keyKind reads the bearer key: "secret", "publishable" or "".
func keyKind(r *http.Request) string {
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	switch {
	case strings.HasPrefix(key, "sk_test_"):
		return "secret"
	case strings.HasPrefix(key, "pk_test_"):
		return "publishable"
	default:
		return ""
	}
}

func (f *fakeAPI) route(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	kind := keyKind(r)
	if kind == "" {
		fail(w, 401, "Invalid API key", "")
		return
	}
	var body map[string]any
	if r.Body != nil && r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			fail(w, 400, "Body is not JSON", "")
			return
		}
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	route := r.Method + " /" + strings.Join(parts, "/")
	public := len(parts) >= 3 && parts[1] == "checkout-sessions" && parts[2] == "token" ||
		len(parts) >= 3 && parts[1] == "payments" && (r.Method == http.MethodGet || (len(parts) == 4 && parts[3] == "confirm"))
	if kind == "publishable" && !public {
		fail(w, 403, "A publishable key cannot call this endpoint", "publishable_key_forbidden")
		return
	}

	switch {
	case route == "POST /v1/customers":
		f.createCustomer(w, body)
	case r.Method == http.MethodGet && len(parts) == 3 && parts[1] == "customers":
		f.get(w, parts[2])
	case route == "POST /v1/products":
		f.createProduct(w, body)
	case r.Method == http.MethodPost && len(parts) == 4 && parts[1] == "products" && parts[3] == "prices":
		f.createPrice(w, parts[2], body)
	case route == "POST /v1/checkout-sessions":
		f.createCheckout(w, body)
	case r.Method == http.MethodGet && len(parts) == 4 && parts[2] == "token":
		f.checkoutByToken(w, parts[3])
	case r.Method == http.MethodPost && len(parts) == 5 && parts[2] == "token" && parts[4] == "prepare":
		f.prepare(w, parts[3], body)
	case r.Method == http.MethodPost && len(parts) == 4 && parts[1] == "payments" && parts[3] == "confirm":
		f.confirm(w, r, parts[2], body)
	case r.Method == http.MethodGet && len(parts) == 3 && parts[1] == "payments":
		f.get(w, parts[2])
	case r.Method == http.MethodPost && len(parts) == 4 && parts[1] == "payments" && parts[3] == "refund":
		f.refund(w, parts[2], body)
	default:
		fail(w, 404, "Route not found: "+route, "")
	}
}

func (f *fakeAPI) get(w http.ResponseWriter, id string) {
	obj, found := f.objects[id]
	if !found {
		fail(w, 404, "Not found", "")
		return
	}
	ok(w, obj)
}

func (f *fakeAPI) createCustomer(w http.ResponseWriter, body map[string]any) {
	name, _ := body["name"].(string)
	if name == "" {
		fail(w, 400, "name is required", "")
		return
	}
	id := f.nextID("cus")
	customer := map[string]any{
		"id": id, "account_id": "acc_fake", "name": name, "email": body["email"], "phone": nil, "country": nil,
		"external_reference": body["external_reference"], "alternate_emails": []any{}, "is_guest": false,
		"metadata": orEmpty(body["metadata"]), "deleted": false, "addresses": []any{},
		"created_at": fakeNow, "updated_at": fakeNow,
	}
	f.objects[id] = customer
	ok(w, customer)
}

func (f *fakeAPI) createProduct(w http.ResponseWriter, body map[string]any) {
	name, _ := body["name"].(string)
	if strings.TrimSpace(name) == "" {
		fail(w, 400, "name is required", "")
		return
	}
	id := f.nextID("prod")
	product := map[string]any{
		"object": "product", "id": id, "account_id": "acc_fake", "lookup_key": id, "name": name,
		"description": body["description"], "status": "active", "active": true, "type": "service",
		"images": []any{}, "marketing_features": []any{}, "entitlement_priority": 0, "default_price_id": nil,
		"metadata": orEmpty(body["metadata"]), "prices": []any{}, "archived_at": nil,
		"created_at": fakeNow, "updated_at": fakeNow,
	}
	f.objects[id] = product
	ok(w, product)
}

func (f *fakeAPI) createPrice(w http.ResponseWriter, productID string, body map[string]any) {
	if _, found := f.objects[productID]; !found {
		fail(w, 404, "Product not found", "")
		return
	}
	var amount float64
	var currency any
	if currencies, _ := body["currencies"].([]any); len(currencies) > 0 {
		first, _ := currencies[0].(map[string]any)
		amount, _ = first["amount"].(float64)
		currency = first["currency"]
	}
	if amount <= 0 {
		fail(w, 400, "amount must be positive", "")
		return
	}
	id := f.nextID("price")
	price := map[string]any{
		"object": "price", "id": id, "product_id": productID, "lookup_key": id, "name": "Default",
		"status": "active", "active": true, "type": body["type"], "interval": body["interval"], "interval_count": 1,
		"amount": amount, "currency": currency, "tax_behavior": "unspecified", "billing_scheme": "per_unit",
		"usage_type": "licensed", "tiers": []any{}, "metadata": map[string]any{},
		"created_at": fakeNow, "updated_at": fakeNow,
	}
	f.objects[id] = price
	ok(w, price)
}

func (f *fakeAPI) createCheckout(w http.ResponseWriter, body map[string]any) {
	currency, _ := body["currency"].(string)
	if currency == "" {
		fail(w, 400, "currency is required", "")
		return
	}
	var total float64
	var lines []any
	items, _ := body["line_items"].([]any)
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		priceID, _ := item["price_id"].(string)
		price, found := f.objects[priceID]
		if !found {
			fail(w, 400, "Unknown price "+priceID, "price_not_found")
			return
		}
		quantity := 1.0
		if q, isNum := item["quantity"].(float64); isNum {
			quantity = q
		}
		total += price["amount"].(float64) * quantity
		lines = append(lines, map[string]any{
			"object": "checkout_session_line_item", "id": f.nextID("li"), "source_type": "CATALOG",
			"product_id": price["product_id"], "price_id": priceID, "name": price["name"],
			"unit_amount": price["amount"], "currency": price["currency"], "quantity": quantity,
			"subtotal": price["amount"].(float64) * quantity, "created_at": fakeNow,
		})
	}
	if amount, isNum := body["amount"].(float64); isNum {
		total = amount
	}
	id := f.nextID("cs")
	token := "tok_" + id
	session := map[string]any{
		"object": "checkout_session", "id": id, "account_id": "acc_fake", "status": "PENDING", "currency": currency,
		"token": token, "amount_mode": "FIXED", "fixed_amount": total, "final_amount": total,
		"collect_address": "NONE", "collect_name": false, "collect_phone": false, "after_completion_type": "HOSTED_PAGE",
		"custom_fields_schema": []any{}, "custom_fields_values": map[string]any{}, "customer_id": body["customer_id"],
		"payment_id": nil, "metadata": orEmpty(body["metadata"]), "line_items": lines,
		"created_at": fakeNow, "updated_at": fakeNow,
	}
	f.objects[id] = session
	f.tokens[token] = id
	ok(w, session)
}

func (f *fakeAPI) checkoutByToken(w http.ResponseWriter, token string) {
	id, found := f.tokens[token]
	if !found {
		fail(w, 404, "Checkout session not found", "")
		return
	}
	session := f.objects[id]
	view := map[string]any{}
	for k, v := range session {
		view[k] = v
	}
	view["payment_method_types"] = []any{"card"}
	ok(w, view)
}

func (f *fakeAPI) prepare(w http.ResponseWriter, token string, body map[string]any) {
	id, found := f.tokens[token]
	if !found {
		fail(w, 404, "Checkout session not found", "")
		return
	}
	session := f.objects[id]
	if session["status"] == "COMPLETED" {
		fail(w, 409, "Checkout session is completed", "checkout_session_completed")
		return
	}
	if payer, isMap := body["payer"].(map[string]any); isMap {
		session["payer_email"] = payer["email"]
		session["payer_name"] = payer["name"]
	}
	session["status"] = "PROCESSING"
	paymentID, _ := session["payment_id"].(string)
	if paymentID == "" {
		paymentID = f.nextID("pay")
		f.objects[paymentID] = map[string]any{
			"object": "payment", "id": paymentID, "account_id": "acc_fake", "customer_id": session["customer_id"],
			"amount": session["final_amount"], "currency": session["currency"], "status": "REQUIRES_PAYMENT_METHOD",
			"metadata": map[string]any{}, "checkout_session_id": id, "refunded_amount": 0, "installments": nil,
			"preferences": map[string]any{"capture": "automatic", "card": map[string]any{"authentication": "automatic"}},
			"next_action": nil, "charges": []any{}, "created_at": fakeNow, "updated_at": fakeNow,
		}
		session["payment_id"] = paymentID
	}
	ok(w, map[string]any{"checkout_session": session, "payment": f.objects[paymentID]})
}

func (f *fakeAPI) confirm(w http.ResponseWriter, r *http.Request, paymentID string, body map[string]any) {
	f.confirmCalls++
	key := r.Header.Get("Idempotency-Key")
	if previous, seen := f.confirms[key]; key != "" && seen {
		if previous != paymentID {
			fail(w, 409, "Idempotency key was used for another payment", "idempotency_key_in_use")
			return
		}
		ok(w, map[string]any{"payment": f.objects[paymentID], "confirmResult": map[string]any{"ok": true, "results": []any{}}})
		return
	}
	payment, found := f.objects[paymentID]
	if !found {
		fail(w, 404, "Payment not found", "")
		return
	}
	method, _ := body["payment_method"].(map[string]any)
	data, _ := method["data"].(map[string]any)
	pan, _ := data["pan"].(string)
	if method["type"] != "card" || pan == "" {
		fail(w, 400, "payment_method is invalid", "")
		return
	}
	if strings.HasSuffix(pan, "0002") {
		payment["status"] = "REQUIRES_PAYMENT_METHOD"
		fail(w, 402, "Card was declined", "card_declined")
		return
	}
	f.charges++
	payment["status"] = "SUCCEEDED"
	payment["updated_at"] = fakeNow
	if key != "" {
		f.confirms[key] = paymentID
	}
	if sessionID, isString := payment["checkout_session_id"].(string); isString {
		f.objects[sessionID]["status"] = "COMPLETED"
	}
	f.deliver("payment.succeeded", payment)
	if f.failNextConfirm {
		f.failNextConfirm = false
		fail(w, 503, "Upstream timeout", "")
		return
	}
	ok(w, map[string]any{"payment": payment, "confirmResult": map[string]any{"ok": true, "results": []any{}}})
}

func (f *fakeAPI) refund(w http.ResponseWriter, paymentID string, body map[string]any) {
	payment, found := f.objects[paymentID]
	if !found {
		fail(w, 404, "Payment not found", "")
		return
	}
	if payment["status"] != "SUCCEEDED" {
		fail(w, 409, "Only a succeeded payment can be refunded", "payment_not_refundable")
		return
	}
	total, _ := payment["amount"].(float64)
	done, _ := payment["refunded_amount"].(float64)
	amount, given := body["amount"].(float64)
	if !given {
		amount = total - done
	}
	if amount > total-done {
		fail(w, 409, "The refund is larger than what is left", "refund_amount_too_large")
		return
	}
	payment["refunded_amount"] = done + amount
	if done+amount == total {
		payment["status"] = "REFUNDED"
	}
	f.deliver("payment.refunded", payment)
	ok(w, payment)
}

// deliver posts a signed event to the registered receiver, the way the webhook delivery worker does: the
// X-Hsrcpay-Signature header carries "sha256=" and the hex HMAC-SHA256 of the raw body.
func (f *fakeAPI) deliver(event string, object map[string]any) {
	if f.webhookURL == "" {
		return
	}
	id := f.nextID("evt")
	payload, _ := json.Marshal(map[string]any{
		"id": id, "event": event, "createdAt": fakeNow, "sandboxMode": true,
		"metadata": map[string]any{"accountId": "acc_fake", "subjectId": object["id"], "subjectType": "payment"},
		"data":     map[string]any{"object": object},
	})
	mac := hmac.New(sha256.New, []byte(f.webhookSecret))
	mac.Write(payload)
	req, _ := http.NewRequest(http.MethodPost, f.webhookURL, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hsrcpay-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		f.t.Errorf("webhook delivery failed: %v", err)
		return
	}
	_ = resp.Body.Close()
}

func orEmpty(v any) any {
	if v == nil {
		return map[string]any{}
	}
	return v
}
