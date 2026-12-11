package hsrcpay

import (
	"testing"
	"time"
)

const customerFixture = `{
  "id": "cus_1", "account_id": "acc_1", "name": "Ada", "email": "ada@example.com", "phone": null, "country": "TR",
  "external_reference": "u-42", "alternate_emails": [], "is_guest": false, "metadata": {"tier": "gold"},
  "deleted": false,
  "addresses": [{"id": "addr_1", "customer_id": "cus_1", "type": "BILLING", "is_default": true, "label": null,
    "country": "TR", "city": "Istanbul", "state": null, "line1": "Street 1", "line2": null, "zip": "34000",
    "deleted": false, "deleted_at": null, "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-01T00:00:00.000Z"}],
  "created_at": "2026-01-01T00:00:00.000Z", "updated_at": "2026-01-02T00:00:00.000Z", "future_field": 1
}`

func TestCustomersCreate(t *testing.T) {
	m := newMockServer(t, okReply(mustJSON(t, customerFixture)))
	client, _ := newTestClient(t, m)
	customer, err := client.Customers.Create(ctx(), &CustomerCreateParams{
		AccountID: String("acc_1"),
		Name:      "Ada",
		Email:     String("ada@example.com"),
		Metadata:  Metadata{"tier": "gold"},
		Addresses: []CustomerAddressInput{{Type: AddressTypeBilling, Country: "TR", IsDefault: Bool(true)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	call := m.Last()
	expectCall(t, call, "POST", "/v1/customers", map[string]string{"account_id": "acc_1"})
	body := call.JSON(t)
	if _, leaked := body["account_id"]; leaked {
		t.Fatal("account_id belongs in the query")
	}
	if body["name"] != "Ada" || body["email"] != "ada@example.com" || len(body["addresses"].([]any)) != 1 {
		t.Fatalf("body %v", body)
	}
	if _, sent := body["phone"]; sent {
		t.Fatal("unset optional fields are left out")
	}
	if call.Header.Get("Content-Type") != "application/json" {
		t.Fatal("content type")
	}
	if customer.ID != "cus_1" || *customer.Email != "ada@example.com" || customer.Phone != nil {
		t.Fatalf("decoded %+v", customer)
	}
	if customer.Addresses[0].Type != AddressTypeBilling || !customer.CreatedAt.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("address %+v", customer.Addresses[0])
	}
	if customer.Metadata["tier"] != "gold" {
		t.Fatal("metadata")
	}
}

func TestCustomersCreateValidation(t *testing.T) {
	m := newMockServer(t, okReply(nil))
	client, _ := newTestClient(t, m)
	meta := Metadata{}
	for i := range 101 {
		meta[string(rune('a'+i%26))+string(rune('0'+i/26))] = i
	}
	_, err := client.Customers.Create(ctx(), &CustomerCreateParams{
		Name: "A", Email: String("nope"), ExternalReference: String(""), Metadata: meta,
		Addresses: []CustomerAddressInput{{Type: "HOME"}},
	})
	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("want ValidationError, got %v", err)
	}
	paths := map[string]bool{}
	for _, issue := range valErr.Issues {
		paths[issue.Path] = true
	}
	for _, p := range []string{"email", "external_reference", "metadata", "addresses.0.type", "addresses.0.country"} {
		if !paths[p] {
			t.Errorf("missing issue for %s in %v", p, valErr.Issues)
		}
	}
	if len(m.Calls()) != 0 {
		t.Fatal("nothing is sent")
	}
}

func TestCustomersReadUpdateDelete(t *testing.T) {
	m := newMockServer(t,
		okReply(mustJSON(t, customerFixture)),
		pageReply([]any{mustJSON(t, customerFixture)}, map[string]int{"total": 7, "pages": 7, "limit": 1}),
		okReply(mustJSON(t, customerFixture)),
		okReply(nil),
	)
	client, _ := newTestClient(t, m)

	if _, err := client.Customers.Get(ctx(), "cus_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/customers/cus_1", map[string]string{})

	page, err := client.Customers.List(ctx(), &CustomerListParams{ExternalReference: String("u-42"), PageParams: PageParams{Limit: Int(1)}})
	if err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "GET", "/v1/customers", map[string]string{"external_reference": "u-42", "limit": "1"})
	if page.Total != 7 || !page.HasMore() || len(page.Data) != 1 {
		t.Fatalf("page %+v", page)
	}

	if _, err := client.Customers.Update(ctx(), "cus_1", &CustomerUpdateParams{Name: String("Grace")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PATCH", "/v1/customers/cus_1", nil)
	if body := m.Last().JSON(t); len(body) != 1 || body["name"] != "Grace" {
		t.Fatalf("body %v", body)
	}

	if err := client.Customers.Delete(ctx(), "cus_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/customers/cus_1", nil)
}

func TestCustomerAddresses(t *testing.T) {
	address := mustJSON(t, customerFixture)["addresses"].([]any)[0]
	m := newMockServer(t, okReply(address))
	client, _ := newTestClient(t, m)

	if _, err := client.Customers.Addresses.Create(ctx(), "cus_1", &CustomerAddressCreateParams{Type: AddressTypeShipping, Country: "TR"}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/customers/cus_1/addresses", nil)
	if body := m.Last().JSON(t); body["is_default"] != false || body["type"] != "SHIPPING" {
		t.Fatalf("is_default is required and always sent: %v", body)
	}

	if _, err := client.Customers.Addresses.Update(ctx(), "cus_1", "addr_1", &CustomerAddressUpdateParams{City: String("Ankara")}); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "PATCH", "/v1/customers/cus_1/addresses/addr_1", nil)

	if _, err := client.Customers.Addresses.MarkPrimary(ctx(), "cus_1", "addr_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "POST", "/v1/customers/cus_1/addresses/addr_1/mark-primary", nil)
	if string(m.Last().Body) != "{}" {
		t.Fatalf("body %s", m.Last().Body)
	}

	if err := client.Customers.Addresses.Delete(ctx(), "cus_1", "addr_1"); err != nil {
		t.Fatal(err)
	}
	expectCall(t, m.Last(), "DELETE", "/v1/customers/cus_1/addresses/addr_1", nil)

	_, err := client.Customers.Addresses.Create(ctx(), "cus_1", &CustomerAddressCreateParams{})
	if !IsKind(err, ErrorKindValidation) {
		t.Fatalf("want validation error, got %v", err)
	}
}
