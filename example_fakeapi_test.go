package hsrcpay_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
)

// exampleAPI is a tiny stand-in for the HSRCPay API that lets the examples run offline with fixed output. Point a
// client at it with hsrcpay.WithBaseURL(api.URL), the same way you would test your own code. It knows only the
// routes the examples call.
type exampleAPI struct {
	*httptest.Server

	mu       sync.Mutex
	attempts map[string]int // per Idempotency-Key
}

// startExampleAPI starts the fake. Close it when the example is done.
func startExampleAPI() *exampleAPI {
	api := &exampleAPI{attempts: map[string]int{}}
	api.Server = httptest.NewServer(http.HandlerFunc(api.serve))
	return api
}

// Attempts returns how often a request with this Idempotency-Key reached the API.
func (a *exampleAPI) Attempts(key string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.attempts[key]
}

var exampleCustomers = []map[string]any{
	{"id": "cus_1", "name": "Ada Lovelace", "email": "ada@example.com"},
	{"id": "cus_2", "name": "Alan Turing", "email": "alan@example.com"},
	{"id": "cus_3", "name": "Grace Hopper", "email": "grace@example.com"},
}

func (a *exampleAPI) serve(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		writeError(w, http.StatusUnauthorized, "Invalid API key", "")
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)

	switch route := r.Method + " " + r.URL.Path; route {
	case "POST /v1/customers":
		writeData(w, map[string]any{"id": "cus_1", "name": body["name"], "email": body["email"]})

	case "GET /v1/customers":
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 10
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page <= 0 {
			page = 1
		}
		start := min((page-1)*limit, len(exampleCustomers))
		end := min(start+limit, len(exampleCustomers))
		pages := (len(exampleCustomers) + limit - 1) / limit
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true, "message": "success", "data": exampleCustomers[start:end],
			"total": len(exampleCustomers), "page": page, "limit": limit, "pages": pages,
		})

	case "DELETE /v1/customers/cus_busy":
		writeError(w, http.StatusConflict, "Customer has active subscriptions", "customer_has_active_subscriptions")

	case "GET /v1/customers/cus_missing":
		writeError(w, http.StatusNotFound, "Customer not found", "")

	case "POST /v1/payments":
		writeData(w, examplePayment("pay_1", body["amount"], body["currency"], "REQUIRES_PAYMENT_METHOD"))

	case "POST /v1/payments/pay_1/confirm":
		key := r.Header.Get("Idempotency-Key")
		a.mu.Lock()
		a.attempts[key]++
		attempt := a.attempts[key]
		a.mu.Unlock()
		// Keys starting with "flaky-" lose their first attempt, to show the automatic retry.
		if strings.HasPrefix(key, "flaky-") && attempt == 1 {
			writeError(w, http.StatusServiceUnavailable, "Service unavailable", "")
			return
		}
		writeData(w, map[string]any{
			"payment":       examplePayment("pay_1", 2500, "TRY", "SUCCEEDED"),
			"confirmResult": map[string]any{"ok": true, "results": []any{}},
		})

	case "GET /v1/checkout-sessions/token/cs_tok_1":
		writeData(w, map[string]any{"id": "cs_1", "token": "cs_tok_1", "status": "PENDING", "currency": "TRY"})

	case "POST /v1/checkout-sessions/token/cs_tok_1/prepare":
		writeData(w, map[string]any{
			"checkout_session": map[string]any{"id": "cs_1", "token": "cs_tok_1", "status": "PROCESSING", "currency": "TRY", "payment_id": "pay_1"},
			"payment":          map[string]any{"id": "pay_1"},
		})

	default:
		writeError(w, http.StatusNotFound, "No route "+route, "")
	}
}

func examplePayment(id string, amount, currency any, status string) map[string]any {
	return map[string]any{
		"object": "payment", "id": id, "amount": amount, "currency": currency, "status": status,
		"preferences": map[string]any{"capture": "automatic", "card": map[string]any{"authentication": "automatic"}},
	}
}

func writeData(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "success", "data": data})
}

func writeError(w http.ResponseWriter, status int, message, code string) {
	details := map[string]any{}
	if code != "" {
		details["code"] = code
	}
	w.Header().Set("X-Request-Id", "req_123")
	writeJSON(w, status, map[string]any{
		"success": false, "message": message,
		"error": map[string]any{"code": status, "message": message, "details": details},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
