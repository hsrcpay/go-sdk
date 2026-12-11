package hsrcpay

import (
	"encoding/json"
	"testing"
)

func TestSearchQuery(t *testing.T) {
	m := newMockServer(t, okReply([]any{
		mustJSON(t, `{"resource": "customer", "id": "cus_1", "name": "Ada Lovelace", "email": "ada@example.com"}`),
	}))
	client, _ := newTestClient(t, m)
	hits, err := client.Search.Query(ctx(), &SearchQueryParams{Query: "ada love/x", AccountID: "acc_1", Category: SearchCategoryCustomer})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "GET", "/v1/search/ada%20love%2Fx", map[string]string{"account_id": "acc_1", "category": "customer"})
	if call.Body != nil {
		t.Fatal("search sends no body")
	}
	if len(hits) != 1 || hits[0].Resource != SearchCategoryCustomer {
		t.Fatalf("hits %+v", hits)
	}
	var customer Customer
	if err := hits[0].Decode(&customer); err != nil || customer.ID != "cus_1" || *customer.Email != "ada@example.com" {
		t.Fatalf("decoded %+v (%v)", customer, err)
	}
	raw, _ := json.Marshal(hits[0])
	if string(raw) != string(hits[0].Raw) {
		t.Fatalf("a hit marshals as sent: %s", raw)
	}
}

func TestSearchQueryEmptyResult(t *testing.T) {
	m := newMockServer(t, okReply([]any{}))
	client, _ := newTestClient(t, m)
	hits, err := client.Search.Query(ctx(), &SearchQueryParams{Query: "test_psp", AccountID: "acc_1", Category: SearchCategoryPaymentProvider})
	if err != nil || hits == nil || len(hits) != 0 {
		t.Fatalf("hits %v err %v", hits, err)
	}
}

func TestSearchValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	_, err := client.Search.Query(ctx(), &SearchQueryParams{Query: "ab", Category: "invoice"})
	paymentMethodsExpectIssues(t, m, err, "query", "account_id", "category")
	_, err = client.Search.Query(ctx(), nil)
	paymentMethodsExpectIssues(t, m, err, "query", "account_id", "category")
}
