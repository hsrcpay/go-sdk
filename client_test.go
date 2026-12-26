package hsrcpay

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNewClientRefusesWrongKeys(t *testing.T) {
	cases := map[string]string{
		"":            "required",
		"   ":         "required",
		"pk_test_abc": "publishable key",
		"abc":         "secret API key",
	}
	for key, want := range cases {
		if _, err := NewClient(key); KindOf(err) != ErrorKindValidation || !strings.Contains(err.Error(), want) {
			t.Errorf("NewClient(%q) = %v, want error containing %q", key, err, want)
		}
	}
	if _, err := NewPublicClient("sk_test_abc"); err == nil || !strings.Contains(err.Error(), "Never use a secret key") {
		t.Errorf("NewPublicClient(secret) = %v", err)
	}
	if _, err := NewPublicClient("nope"); err == nil {
		t.Error("NewPublicClient(unknown) should fail")
	}
}

func TestNewClientFromEnv(t *testing.T) {
	t.Setenv("HSRCPAY_API_KEY", "")
	if _, err := NewClientFromEnv(); err == nil {
		t.Fatal("a missing key must be refused")
	}
	t.Setenv("HSRCPAY_API_KEY", "sk_test_1")
	client, err := NewClientFromEnv()
	if err != nil || !client.IsTestMode() {
		t.Fatalf("client %v, %v", client, err)
	}
}

func TestKeyKind(t *testing.T) {
	if DetectKeyKind("sk_live_x") != KeyKindSecret || DetectKeyKind("pk_test_x") != KeyKindPublishable {
		t.Fatal("prefix detection")
	}
	if DetectKeyKind(strings.Repeat("a", 40)+"sk_") != "" {
		t.Fatal("a marker past the 32 character window must not count")
	}
	if !IsTestKey("sk_test_1") || IsTestKey("sk_live_1") {
		t.Fatal("IsTestKey")
	}
}

func TestHeaders(t *testing.T) {
	m := newMockServer(t, okReply(map[string]any{"id": "cus_1"}))
	client := newTestClient(t, m)
	if _, err := client.Customers.Retrieve(ctx(), "cus_1", nil, WithHeader("X-Trace", "abc")); err != nil {
		t.Fatal(err)
	}
	h := m.Last().Header
	for name, want := range map[string]string{
		"Authorization": "Bearer sk_test_123", "Accept": "application/json", "Content-Type": "",
		"User-Agent": "hsrcpay-go/" + Version, "Hsrcpay-Version": APIVersion, "X-Trace": "abc", "Idempotency-Key": "",
	} {
		if h.Get(name) != want {
			t.Errorf("%s = %q, want %q", name, h.Get(name), want)
		}
	}
}

func TestBaseURLWithPathAndEscapedIDs(t *testing.T) {
	m := newMockServer(t, okReply(map[string]any{"id": "x"}))
	client := newTestClient(t, m, WithBaseURL(m.server.URL+"/proxy/"))
	if _, err := client.Customers.Retrieve(ctx(), "a/b?c", nil); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/proxy/v1/customers/a%2Fb%3Fc", map[string]string{})
}

func TestEmptyIDIsRefusedBeforeSending(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	_, err := newTestClient(t, m).Customers.Retrieve(ctx(), "  ", nil)
	if KindOf(err) != ErrorKindValidation || len(m.Calls()) != 0 {
		t.Fatalf("got %v after %d calls", err, len(m.Calls()))
	}
}

func TestFalseFlagsAreSent(t *testing.T) {
	m := newMockServer(t, okReply(map[string]any{"id": "pay_1"}))
	client := newTestClient(t, m)
	if _, err := client.Payments.Retrieve(ctx(), "pay_1", &RetrievePaymentParams{IncludeCharges: Ptr(false), IncludeCustomer: Ptr(true)}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/payments/pay_1", map[string]string{"include_charges": "false", "include_customer": "true"})
}

func TestCardLookupRefusesMoreThanTheBin(t *testing.T) {
	for _, bin := range []string{"4111111111111111", "4111 1111 1111 1111", "41111", "41111111\n"} {
		m := newMockServer(t, okReply(nil))
		_, err := newTestClient(t, m).Payments.LookupCard(ctx(), &CardLookupParams{Bin: bin, Amount: Ptr[int64](2500), Currency: Ptr("TRY")})
		if KindOf(err) != ErrorKindValidation || !strings.Contains(err.Error(), "bin must match") || len(m.Calls()) != 0 {
			t.Fatalf("%q: got %v after %d calls", bin, err, len(m.Calls()))
		}
		if strings.Contains(err.Error(), bin) {
			t.Fatalf("the error repeats the number: %v", err)
		}
	}
}

func TestCustomerUpdateSendsNullToClear(t *testing.T) {
	m := newMockServer(t, okReply(map[string]any{"id": "cus_1"}))
	params := &UpdateCustomerParams{Name: Null[string](), Phone: NullableOf("+905550000000")}
	if _, err := newTestClient(t, m).Customers.Update(ctx(), "cus_1", params); err != nil {
		t.Fatal(err)
	}
	if got := string(m.Last().Body); got != `{"name":null,"phone":"+905550000000"}` {
		t.Fatalf("body %s", got)
	}
}

func TestPaymentLinkAmountsAreDigits(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	_, err := newTestClient(t, m).PaymentLinks.Create(ctx(), &CreatePaymentLinkParams{
		Name: "Pro", Currency: CurrencyTry, AmountMode: CheckoutSessionAmountModeFixed, FixedAmount: Ptr("29.00"),
	})
	if KindOf(err) != ErrorKindValidation || !strings.Contains(err.Error(), "fixed_amount must match") || len(m.Calls()) != 0 {
		t.Fatalf("got %v after %d calls", err, len(m.Calls()))
	}
}

func TestNestedParamsAreChecked(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	_, err := newTestClient(t, m).Payments.Confirm(ctx(), "pay_1", &ConfirmPaymentParams{PaymentMethod: NewPaymentMethod{
		Type: NewPaymentMethodTypeCard, Data: CardData{Name: "Ada", Pan: "4242424242424242", Month: "13", Year: "2030"},
	}})
	if KindOf(err) != ErrorKindValidation || !strings.Contains(err.Error(), "payment_method.data.month must match") || len(m.Calls()) != 0 {
		t.Fatalf("got %v after %d calls", err, len(m.Calls()))
	}
	if strings.Contains(err.Error(), "4242") {
		t.Fatalf("the error repeats the card number: %v", err)
	}
}

func TestAccountRequirements(t *testing.T) {
	m := newMockServer(t,
		okReply([]any{map[string]any{"id": "req_1", "can_submit": false, "effects": []any{map[string]any{"id": "eff_1", "stop": "payments.create"}}}}),
		okReply(map[string]any{"id": "req_1", "can_submit": true, "documents": []any{map[string]any{"id": "doc_1", "size_bytes": 48213}}}),
		okReply(map[string]any{"id": "req_1", "status": "pending_review"}),
	)
	requirements := newTestClient(t, m).Account.Requirements
	list, err := requirements.List(ctx(), "acc_1")
	if err != nil || len(*list) != 1 || (*list)[0].CanSubmit || (*list)[0].Effects[0].Stop != "payments.create" {
		t.Fatalf("list %+v, %v", list, err)
	}
	one, err := requirements.Retrieve(ctx(), "acc_1", "req_1")
	if err != nil || !one.CanSubmit || one.Documents[0].SizeBytes != 48213 {
		t.Fatalf("retrieve %+v, %v", one, err)
	}
	sent, err := requirements.Submit(ctx(), "acc_1", "req_1")
	if err != nil || sent.Status != "pending_review" || !strings.HasPrefix(m.Last().Header.Get("Idempotency-Key"), "hsrc_") {
		t.Fatalf("submit %+v, %v", sent, err)
	}
	if _, err := requirements.Submit(ctx(), "acc_1", " "); KindOf(err) != ErrorKindValidation || len(m.Calls()) != 3 {
		t.Fatalf("an empty id: %v after %d calls", err, len(m.Calls()))
	}
}

func TestAPIError(t *testing.T) {
	rep := errReply(409, "Customer has subscriptions", map[string]any{"code": "customer_has_active_subscriptions"})
	rep.headers = map[string]string{"X-Request-Id": "req_9"}
	m := newMockServer(t, rep)
	err := newTestClient(t, m).Customers.Delete(ctx(), "cus_1")
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("want *Error, got %v", err)
	}
	if apiErr.StatusCode != 409 || apiErr.Code != "customer_has_active_subscriptions" || apiErr.RequestID != "req_9" ||
		apiErr.Message != "Customer has subscriptions" {
		t.Fatalf("unexpected %+v", apiErr)
	}
	if !errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) || KindOf(err) != ErrorKindConflict || IsRetryable(err) {
		t.Fatalf("classes of %v", err)
	}
	if !strings.Contains(err.Error(), "req_9") {
		t.Fatalf("Error() carries the request id: %s", err)
	}
	if len(m.Calls()) != 1 {
		t.Fatal("a 409 must not be retried")
	}
}

func TestAPIErrorOtherBodies(t *testing.T) {
	m := newMockServer(t,
		reply{status: 422, body: `{"code":"immutable_field","field":"currency"}`},
		reply{status: 502, body: `<html>bad gateway</html>`},
	)
	client := newTestClient(t, m, WithMaxRetries(0))

	_, err := client.Customers.Retrieve(ctx(), "c", nil)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != "immutable_field" || KindOf(err) != ErrorKindInvalidRequest {
		t.Fatalf("bare code: %+v", err)
	}
	_, err = client.Customers.Retrieve(ctx(), "c", nil)
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 502 || !IsRetryable(err) || !errors.Is(err, ErrInternalServer) {
		t.Fatalf("a body that is not JSON: %+v", err)
	}
}

func TestReadsAreRetried(t *testing.T) {
	limited := errReply(429, "slow down", nil)
	limited.headers = map[string]string{"Retry-After": "0"}
	m := newMockServer(t, errReply(503, "down", nil), limited, okReply(map[string]any{"id": "cus_1"}))
	customer, err := newTestClient(t, m).Customers.Retrieve(ctx(), "cus_1", nil)
	if err != nil || customer.ID != "cus_1" || len(m.Calls()) != 3 {
		t.Fatalf("%v after %d calls", err, len(m.Calls()))
	}
}

func TestRetryBudgetAndLongRetryAfter(t *testing.T) {
	m := newMockServer(t, errReply(503, "down", nil))
	client := newTestClient(t, m)
	if _, err := client.Customers.Retrieve(ctx(), "cus_1", nil); !errors.Is(err, ErrInternalServer) || len(m.Calls()) != 3 {
		t.Fatalf("want 3 attempts, got %d (%v)", len(m.Calls()), err)
	}
	if _, _ = client.Customers.Retrieve(ctx(), "cus_1", nil, WithMaxRetries(0)); len(m.Calls()) != 4 {
		t.Fatal("WithMaxRetries(0) sends once")
	}

	maintenance := errReply(503, "maintenance", nil)
	maintenance.headers = map[string]string{"Retry-After": "600"}
	m2 := newMockServer(t, maintenance)
	_, err := newTestClient(t, m2).Customers.Retrieve(ctx(), "cus_1", nil)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.RetryAfter == nil || *apiErr.RetryAfter != 10*time.Minute || len(m2.Calls()) != 1 {
		t.Fatalf("a long Retry-After is reported, not slept through: %v, %d calls", err, len(m2.Calls()))
	}
}

func TestPostIsRetriedWithOneKey(t *testing.T) {
	m := newMockServer(t, errReply(503, "down", nil), okReply(map[string]any{"id": "cus_1"}))
	client := newTestClient(t, m)
	if _, err := client.Customers.Create(ctx(), &CreateCustomerParams{Name: "Ada"}); err != nil {
		t.Fatal(err)
	}
	calls := m.Calls()
	first, second := calls[0].Header.Get("Idempotency-Key"), calls[1].Header.Get("Idempotency-Key")
	if len(calls) != 2 || first != second || !strings.HasPrefix(first, "hsrc_") {
		t.Fatalf("keys %q and %q in %d calls", first, second, len(calls))
	}
	if _, err := client.Customers.Create(ctx(), &CreateCustomerParams{Name: "Ada"}, WithIdempotencyKey("k1")); err != nil {
		t.Fatal(err)
	}
	if m.Last().Header.Get("Idempotency-Key") != "k1" {
		t.Fatal("your own key is sent")
	}
}

func TestPatchIsSentOnce(t *testing.T) {
	m := newMockServer(t, errReply(503, "down", nil))
	if _, err := newTestClient(t, m).Customers.Update(ctx(), "cus_1", &UpdateCustomerParams{Name: NullableOf("A")}); err == nil || len(m.Calls()) != 1 {
		t.Fatalf("got %v after %d calls", err, len(m.Calls()))
	}
}

func TestNetworkErrorsAreRetriedThenReported(t *testing.T) {
	m := newMockServer(t, reply{drop: true})
	_, err := newTestClient(t, m).Customers.Retrieve(ctx(), "cus_1", nil)
	var connErr *ConnectionError
	if !errors.As(err, &connErr) || KindOf(err) != ErrorKindNetwork || !IsRetryable(err) || len(m.Calls()) < 3 {
		t.Fatalf("want ConnectionError after 3 attempts, got %v after %d", err, len(m.Calls()))
	}
}

func TestSuccessBodyThatIsNotJSON(t *testing.T) {
	m := newMockServer(t, reply{status: 200, body: "not json"})
	_, err := newTestClient(t, m).Customers.Retrieve(ctx(), "cus_1", nil)
	if KindOf(err) != ErrorKindNetwork || len(m.Calls()) != 1 {
		t.Fatalf("got %v after %d calls", err, len(m.Calls()))
	}
}

func TestTimeoutAndCancel(t *testing.T) {
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	m := newMockServer(t)
	m.server.Config.Handler = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	})
	client := newTestClient(t, m, WithTimeout(20*time.Millisecond), WithMaxRetries(1))
	_, err := client.Customers.Retrieve(ctx(), "cus_1", nil)
	var timeoutErr *TimeoutError
	if !errors.As(err, &timeoutErr) || timeoutErr.Timeout != 20*time.Millisecond || KindOf(err) != ErrorKindTimeout {
		t.Fatalf("want TimeoutError, got %v", err)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = client.Customers.Retrieve(canceled, "cus_1", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestResponseInto(t *testing.T) {
	rep := okReply(map[string]any{"id": "cus_1"})
	rep.headers = map[string]string{"X-Request-Id": "req_1"}
	m := newMockServer(t, rep)
	var response Response
	if _, err := newTestClient(t, m).Customers.Retrieve(ctx(), "cus_1", nil, WithResponseInto(&response)); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 || response.RequestID != "req_1" {
		t.Fatalf("response %+v", response)
	}
}

func TestPagination(t *testing.T) {
	m := newMockServer(t,
		pageReply([]any{map[string]any{"id": "c1"}, map[string]any{"id": "c2"}}, map[string]int{"page": 1, "pages": 2, "total": 3}),
		pageReply([]any{map[string]any{"id": "c3"}}, map[string]int{"page": 2, "pages": 2, "total": 3}),
	)
	var ids []string
	for customer, err := range newTestClient(t, m).Customers.ListAutoPaging(ctx(), &ListCustomersParams{Limit: Ptr[float64](2)}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, customer.ID)
	}
	if strings.Join(ids, ",") != "c1,c2,c3" {
		t.Fatalf("ids %v", ids)
	}
	expectCall(t, m.Calls()[1], "GET", "/v1/customers", map[string]string{"page": "2", "limit": "2"})
}

func TestPaginationStopsOnBreakAndError(t *testing.T) {
	m := newMockServer(t, pageReply([]any{map[string]any{"id": "c1"}, map[string]any{"id": "c2"}}, map[string]int{"pages": 5}))
	for range newTestClient(t, m).Customers.ListAutoPaging(ctx(), nil) {
		break
	}
	if len(m.Calls()) != 1 {
		t.Fatal("break must stop fetching")
	}

	count := 0
	for _, err := range newTestClient(t, newMockServer(t, errReply(401, "bad key", nil))).Customers.ListAutoPaging(ctx(), nil) {
		count++
		if !errors.Is(err, ErrAuthentication) {
			t.Fatalf("want an authentication error, got %v", err)
		}
	}
	if count != 1 {
		t.Fatal("the error is yielded once")
	}
}
